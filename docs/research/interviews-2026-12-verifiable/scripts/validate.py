#!/usr/bin/env python3
"""Validate the synthetic interview series against its protocol and raw quotes."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path

from summarize import build as build_summary

ROOT = Path(__file__).resolve().parents[1]
REQUIRED_SECTIONS = (
    "## Контекст",
    "## Последний случай",
    "## Критерий результата",
    "## Готовность платить",
    "## Приоритеты и возражение",
    "## Условия и отказ",
    "## Проверка понимания",
)
PRICE_KEYS = ("too_cheap", "cheap", "expensive", "too_expensive")
PRICE_ALIASES = {
    "good_price": "cheap",
    "bargain": "cheap",
    "expensive_but_acceptable": "expensive",
    "refuse": "too_expensive",
}
MONEY_KINDS = {"wtp", "current_spend"}
REQUIREMENT_CATEGORIES = {
    "Сходимость времени, счетов и выплат",
    "Документы и совместимость с 1С/ЭДО",
    "Доступ, аудит и закрытый период",
    "Платежи и распределение поступления",
    "Пакеты, ретейнеры и остаток",
    "План, факт и загрузка",
    "Модель оплаты и места",
    "Клиентская ссылка и прозрачность документа",
    "Выгрузка и перенос данных",
}


def load(path: Path):
    return json.loads(path.read_text(encoding="utf-8"))


def digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def normalise(value: str) -> str:
    return re.sub(r"\s+", " ", value.replace("\u00a0", " ")).strip()


def quote_line(text: str, quote: str) -> int:
    quoted = normalise(quote)
    if not quoted:
        raise ValueError("empty quote")
    for number, line in enumerate(text.splitlines(), 1):
        if quoted in normalise(line):
            return number
    raise ValueError(f"quote not found: {quoted[:100]}")


def validate_interview(persona: dict, errors: list[str]) -> dict:
    persona_id = persona["id"]
    transcript_path = ROOT / f"{persona_id}.md"
    claims_path = ROOT / f"{persona_id}.claims.json"
    if not transcript_path.exists():
        errors.append(f"{persona_id}: missing {transcript_path.name}")
        return {}
    if not claims_path.exists():
        errors.append(f"{persona_id}: missing {claims_path.name}")
        return {}
    text = transcript_path.read_text(encoding="utf-8")
    claims = load(claims_path)
    if claims.get("persona") != persona_id:
        errors.append(f"{persona_id}: claims persona mismatch")
    if claims.get("model") != "stepfun-plan/step-5":
        errors.append(f"{persona_id}: unexpected model")
    if "synthetic: true" not in text:
        errors.append(f"{persona_id}: transcript is not marked synthetic")
    for section in REQUIRED_SECTIONS:
        if section not in text:
            errors.append(f"{persona_id}: missing section {section}")
    raw_answers = claims.get("answers", {})
    answers = {}
    for key, value in raw_answers.items():
        canonical = PRICE_ALIASES.get(key, key)
        if isinstance(value, str):
            lowered = value.lower()
            status = "stated"
            if "не знаю" in lowered or "неизвест" in lowered or "не назв" in lowered:
                status = "unknown"
            elif "не готов" in lowered or "отказ" in lowered or "не будет платить" in lowered or "не платил" in lowered:
                status = "refused"
            answers[canonical] = {"status": status, "quote": value}
        else:
            answers[canonical] = value
    for key in PRICE_KEYS:
        answer = answers.get(key, {})
        if answer.get("status") not in {"stated", "refused", "unknown"}:
            errors.append(f"{persona_id}: missing price answer {key}")
        try:
            quote_line(text, answer.get("quote", ""))
        except ValueError as exc:
            errors.append(f"{persona_id}: {key}: {exc}")
    claim_list = claims.get("claims", [])
    if sum(1 for claim in claim_list if claim.get("kind") == "requirement") < 3:
        errors.append(f"{persona_id}: fewer than three requirement claims")
    if sum(1 for claim in claim_list if claim.get("kind") == "objection") < 1:
        errors.append(f"{persona_id}: no objection claim")
    if not persona.get("buyer") and any(claim.get("kind") == "wtp" and claim.get("status") == "stated" for claim in claim_list):
        errors.append(f"{persona_id}: a non-buyer has stated personal WTP")
    if persona.get("buyer") and not any(claim.get("kind") == "wtp" and claim.get("status") == "stated" for claim in claim_list):
        errors.append(f"{persona_id}: a buyer has no stated hypothetical WTP")
    seen = set()
    for claim in claim_list:
        cid = claim.get("id", "")
        if not cid or cid in seen:
            errors.append(f"{persona_id}: duplicate or empty claim id {cid!r}")
        seen.add(cid)
        if claim.get("kind") not in MONEY_KINDS | {"requirement", "objection", "condition"}:
            errors.append(f"{persona_id}: {cid}: unknown kind")
        if claim.get("kind") == "requirement" and claim.get("category") not in REQUIREMENT_CATEGORIES:
            errors.append(f"{persona_id}: {cid}: requirement needs a valid category")
        try:
            quote_line(text, claim.get("quote", ""))
        except ValueError as exc:
            errors.append(f"{persona_id}: {cid}: {exc}")
        if claim.get("kind") in MONEY_KINDS and claim.get("status") == "stated":
            for field in ("unit", "period", "scope"):
                if not claim.get(field):
                    errors.append(f"{persona_id}: {cid}: stated money claim needs {field}")
            value = normalise(str(claim.get("value", "")))
            number = re.search(r"\d[\d\s.,]*", value)
            if number and normalise(number.group(0)) not in normalise(claim.get("quote", "")):
                errors.append(f"{persona_id}: {cid}: value is not present in quote")
        if claim.get("kind") == "wtp" and claim.get("status") not in {"stated", "refused", "unknown"}:
            errors.append(f"{persona_id}: {cid}: WTP needs a status")
    return claims


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--seal", action="store_true", help="write manifest.json after validation")
    args = parser.parse_args()
    errors: list[str] = []
    personas = load(ROOT / "personas.json")
    ids = [item["id"] for item in personas]
    if len(ids) != len(set(ids)):
        errors.append("personas.json: duplicate persona id")
    all_claims = {}
    transcript_ids = set()
    transcript_hashes = set()
    for persona in personas:
        all_claims[persona["id"]] = validate_interview(persona, errors)
        path = ROOT / f"{persona['id']}.md"
        if path.exists():
            text = path.read_text(encoding="utf-8")
            for line in text.splitlines():
                if line.startswith("id: "):
                    if line[4:] in transcript_ids:
                        errors.append(f"duplicate transcript id {line[4:]}")
                    transcript_ids.add(line[4:])
            digest_value = hashlib.sha256(text.encode("utf-8")).hexdigest()
            if digest_value in transcript_hashes:
                errors.append(f"{persona['id']}: duplicate transcript content")
            transcript_hashes.add(digest_value)
    manifest_path = ROOT / "manifest.json"
    if args.seal:
        files = [ROOT / "PROTOCOL.md", ROOT / "personas.json", ROOT / "README.md", ROOT / "SUMMARY.md", ROOT / "AUDIT.md", ROOT / "scripts" / "validate.py", ROOT / "scripts" / "summarize.py"]
        for persona_id in ids:
            files.extend([ROOT / f"{persona_id}.md", ROOT / f"{persona_id}.claims.json"])
        manifest = {
            "series": "interviews-2026-12-verifiable",
            "synthetic": True,
            "generated_at": "2026-12-01",
            "model": "stepfun-plan/step-5",
            "personas": ids,
            "sha256": {str(path.relative_to(ROOT)): digest(path) for path in files},
        }
        manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    elif manifest_path.exists():
        manifest = load(manifest_path)
        if manifest.get("personas") != ids:
            errors.append("manifest: persona list changed")
        for name, expected in manifest.get("sha256", {}).items():
            path = ROOT / name
            if not path.exists() or digest(path) != expected:
                errors.append(f"manifest: hash changed for {name}")
    else:
        errors.append("manifest.json is missing; run with --seal after generation")
    summary_path = ROOT / "SUMMARY.md"
    if not summary_path.exists():
        errors.append("SUMMARY.md is missing; run scripts/summarize.py")
    elif summary_path.read_text(encoding="utf-8") != build_summary():
        errors.append("SUMMARY.md is not derived from claims.json; run scripts/summarize.py")
    if errors:
        print("FAIL")
        for error in errors:
            print(f"- {error}")
        return 1
    print(f"OK: {len(personas)} synthetic interviews, {sum(len(item.get('claims', [])) for item in all_claims.values())} evidenced claims")
    return 0


if __name__ == "__main__":
    sys.exit(main())

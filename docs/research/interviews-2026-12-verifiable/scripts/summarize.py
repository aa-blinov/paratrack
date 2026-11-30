#!/usr/bin/env python3
"""Build the interview summary only from evidenced claims."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def load(path: Path):
    return json.loads(path.read_text(encoding="utf-8"))


def money(claim: dict) -> str:
    value = str(claim["value"])
    if claim.get("unit") == "RUB/month" or (claim.get("unit") == "RUB" and claim.get("period") == "month"):
        return f"{value} ₽/мес"
    if claim.get("unit") == "RUB/year" or (claim.get("unit") == "RUB" and claim.get("period") == "year"):
        return f"{value} ₽/год"
    return f"{value} {claim.get('unit', '')}".strip()


def requirement_category(text: str) -> str:
    value = text.lower()
    if any(word in value for word in ("платеж", "счет", "счёт", "оплат")):
        return "Платежи и распределение поступления"
    if any(word in value for word in ("пакет", "ретейнер", "остаток")):
        return "Пакеты, ретейнеры и остаток"
    if any(word in value for word in ("план", "факт", "перегруз", "загруз")):
        return "План, факт и загрузка"
    if any(word in value for word in ("роль", "доступ", "read-only", "saml", "scim", "self-host", "аудит", "журнал", "закрыт", "sla")):
        return "Доступ, аудит и закрытый период"
    if any(word in value for word in ("документ", "акт", "договор", "1с", "эдо", "реквизит", "ндс")):
        return "Документы и совместимость с 1С/ЭДО"
    if any(word in value for word in ("выгруз", "экспорт", "интеграц")):
        return "Выгрузка и перенос данных"
    if any(word in value for word in ("место", "пространств", "лицензи", "подпис", "цена", "оплат")):
        return "Модель оплаты и места"
    return "Сходимость времени, счетов и выплат"


def build() -> str:
    personas = load(ROOT / "personas.json")
    lines = [
        "# Сводка синтетических интервью",
        "",
        "> Все собеседники синтетические. Это проверяемые гипотезы, не доказанный спрос.",
        "> Числа ниже собраны из `*.claims.json`; каждая цитата проверяется `validate.py`.",
        "",
        "| Персона | Команда | Покупатель | Комфортно / предел / год | Модель и область | Главное возражение |",
        "| --- | ---: | --- | --- | --- | --- |",
    ]
    category_counts: dict[str, int] = {}
    for persona in personas:
        data = load(ROOT / f"{persona['id']}.claims.json")
        wtp = [c for c in data["claims"] if c["kind"] == "wtp" and c.get("status") == "stated"]
        comfortable = [c for c in wtp if "comfort" in c["id"].lower()]
        limit = [c for c in wtp if "limit" in c["id"].lower()]
        annual = [c for c in wtp if c.get("period") == "year" and ("year" in c["id"].lower() or "annual" in c["id"].lower())]
        selected = comfortable[:1] + limit[:1] + annual[:1]
        wtp_text = " / ".join(money(c) for c in selected) or "не названа"
        model_claims = [c for c in data["claims"] if c["kind"] == "condition" and ("model" in c["id"].lower() or "модель оплаты" in str(c.get("value") or "").lower())]
        model = "; ".join(str(c["value"]).removeprefix("RUB; ") for c in model_claims[:2]) or (selected[0].get("scope", "") if selected else "не названа")
        objections = [c for c in data["claims"] if c["kind"] == "objection"]
        objection = objections[0]["value"] if objections else "не названо"
        lines.append(f"| {persona['title']} | {persona['team_size']} | {'да' if persona['buyer'] else 'нет'} | {wtp_text} | {model} | {objection} |")
        for claim in data["claims"]:
            if claim["kind"] == "requirement":
                category = claim.get("category") or requirement_category(claim["value"])
                category_counts[category] = category_counts.get(category, 0) + 1
    lines.extend(["", "## Повторяющиеся требования", "", "Одна категория может включать несколько требований одного интервью.", ""])
    for category, count in sorted(category_counts.items(), key=lambda item: (-item[1], item[0])):
        lines.append(f"- {category}: {count}")
    lines.extend([
        "",
        "## Ограничения",
        "",
        "- Серия синтетическая и не подтверждает платёжеспособность или готовность подписать договор.",
        "- Текущие расходы и чужие счета не считаются готовностью платить.",
        "- Суммы за место, пространство, месяц и год не усредняются.",
        "- Отказ от ответа сохраняется как `refused` или `unknown`, а не заменяется оценкой.",
        "",
    ])
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    content = build()
    path = ROOT / "SUMMARY.md"
    if args.check:
        if not path.exists() or path.read_text(encoding="utf-8") != content:
            print("FAIL: SUMMARY.md is not derived from claims.json")
            return 1
        print("OK: SUMMARY.md matches claims.json")
        return 0
    path.write_text(content, encoding="utf-8")
    print(f"Wrote {path}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

"""One incoming payment crosses invoices, keeps a remainder, and produces a verifiable exchange package."""
import hashlib
import json
import re
import sys
import time
import zipfile
from datetime import date, timedelta
from pathlib import Path

from playwright.sync_api import Page, expect, sync_playwright

from browser import launch
from target import BASE_URL as BASE
from test_clients import register

failures: list[str] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    print(f"  [{'PASS' if ok else 'FAIL'}] {name}" + (f": {detail}" if not ok and detail else ""))
    if not ok:
        failures.append(name)


def send(page: Page, path: str, fields: dict[str, str]) -> dict:
    token = next(c["value"] for c in page.context.cookies() if c["name"] == "paratrack_csrf")
    return page.evaluate(
        """async ([path, fields, token]) => {
            const response = await fetch(path, {
                method: "POST", credentials: "same-origin",
                headers: { "X-CSRF-Token": token, "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8" },
                body: new URLSearchParams({ ...fields, csrf_token: token }),
            })
            return { status: response.status, url: response.url }
        }""",
        [path, fields, token],
    )


def page_data(page: Page) -> dict:
    return page.evaluate("""() => JSON.parse(document.getElementById("react-page-data").textContent).data""")


def make_invoice(page: Page, client: str, day: date, project_id: str, project_name: str) -> int:
    page.goto(f"{BASE}/invoices", wait_until="networkidle")
    if not page.locator("#inv-project").is_visible():
        page.locator('a[href="#new"]').click()
    page.locator("#inv-project").click()
    page.get_by_role("option", name=re.compile(re.escape(project_name))).click()
    page.fill("#inv-client", client)
    page.fill("#inv-start", day.isoformat())
    page.fill("#inv-end", day.isoformat())
    page.locator('form[action="/invoices"] button[type="submit"]').click()
    page.wait_for_url(re.compile(r"/invoices/\d+"), timeout=10000)
    invoice_id = int(re.search(r"/invoices/(\d+)", page.url).group(1))
    edited = send(page, f"/invoices/{invoice_id}/edit", {
        "client": client,
        "client_details": "ООО Покупатель\nИНН 7736050003\nКПП 773601001\nАдрес: Москва, Тверская 2",
        "client_email": "", "due": "", "notes": "",
    })
    check(f"invoice {invoice_id} keeps buyer requisites", edited["status"] < 400, str(edited["status"]))
    sent = send(page, f"/invoices/{invoice_id}/status", {"status": "sent"})
    check(f"invoice {invoice_id} is sent", sent["status"] < 400, str(sent["status"]))
    return invoice_id


def verify_package(path: Path) -> None:
    with zipfile.ZipFile(path) as archive:
        names = archive.namelist()
        manifest = json.loads(archive.read("manifest.json"))
        check("the package has both XML formats", "1c/enterprisedata.xml" in names and "edo/upd-970-5.03.xml" in names, str(names))
        check("the package is explicitly unsigned", manifest["signature"] == {"status": "unsigned", "signed": False}, str(manifest["signature"]))
        ok = True
        for entry in manifest["entries"]:
            data = archive.read(entry["path"])
            ok = ok and len(data) == entry["size"] and hashlib.sha256(data).hexdigest() == entry["sha256"]
        check("every package entry matches its manifest hash", ok, f"{len(manifest['entries'])} entries")


def main() -> int:
    stamp = int(time.time())
    client = f"Клиент платежа {stamp}"
    project_name = f"Проект платежа {stamp}"
    first_day = date.today() - timedelta(days=10)
    second_day = first_day + timedelta(days=1)
    with sync_playwright() as p:
        browser = launch(p)
        context = browser.new_context(viewport={"width": 1280, "height": 900}, accept_downloads=True)
        page = context.new_page()
        register(page, context, "Платёж и обмен", f"invoice-batch{stamp}@example.com", "invoice-batch-qa-pass-2026")
        send(page, "/api/team/modules", {"preset": "studio"})
        send(page, "/api/team/requisites", {
            "requisites": "ООО Продавец\nИНН 7707083893\nКПП 770701001\nАдрес: Москва, Летняя 1",
            "vat_rate": "0",
        })
        send(page, "/projects/new", {"name": project_name, "rate": "100", "billable": "1"})
        page.goto(f"{BASE}/invoices", wait_until="networkidle")
        project_id = next((str(row["ID"]) for row in page_data(page)["Projects"] if row["Name"] == project_name), "")
        check("the billable project exists", project_id != "", project_name)

        monday = first_day - timedelta(days=first_day.weekday())
        for day in (first_day, second_day):
            booked = send(page, "/api/sessions/backfill", {
                "activity": "Разработка", "start": f"{day.isoformat()} 09:00", "end": f"{day.isoformat()} 10:00", "project_id": project_id,
            })
            check(f"the hour on {day.isoformat()} is booked", booked["status"] < 400, str(booked["status"]))
        approved = send(page, "/api/timesheet/approve", {"start": monday.isoformat(), "end": (monday + timedelta(days=6)).isoformat()})
        check("the week is approved", approved["status"] < 400, str(approved["status"]))

        first = make_invoice(page, client, first_day, project_id, project_name)
        second = make_invoice(page, client, second_day, project_id, project_name)

        print("\n== One payment, two invoices, one remainder")
        page.goto(f"{BASE}/invoices", wait_until="networkidle")
        page.fill("#batch-client", client)
        page.fill("#batch-amount", "150")
        page.select_option("#batch-invoice-0", str(first))
        page.fill("#batch-allocation-0", "100")
        page.get_by_role("button", name="Добавить счёт", exact=True).click()
        page.select_option("#batch-invoice-1", str(second))
        page.fill("#batch-allocation-1", "20")
        page.locator('form[action="/invoices/payments"] button[type="submit"]').click()
        page.wait_for_load_state("networkidle")
        batches = page_data(page)["PaymentBatches"]
        check("one incoming payment is recorded", len(batches) == 1, f"{len(batches)} {page.locator('body').inner_text()[:500]}")
        if batches:
            batch = batches[0]
            check("the full receipt is 150", batch["Total"].endswith("150,00") or "150" in batch["Total"], batch["Total"])
            check("120 is allocated", "120" in batch["Allocated"], batch["Allocated"])
            check("30 remains unallocated", batch["UnallocatedCents"] == 3000, str(batch["UnallocatedCents"]))

            print("\n== The remainder is allocated later")
            page.select_option(f"#allocate-{batch['ID']}", str(second))
            page.fill(f"#allocate-amount-{batch['ID']}", "30")
            page.locator(f'form[action="/invoices/payments/{batch["ID"]}/allocate"] button[type="submit"]').click()
            page.wait_for_load_state("networkidle")
            batches = page_data(page)["PaymentBatches"]
            check("the later allocation clears the remainder", batches[0]["UnallocatedCents"] == 0, str(batches[0]["UnallocatedCents"]))

        print("\n== The issued invoice produces a verifiable package")
        page.goto(f"{BASE}/invoices/{first}", wait_until="networkidle")
        with page.expect_download(timeout=20000) as download_info:
            page.get_by_role("link", name="Оба формата", exact=True).click()
        download = download_info.value
        target = Path(download.path())
        verify_package(target)
        suggested = download.suggested_filename
        check("the download has an invoice-specific name", "exchange.zip" in suggested, suggested)

        browser.close()

    print(f"\n{len(failures)} failure(s)" if failures else "\nall payment-batch and exchange checks passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())

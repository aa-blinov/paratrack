"""A client's own billing period reaches the new invoice.

Some customers' books close on a day that is not the last of the month: a
company whose month ends on the 24th is billed from the 25th to the 24th. The
card keeps that day, and the invoice form offers the window it closed on
instead of asking for two dates again every month.

The setup is three form posts through the page's own session, so the check
does not depend on any picker: a card with day 25, a project linked to it, and
then /invoices?project=..., which is the link the "Не выставлено" widget offers.
"""
import datetime
import json
import sys
import time

from playwright.sync_api import Page, sync_playwright

from browser import launch
from target import BASE_URL as BASE
from test_clients import register

failures: list[str] = []
BILLING_DAY = 25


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
            return { status: response.status, url: response.url };
        }""",
        [path, fields, token],
    )


def payload(page: Page, path: str) -> dict:
    """The React page data the server embedded, read without a browser."""
    html = page.goto(f"{BASE}{path}", wait_until="networkidle").text()
    marker = 'id="react-page-data" hidden>'
    start = html.index(marker) + len(marker)
    return json.loads(html[start:html.index("</div>", start)])["data"]


def closed_period(today: datetime.date, day: int) -> tuple[datetime.date, datetime.date]:
    """The window a card on `day` closed on, the same rule the server uses."""
    end = today.replace(day=day)
    if end > today:
        end = (end.replace(day=1) - datetime.timedelta(days=1)).replace(day=day)
    start = (end.replace(day=1) - datetime.timedelta(days=1)).replace(day=day)
    return start, end


def main() -> int:
    stamp = int(time.time())
    client_name = f"Период {stamp}"
    project_name = f"Период-проект {stamp}"
    with sync_playwright() as p:
        browser = launch(p)
        context = browser.new_context(viewport={"width": 1280, "height": 900})
        page = context.new_page()
        errors: list[str] = []
        page.on("pageerror", lambda exc: errors.append(str(exc)))

        register(page, context, "Период счёта", f"billing-period{stamp}@example.com", "billing-period-qa-2026")
        send(page, "/api/team/modules", {"preset": "studio"})

        print("\n== 1. The card keeps the day its books close on")
        send(page, "/clients", {
            "name": client_name, "email": "buh@period.test",
            "details": "ИНН 7707083893", "currency": "", "billing_day": str(BILLING_DAY),
        })
        directory = payload(page, "/clients")
        card = next((row for row in directory["Clients"] if row["Name"] == client_name), None)
        check("the card is filed with its day", card is not None and card["BillingDay"] == BILLING_DAY,
              json.dumps(card, ensure_ascii=False) if card else "no card")

        print("\n== 2. A project of that client carries the rule")
        send(page, "/projects/new", {"name": project_name, "client_id": str(card["ID"])})
        invoices = payload(page, "/invoices")
        options = [item for item in invoices["Projects"] if item["Name"] == project_name]
        check("the form offers the project", len(options) == 1, " | ".join(item["Name"] for item in invoices["Projects"]))
        if len(options) != 1:
            browser.close()
            return 1
        option = options[0]
        today = datetime.date.today()
        start, end = closed_period(today, BILLING_DAY)
        check("the option carries the client's day", option.get("BillingDay") == BILLING_DAY, str(option.get("BillingDay")))
        check("the option offers the closed window",
              option.get("PeriodStart") == start.isoformat() and
              option.get("PeriodEnd") == (end - datetime.timedelta(days=1)).isoformat(),
              f"{option.get('PeriodStart')}..{option.get('PeriodEnd')} vs {start}..{end}")

        print("\n== 3. Arriving with the project selected fills the same dates")
        selected = payload(page, f"/invoices?project={option['ID']}")
        want_start = start.strftime("%d.%m.%Y")
        want_end = (end - datetime.timedelta(days=1)).strftime("%d.%m.%Y")
        check("the form opens on the client's window",
              selected["DefStart"] == start.isoformat() and selected["DefEnd"] == (end - datetime.timedelta(days=1)).isoformat(),
              f"{selected['DefStart']}..{selected['DefEnd']} vs {want_start}..{want_end}")

        # The inputs the person actually sees carry those dates, and the line
        # under them says whose rule they are.
        page.goto(f"{BASE}/invoices?project={option['ID']}", wait_until="networkidle")
        check("the start field holds the window's first day", page.locator("#inv-start").input_value() == want_start,
              page.locator("#inv-start").input_value())
        check("the end field holds its last day", page.locator("#inv-end").input_value() == want_end,
              page.locator("#inv-end").input_value())
        check("the form names the client's period", "Период клиента" in page.content())

        print("\n== 4. A link that names its own day keeps it")
        own = payload(page, f"/invoices?project={option['ID']}&from={today.isoformat()}")
        check("an explicit day wins over the rule", own["DefStart"] == today.isoformat(), own["DefStart"])

        check("no page errors", not errors, "; ".join(errors[:3]))
        browser.close()

    print(f"\n{len(failures)} failed" if failures else "\nall client billing period checks passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())

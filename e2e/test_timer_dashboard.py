"""Fast daily timer entry: compact form, quick start, exact totals and direct controls."""
from __future__ import annotations

import datetime
import sys
import time

from playwright.sync_api import Page, expect, sync_playwright

from browser import launch
from target import BASE_URL as BASE
from test_clients import register

failures: list[str] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    print(f"  [{'PASS' if ok else 'FAIL'}] {name}{(': ' + detail) if detail else ''}")
    if not ok:
        failures.append(name)


def csrf(context) -> str:
    return next((c["value"] for c in context.cookies() if c["name"] in ("paratrack_csrf", "__Host-paratrack_csrf")), "")


def post(page: Page, path: str, fields: dict[str, str]):
    return page.request.post(f"{BASE}{path}", form=fields, headers={"X-CSRF-Token": csrf(page.context)})


def start(page: Page, activity: str, hours_ago: float) -> None:
    response = post(page, "/api/start", {"activity": activity, "client_ts": str(int((time.time() - hours_ago * 3600) * 1000))})
    assert response.status == 204, response.text()


def main() -> int:
    stamp = int(time.time())
    with sync_playwright() as p:
        browser = launch(p)
        context = browser.new_context(viewport={"width": 1280, "height": 900})
        page = context.new_page()
        register(page, context, "Быстрый таймер", f"fast-timer{stamp}@example.com", "fast-timer-qa-pass-2026")
        assert post(page, "/api/team/modules", {"preset": "studio"}).status in (200, 303)

        print("\n== Compact form and exact parallel totals")
        started_at = time.time()
        start(page, "alpha", 3)
        start(page, "beta", 2)
        day_start = datetime.datetime.now().astimezone().replace(hour=0, minute=0, second=0, microsecond=0).timestamp()
        alpha_start = max(started_at - 3 * 3600, day_start)
        beta_start = max(started_at - 2 * 3600, day_start)
        expected_sum = int((started_at - alpha_start) + (started_at - beta_start))
        expected_union = int(started_at - alpha_start)
        page.goto(f"{BASE}/", wait_until="networkidle")
        check("running timers collapse the start form", page.locator("#activity").count() == 0)
        expect(page.locator("[data-new-timer]")).to_be_visible()
        totals = page.locator("[data-timer-totals]")
        expect(totals).to_be_visible()
        exact = totals.get_attribute("data-exact") == "true"
        total_sum = int(totals.get_attribute("data-sum-seconds"))
        union = int(totals.get_attribute("data-union-seconds"))
        check("new timers have an exact union", exact)
        check("sum and union match the overlapping windows", expected_sum - 10 <= total_sum <= expected_sum + 10 and expected_union - 10 <= union <= expected_union + 10, f"sum={total_sum}, union={union}, want={expected_sum}/{expected_union}")
        check("union never exceeds sum", 0 <= union <= total_sum)

        page.locator("[data-new-timer]").click()
        expect(page.locator("#activity")).to_be_focused()
        page.locator("[data-collapse-timer]").click()
        check("the expanded form can be collapsed", page.locator("#activity").count() == 0)
        page.locator("h1").click()
        page.keyboard.press("n")
        expect(page.locator("#activity")).to_be_focused()
        check("n opens the collapsed form", True)

        print("\n== Pause, Only this and Stop are immediate")
        rows = page.locator("#active-list [data-session-id]")
        rows.nth(0).get_by_role("button", name="Пауза", exact=False).click()
        expect(page.locator(".status-pill.is-paused").first).to_be_visible()
        check("pause opens no confirmation", page.get_by_role("alertdialog").count() == 0)
        rows.nth(0).get_by_role("button", name="Продолжить", exact=False).click()
        rows.nth(0).get_by_role("button", name="Только эта", exact=False).click()
        expect(page.locator(".status-pill.is-paused").first).to_be_visible()
        check("Only this opens no confirmation", page.get_by_role("alertdialog").count() == 0)
        rows.nth(1).get_by_role("button", name="Стоп", exact=False).click()
        expect(rows).to_have_count(1)
        check("stop opens no confirmation", page.get_by_role("alertdialog").count() == 0)

        print("\n== A long timer still stops in one click")
        start(page, "long", 11)
        page.goto(f"{BASE}/", wait_until="networkidle")
        long_row = page.locator("#active-list [data-session-id]").filter(has_text="long")
        long_row.get_by_role("button", name="Стоп", exact=False).click()
        expect(long_row).to_have_count(0)
        check("long stop opens no confirmation", page.get_by_role("alertdialog").count() == 0)
        post(page, "/api/active/stop-all", {})

        print("\n== Task quick start is one action")
        project_name = f"Fast project {stamp}"
        project = page.request.post(f"{BASE}/projects/new", form={"name": project_name}, headers={"X-CSRF-Token": csrf(context)}, max_redirects=0)
        assert project.status == 303, project.text()
        page.goto(f"{BASE}/", wait_until="networkidle")
        bootstrap = page.evaluate("JSON.parse(document.getElementById('react-page-data').textContent).data")
        project_id = next(item["ID"] for item in bootstrap["Projects"] if item["Name"] == project_name)
        created = post(page, "/api/tasks", {"title": f"Fast task {stamp}", "project_id": str(project_id)})
        assert created.status == 200, created.text()
        start(page, "existing", 0.01)
        page.goto(f"{BASE}/", wait_until="networkidle")
        page.locator("[data-quick-start]").click()
        task_item = page.get_by_role("menuitem").filter(has_text=f"Fast task {stamp}").first
        expect(task_item).to_be_visible()
        with page.expect_response("**/api/start") as response:
            task_item.click()
        check("quick start sends one request", response.value.status == 204)
        expect(page.locator("#active-list [data-session-id]").filter(has_text=f"Fast task {stamp}")).to_be_visible()
        check("quick start needs no second submit", page.locator("#activity").count() == 0)

        page.set_viewport_size({"width": 320, "height": 844})
        page.goto(f"{BASE}/", wait_until="networkidle")
        check("compact dashboard fits a 320px phone", page.evaluate("document.documentElement.scrollWidth <= innerWidth"))
        browser.close()

    print(f"\n{len(failures)} failure(s)" if failures else "\nall fast timer checks passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())

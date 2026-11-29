"""Every stop of the keyboard shows where the keyboard is.

A person who does not use a mouse moves through the page with Tab. Each stop
must change the control's look (WCAG 2.4.7 Focus Visible, 2.4.11 Focus Not
Obscured by the parent's own clipping), and the first stop must be the skip
link, which is the only way past the sidebar on a screen reader.

The app hides focus rings behind `:focus-visible`, which a programmatic
`focus()` never triggers — so the browser is asked to treat every focused
element as keyboard-focused (`Emulation.setFocusEmulationEnabled`). Without
that, the same control measures as having no ring whether or not it has one.

Run:  python e2e/test_keyboard_focus.py        (needs the QA stand running)
"""

from __future__ import annotations

import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

sys.path.insert(0, str(Path(__file__).parent))
from target import BASE_URL as BASE  # noqa: E402
from browser import launch  # noqa: E402
from color_audit import register, seed  # noqa: E402

ROUTES = [
    "/", "/projects", "/clients", "/tasks", "/timesheet", "/stats",
    "/invoices", "/payroll", "/calendar", "/settings/profile", "/help",
]

FOCUSABLE = "a[href], button, input, select, textarea, summary, [tabindex]:not([tabindex='-1'])"

# Everything a focus ring may be drawn with. An element that changes none of
# these on focus is a stop with no visible position.
LOOK = """
  (el) => {
    const cs = getComputedStyle(el);
    return [cs.outlineStyle, cs.outlineWidth, cs.outlineColor, cs.boxShadow,
            cs.backgroundColor, cs.borderTopColor, cs.borderBottomColor,
            cs.textDecorationLine, cs.color, cs.transform].join('|');
  }
"""

results: list[tuple[str, bool, str]] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    print(f"  [{'PASS' if ok else 'FAIL'}] {name}" + (f" — {detail}" if detail else ""))
    results.append((name, ok, detail))


def stops_without_ring(page, look) -> list[str]:
    """Focus every visible control and report the ones that look the same without it."""
    return page.evaluate(
        """([selector, lookSource]) => {
          const look = eval(lookSource);
          const name = (el) => (el.getAttribute('aria-label') || el.innerText || el.value || el.type || el.tagName)
                                  .trim().replace(/\\s+/g, ' ').slice(0, 40);
          const out = [];
          for (const el of document.querySelectorAll(selector)) {
            const box = el.getBoundingClientRect();
            if (box.width < 2 || box.height < 2) continue;          // hidden or decorative
            if (el.disabled || el.getAttribute('aria-hidden') === 'true') continue;
            // A folded sidebar group is `inert`, and a closed disclosure keeps
            // its content in the DOM: in both the browser refuses to focus, so
            // there is no stop to draw a ring for.
            if (el.closest('[inert]')) continue;
            if (el.closest('details:not([open])')) continue;
            if (!el.getClientRects().length) continue;
            el.focus();
            const focused = look(el);
            el.blur();
            const idle = look(el);
            if (focused === idle) out.push(name(el));
          }
          return out;
        }""",
        [FOCUSABLE, LOOK],
    )


def main() -> int:
    with sync_playwright() as p:
        browser = launch(p)
        page = browser.new_page(viewport={"width": 1280, "height": 900})
        # The skip link is the first stop on every signed-in page.
        register(page)
        seed(page)
        cdp = page.context.new_cdp_session(page)
        cdp.send("Emulation.setFocusEmulationEnabled", {"enabled": True})

        page.goto(BASE + "/")
        page.wait_for_load_state("networkidle")
        page.wait_for_timeout(300)
        page.keyboard.press("Tab")
        first = page.evaluate(
            """() => {
              const el = document.activeElement;
              return {tag: el.tagName, href: el.getAttribute('href') || '', visible: el.getBoundingClientRect().height > 0,
                      cls: (el.className || '').toString().slice(0, 40)};
            }"""
        )
        check(
            "the first Tab stop is the skip link, and it becomes visible",
            first["tag"] == "A" and first["href"] == "#main" and first["visible"],
            str(first),
        )

        for route in ROUTES:
            page.goto(BASE + route)
            page.wait_for_load_state("networkidle")
            page.wait_for_timeout(300)
            missing = stops_without_ring(page, LOOK)
            check(
                f"{route}: every keyboard stop shows where it is",
                not missing,
                f"{len(missing)} without a ring: {', '.join(missing[:4])}" if missing else "",
            )

        # A page a keyboard cannot leave is the other half of the same promise.
        page.goto(BASE + "/")
        page.wait_for_load_state("networkidle")
        page.keyboard.press("Tab")
        for _ in range(40):
            page.keyboard.press("Tab")
        inside = page.evaluate("() => Boolean(document.activeElement) && document.activeElement !== document.body")
        check("forty Tabs stay in the page and keep moving", inside)

        browser.close()

    failed = [name for name, ok, _ in results if not ok]
    print(f"\nkeyboard focus: {len(results) - len(failed)}/{len(results)} checks passed")
    for name in failed:
        print(f"  FAILED: {name}")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())

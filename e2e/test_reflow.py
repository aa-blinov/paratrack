"""The layout survives a narrow phone, a zoomed window and spaced text.

Three WCAG clauses that no other suite touches, and that a person notices
before they notice anything else:

  * 1.4.10 Reflow: at 320 CSS px wide — a 1280px window at 400% zoom — a page
    must not scroll in two directions. A sideways scrollbar on a phone is the
    most common way a layout fails.
  * 1.4.4 Resize text: the same holds at 200% zoom, measured as the 640x512
    window a 1280x1024 screen becomes at 200%.
  * 1.4.12 Text spacing: a person may raise line height to 1.5, word spacing
    to 0.16em, letter spacing to 0.12em and paragraph spacing to 2em, and no
    text may be cut by its own box.

Measured, not asserted: before this suite, `/tasks` hung its fourth tab 32px
past the right edge at 320px and nothing noticed — the twelve other screens
were clean, which is exactly why the check has to be a check.

Run:  python e2e/test_reflow.py        (needs the QA stand running)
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
    "/", "/projects", "/clients", "/tasks", "/timesheet", "/stats", "/graph",
    "/invoices", "/payroll", "/schedule", "/calendar", "/reports",
    "/settings/profile", "/settings/sections", "/help",
]

# A 1280x1024 screen at 200% zoom is a 640x512 viewport, and at 400% it is
# 320x256: the narrow one is also the width WCAG names, so both are measured.
WINDOWS = {"320px (400% zoom)": (320, 700), "640px (200% zoom)": (640, 512)}

TEXT_SPACING = """
  * { line-height: 1.5 !important; }
  p, li, dd, dt, td, th, div, span { word-spacing: 0.16em !important; letter-spacing: 0.12em !important; }
  p { margin-bottom: 2em !important; }
"""

results: list[tuple[str, bool, str]] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    print(f"  [{'PASS' if ok else 'FAIL'}] {name}" + (f" — {detail}" if detail else ""))
    results.append((name, ok, detail))


def overflow(page) -> int:
    """How far the document scrolls sideways, in CSS pixels.

    One pixel is tolerated: letter spacing is a fraction of the font size
    (0.12em of 14px is 1.68px), so the document's scroll width rounds up to the
    next whole pixel. A layout that really needs a sideways scroll is tens of
    pixels over, as `/tasks` was at 32.
    """
    return page.evaluate(
        "() => Math.max(document.documentElement.scrollWidth - innerWidth, document.body.scrollWidth - innerWidth, 0)"
    )


def clipped(page) -> list[str]:
    """Visible controls whose own text does not fit them."""
    return page.evaluate(
        """() => [...document.querySelectorAll('a, button, summary, h1, h2, h3, label, td, th, li')]
             .filter(e => e.offsetParent !== null && e.innerText && e.innerText.trim())
             .filter(e => {
               const cs = getComputedStyle(e);
               if (cs.overflowX !== 'hidden' && cs.textOverflow !== 'ellipsis') return false;
               return e.scrollWidth > e.clientWidth + 1 && e.clientWidth > 0;
             })
             .map(e => (e.innerText.trim().slice(0, 30) + ' (' + e.scrollWidth + '>' + e.clientWidth + ')'))"""
    )


def main() -> int:
    with sync_playwright() as p:
        browser = launch(p)
        page = browser.new_page(viewport={"width": 1280, "height": 900})
        register(page)
        seed(page)

        for label, (width, height) in WINDOWS.items():
            page.set_viewport_size({"width": width, "height": height})
            for route in ROUTES:
                page.goto(BASE + route)
                page.wait_for_load_state("networkidle")
                page.wait_for_timeout(250)
                extra = overflow(page)
                check(f"{label}: {route} does not scroll sideways", extra <= 1, f"{extra}px" if extra > 1 else "")

        # 1.4.12, on the narrow window where clipping bites first.
        page.set_viewport_size({"width": 320, "height": 700})
        for route in ROUTES:
            page.goto(BASE + route)
            page.wait_for_load_state("networkidle")
            page.add_style_tag(content=TEXT_SPACING)
            page.wait_for_timeout(250)
            extra = overflow(page)
            cut = clipped(page)
            check(
                f"spaced text: {route} keeps every word inside its box",
                extra <= 1 and not cut,
                f"{extra}px sideways, cut: {', '.join(cut[:3])}" if (extra or cut) else "",
            )

        browser.close()

    failed = [name for name, ok, _ in results if not ok]
    print(f"\nreflow: {len(results) - len(failed)}/{len(results)} checks passed")
    for name in failed:
        print(f"  FAILED: {name}")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())

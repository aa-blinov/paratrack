"""The page a screen reader reads: names, headings, landmarks, references.

A real screen reader cannot be driven from CI, so this measures what a screen
reader relies on and what breaks first:

  * an accessible name for every control — taken from Chrome's own
    accessibility tree, not guessed from the DOM, so a name that comes from a
    `<label for>`, a wrapping label or `aria-labelledby` counts and a control
    with no name is reported as the tree really shows it;
  * one `h1` per screen and no skipped level: the outline is how a person jumps
    between blocks instead of reading 300 lines. The outline is read from the
    markup, not from the AX tree: Chrome's full tree puts the folded phone
    navigation ahead of `main`, so its group labels arrive before the page's
    own `h1` and the order it reports is not the order the markup states;
  * every `aria-labelledby`, `aria-describedby` and `aria-controls` pointing at
    an id that exists — a dangling reference is silence, not an error, so
    nothing else in the build catches it;
  * `alt` on images, a `lang` on the page, a name on each navigation landmark.

Named as a limit, not a claim: this is the accessibility tree, not a screen
reader. VoiceOver and NVDA still have to be driven by hand; what runs here is
what a hand pass would find first.

Run:  python e2e/test_a11y_tree.py        (needs the QA stand running)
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
    "/settings/profile", "/settings/sections", "/settings/team", "/help",
]

# Roles a person operates. A node of one of these without a name is announced
# as "кнопка" or "поле" and the person has to guess what it does.
OPERABLE = {"button", "link", "checkbox", "switch", "combobox", "textbox", "tab", "menuitem", "radio", "slider"}

DOM = """
  () => {
    const visible = (el) => {
      const box = el.getBoundingClientRect();
      return box.width > 1 && box.height > 1 && !el.closest('[inert]') && el.getClientRects().length > 0;
    };
    const headings = [...document.querySelectorAll('h1, h2, h3, h4, h5, h6')]
        .filter(visible).map(el => Number(el.tagName[1]));
    const dangling = [];
    for (const attr of ['aria-labelledby', 'aria-describedby', 'aria-controls']) {
      for (const el of document.querySelectorAll(`[${attr}]`)) {
        for (const id of (el.getAttribute(attr) || '').split(/\\s+/).filter(Boolean)) {
          if (!document.getElementById(id)) dangling.push(`${attr}=${id}`);
        }
      }
    }
    return {
      dangling, headings,
      imgsWithoutAlt: [...document.querySelectorAll('img:not([alt])')].length,
      lang: document.documentElement.lang || '',
    };
  }
"""

results: list[tuple[str, bool, str]] = []


def check(name: str, ok: bool, detail: str = "") -> None:
    print(f"  [{'PASS' if ok else 'FAIL'}] {name}" + (f" — {detail}" if detail else ""))
    results.append((name, ok, detail))


def ax_tree(cdp) -> dict:
    """Names, headings and landmarks as Chrome exposes them to a screen reader."""
    tree = cdp.send("Accessibility.getFullAXTree")
    unnamed, navs = [], []
    for node in tree.get("nodes", []):
        if node.get("ignored"):
            continue
        role = (node.get("role") or {}).get("value", "")
        name = ((node.get("name") or {}).get("value") or "").strip()
        if role in OPERABLE and not name:
            unnamed.append(role)
        if role == "navigation":
            navs.append(name)
    return {"unnamed": unnamed, "navs": navs}


def main() -> int:
    with sync_playwright() as p:
        browser = launch(p)
        page = browser.new_page(viewport={"width": 1280, "height": 900})
        cdp = page.context.new_cdp_session(page)
        register(page)
        seed(page)

        for route in ROUTES:
            page.goto(BASE + route)
            page.wait_for_load_state("networkidle")
            page.wait_for_timeout(250)
            tree = ax_tree(cdp)
            dom = page.evaluate(DOM)

            counts = ", ".join(f"{role}x{tree['unnamed'].count(role)}" for role in sorted(set(tree["unnamed"])))
            check(f"{route}: every control has a name in the accessibility tree",
                  not tree["unnamed"], counts)
            check(f"{route}: one h1, and it is the first heading",
                  dom["headings"].count(1) == 1 and dom["headings"][:1] == [1],
                  f"headings={dom['headings'][:6]}")
            skipped = next((f"h{a} -> h{b}" for a, b in zip(dom["headings"], dom["headings"][1:]) if b - a > 1), "")
            check(f"{route}: no heading level is skipped", not skipped, skipped)
            check(f"{route}: every aria reference resolves",
                  not dom["dangling"], ", ".join(sorted(set(dom["dangling"]))[:4]))
            check(f"{route}: navigation landmarks are named", all(tree["navs"]), f"{tree['navs']}")
            check(f"{route}: images carry alt, and the page names its language",
                  dom["imgsWithoutAlt"] == 0 and dom["lang"] != "",
                  f"no-alt={dom['imgsWithoutAlt']} lang={dom['lang']!r}")

        browser.close()

    failed = [name for name, ok, _ in results if not ok]
    print(f"\na11y tree: {len(results) - len(failed)}/{len(results)} checks passed")
    for name in failed:
        print(f"  FAILED: {name}")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())

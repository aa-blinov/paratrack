"""Open the block that hides an element, whatever kind of block it is.

The app used to carry two: a Radix collapsible, whose state lived in
`data-state` on a div and whose trigger was a `<button aria-expanded>`, and a
hand-written `<details>` on the server-rendered screens. Both are one element
now — the browser's own `<details>` — so this reads the element instead of
guessing: a disclosure is open when it carries `open`, and the thing to press
is its `<summary>`. The Radix shapes stay handled, because a screen that has
not been converted yet still answers to them.

Click through the DOM: Playwright's retrying click can land on a control that
slid into the trigger's old spot — the currency select, for one — and that
steals focus from the fields below it.
"""


def is_open(root) -> bool:
    if root.get_attribute("open") is not None:
        return True
    return root.get_attribute("data-state") == "open"


def trigger(root):
    for selector in ("> summary", "> button[aria-expanded]", "> button"):
        found = root.locator(selector).first
        if found.count():
            return found
    return None


def open_disclosure(scope, target: str) -> None:
    """Open the disclosure that holds `target`, if it is closed."""
    holder = scope.page if hasattr(scope, "page") else scope
    for _ in range(4):
        root = holder.locator(f"[data-disclosure]:has({target})")
        if not root.count():
            return
        if is_open(root.first):
            return
        found = trigger(root.first)
        if found is None:
            return
        found.evaluate("node => node.click()")
        holder.wait_for_timeout(300)

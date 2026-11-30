import * as React from "react"
import { cn } from "cn"

/**
 * One disclosure for the whole app, drawn by the browser.
 *
 * The kit used to carry two: a radix collapsible that needed JavaScript and a
 * native `<details>` that six screens wrote out by hand. A disclosure is the
 * one interaction the platform already gets right — `<summary>` is focusable,
 * answers Enter and Space, and stays open across a reload — so the kit keeps
 * that element and nothing else.
 *
 * `open` and `onOpenChange` make it controllable for the screens that lift the
 * state (the "forgot to start?" hint owns it). Without `onOpenChange` it keeps
 * its own state, exactly as `<details>` would.
 *
 * `data-state` mirrors the element's own `open` attribute: a chevron turns by
 * a class (`group-data-[state=open]:rotate-180`), and the e2e audits read the
 * state rather than the attribute.
 */
type DisclosureProps = {
  children: React.ReactNode
  open?: boolean
  onOpenChange?: (open: boolean) => void
  id?: string
  className?: string
}

/** Opens a disclosure from anywhere, by id: the dashboard hint uses this. */
export function openDisclosure(id: string) {
  document.getElementById(id)?.dispatchEvent(new Event("disclosure:open"))
}

export function Disclosure({ children, open = false, onOpenChange, id, className }: DisclosureProps) {
  const ref = React.useRef<HTMLDetailsElement>(null)
  const [own, setOwn] = React.useState(open)
  const controlled = Boolean(onOpenChange)
  const shown = controlled ? open : own

  React.useEffect(() => {
    const el = ref.current
    if (!el) return
    if (el.open !== shown) el.open = shown
    // A fold opened from a header button or a link can start below the fold:
    // «Новый счёт» opened the form at y=901 with the viewport at 0, so the
    // person clicked and saw nothing move. `nearest` scrolls only when the
    // block really is out of view.
    if (shown) el.scrollIntoView({ block: "nearest" })
  }, [shown])

  React.useEffect(() => {
    const el = ref.current
    if (!el) return
    // A field inside a closed disclosure cannot take focus, so the browser's
    // own "please fill this in" would point at nothing: open and let it focus.
    const openUp = () => {
      el.open = true
      onOpenChange?.(true)
      if (!controlled) setOwn(true)
    }
    const show = () => openUp()
    el.addEventListener("invalid", openUp, true)
    el.addEventListener("disclosure:open", show)
    return () => {
      el.removeEventListener("invalid", openUp, true)
      el.removeEventListener("disclosure:open", show)
    }
  }, [controlled, onOpenChange])

  return (
    <details
      ref={ref}
      id={id}
      data-disclosure
      data-state={shown ? "open" : "closed"}
      open={shown}
      onToggle={event => {
        const next = event.currentTarget.open
        onOpenChange?.(next)
        if (!controlled) setOwn(next)
      }}
      className={className}
    >
      {children}
    </details>
  )
}

export function DisclosureTrigger({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <summary
      className={cn(
        "w-full cursor-pointer text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden",
        className
      )}
    >
      {children}
    </summary>
  )
}

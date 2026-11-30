import * as React from "react"
import { cn } from "cn"
import { translate } from "@/i18n"

/**
 * Two densities, one table. `default` is the comfortable one; `dense` is the
 * ledger: the same 12px rows the app has always drawn by hand — collapsed
 * borders, 12px cell padding, no hover. Nine screens wrote that markup out
 * themselves before this prop existed, which is why the app had two tables.
 */
type TableDensity = "default" | "dense"

const DensityContext = React.createContext<TableDensity>("default")

function useDensity(): TableDensity {
  return React.useContext(DensityContext)
}

function Table({
  className,
  density = "default",
  ...props
}: React.ComponentProps<"table"> & { density?: TableDensity }) {
  // A wide table is cut at the card's edge, and nothing on screen says the rest
  // is one swipe away: measured, the deviation column of a project and four of
  // the settings tabs were simply invisible on a phone. The hint appears only
  // while there is something to scroll to.
  const container = React.useRef<HTMLDivElement>(null)
  const [overflowing, setOverflowing] = React.useState(false)
  const [derivedLabel, setDerivedLabel] = React.useState("")
  React.useEffect(() => {
    const node = container.current
    if (!node) return
    const measure = () => setOverflowing(node.scrollWidth > node.clientWidth + 1)
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(node)
    if (node.firstElementChild) observer.observe(node.firstElementChild)
    const labelledBy = props["aria-labelledby"]
    const label = labelledBy
      ? document.getElementById(labelledBy)?.textContent || ""
      : node.closest("[aria-label]")?.getAttribute("aria-label") || ""
    setDerivedLabel(label.trim())
    return () => observer.disconnect()
  }, [props["aria-labelledby"]])
  const regionLabel = props["aria-label"] || derivedLabel || translate(document.documentElement.lang || "ru", "table.region")
  return (
    <DensityContext.Provider value={density}>
      <div
        ref={container}
        data-slot="table-container"
        role={overflowing ? "region" : undefined}
        aria-label={overflowing ? regionLabel : undefined}
        tabIndex={overflowing ? 0 : -1}
        className="relative w-full overflow-x-auto rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
      >
        <table
          data-slot="table"
          data-density={density}
          className={cn(
            "w-full caption-bottom text-sm",
            density === "dense" && "border-collapse",
            className
          )}
          {...props}
        />
      </div>
      {overflowing && (
        <p data-slot="table-scroll-hint" className="mt-1 text-xs text-muted-foreground print:hidden">
          {translate(document.documentElement.lang || "ru", "table.scrollHint")}
        </p>
      )}
    </DensityContext.Provider>
  )
}

function TableHeader({ className, ...props }: React.ComponentProps<"thead">) {
  return (
    <thead
      data-slot="table-header"
      className={cn("[&_tr]:border-b", className)}
      {...props}
    />
  )
}

function TableBody({ className, ...props }: React.ComponentProps<"tbody">) {
  return (
    <tbody
      data-slot="table-body"
      className={cn("[&_tr:last-child]:border-0", className)}
      {...props}
    />
  )
}

function TableFooter({ className, ...props }: React.ComponentProps<"tfoot">) {
  return (
    <tfoot
      data-slot="table-footer"
      className={cn(
        "border-t bg-muted/50 font-medium [&>tr]:last:border-b-0",
        className
      )}
      {...props}
    />
  )
}

function TableRow({ className, ...props }: React.ComponentProps<"tr">) {
  const density = useDensity()
  return (
    <tr
      data-slot="table-row"
      className={cn(
        "border-b transition-colors hover:bg-muted/50 has-aria-expanded:bg-muted/50 data-[state=selected]:bg-muted",
        // A dense ledger row is read, not hovered: the row keeps its hairline
        // and gives the page no extra state to follow.
        density === "dense" && "hover:bg-transparent",
        className
      )}
      {...props}
    />
  )
}

function TableHead({ className, ...props }: React.ComponentProps<"th">) {
  const density = useDensity()
  return (
    <th
      data-slot="table-head"
      className={cn(
        // The header is a label, not data: measured before this, the same
        // caption was 12px and muted on one screen and 14px at full contrast
        // on the next, so a person re-learned how to read every table.
        "h-12 px-3 text-left align-middle text-xs font-medium whitespace-nowrap text-muted-foreground [&:has([role=checkbox])]:pr-0",
        density === "dense" && "h-auto px-3 py-1.5",
        className
      )}
      {...props}
    />
  )
}

function TableCell({ className, ...props }: React.ComponentProps<"td">) {
  const density = useDensity()
  return (
    <td
      data-slot="table-cell"
      className={cn(
        "px-3 py-2.5 align-middle whitespace-nowrap [&:has([role=checkbox])]:pr-0",
        density === "dense" && "px-3 py-1.5",
        className
      )}
      {...props}
    />
  )
}

function TableCaption({
  className,
  ...props
}: React.ComponentProps<"caption">) {
  return (
    <caption
      data-slot="table-caption"
      className={cn("mt-4 text-sm text-muted-foreground", className)}
      {...props}
    />
  )
}

export {
  Table,
  TableHeader,
  TableBody,
  TableFooter,
  TableHead,
  TableRow,
  TableCell,
  TableCaption,
}

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table"
import type { StatsData } from "@/dashboard/types"
import { translate as t } from "@/i18n"

type TeamWeek = NonNullable<StatsData["TeamWeek"]>

// The team's week for a manager (PLAN-04): who tracked what on each day. A day that has
// passed, or is today, under the daily norm carries the word as well as the colour.
export function TeamWeekCard({ week, lang }: { week: TeamWeek; lang: string }) {
  return <Card>
    <CardHeader><CardTitle>{t(lang, "stats.teamWeekTitle")}{week.Span && <span className="ms-2 text-sm font-normal text-muted-foreground">{week.Span}</span>}</CardTitle><CardDescription>{t(lang, "stats.teamWeekBlurb", week.Norm)}</CardDescription></CardHeader>
    <CardContent className="overflow-x-auto p-0">
      <Table density="dense" className="min-w-[44rem]">
        <TableHeader><TableRow className="border-b text-muted-foreground">
          <TableHead scope="col" className="sticky left-0 z-10 bg-card px-3 py-2 text-left font-medium">{t(lang, "stats.person")}</TableHead>
          {week.Days.map(day => <TableHead key={day.Date} scope="col" className={`px-2 py-2 text-right font-medium ${day.Today ? "text-foreground" : ""}`} aria-current={day.Today ? "date" : undefined}>
            <span className="block">{day.Label}</span><span className="block text-xs font-normal">{day.Date}</span>
          </TableHead>)}
          <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "stats.teamTotal")}</TableHead>
        </TableRow></TableHeader>
        <TableBody>
          {week.Rows.map(row => <TableRow key={row.Name} className="border-b last:border-0">
            <TableHead scope="row" className="sticky left-0 z-10 bg-card px-3 py-2 text-left font-medium [overflow-wrap:anywhere]">{row.Name}</TableHead>
            {row.Cells.map((cell, index) => <TableCell key={index} data-below={cell.Below || undefined} title={cell.Below ? t(lang, "stats.teamBelowNorm", week.Norm) : undefined}
              className={`px-2 py-2 text-right tabular-nums ${cell.Below ? "text-destructive" : ""}`}>
              {cell.Label}
              {cell.Below && <span className="block text-xs font-normal">{t(lang, "stats.teamBelowShort", week.Norm)}</span>}
              {cell.Mark && <span className="block text-xs font-normal" title={cell.Note || undefined}>{cell.Mark}</span>}
            </TableCell>)}
            <TableCell className="px-3 py-2 text-right font-medium tabular-nums">{row.Total}</TableCell>
          </TableRow>)}
        </TableBody>
      </Table>
      {/* On a phone the week does not fit: the hint says the days to the right are there. */}
      <p className="px-4 py-2 text-xs text-muted-foreground sm:hidden">{t(lang, "stats.teamScrollHint")}</p>
    </CardContent>
  </Card>
}

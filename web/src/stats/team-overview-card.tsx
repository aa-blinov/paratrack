import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table"
import type { StatsData } from "@/dashboard/types"
import { translate as t } from "@/i18n"

type Overview = NonNullable<StatsData["Overview"]>

// The team's week on one screen for a manager (PLAN-05): each project's plan against the time
// tracked on it, and each person's planned load against the time they have for clients. Over
// plan and overloaded or idle are said in words, not only in colour.
export function TeamOverviewCard({ overview, lang }: { overview: Overview; lang: string }) {
  return <Card>
    <CardHeader><CardTitle>{t(lang, "stats.overviewTitle")}{overview.Span && <span className="ms-2 text-sm font-normal text-muted-foreground">{overview.Span}</span>}</CardTitle><CardDescription>{t(lang, "stats.overviewBlurb", overview.DayNorm)}</CardDescription></CardHeader>
    <CardContent className="grid gap-6 lg:grid-cols-2 lg:items-start">
      <section aria-label={t(lang, "stats.overviewProjects")} className="order-last grid gap-2 overflow-x-auto lg:order-none">
        <h2 className="type-subsection">{t(lang, "stats.overviewProjects")}</h2>
        {overview.Projects.length === 0 ? <p className="text-sm text-muted-foreground">{t(lang, "stats.overviewNoProjects")}</p> : <>
          <div className="grid gap-2 lg:hidden">{overview.Projects.map(row => <article key={row.Name} className="grid gap-1 rounded-md border p-3">
            <strong className="min-w-0 [overflow-wrap:anywhere]">{row.Name}</strong>
            <dl className="grid grid-cols-2 gap-2 text-xs text-muted-foreground">
              <div><dt>{t(lang, "stats.overviewPlan")}</dt><dd className="mt-1 font-mono text-sm tabular-nums text-foreground">{row.Plan}</dd></div>
              <div><dt>{t(lang, "stats.overviewFact")}</dt><dd className={`mt-1 font-mono text-sm tabular-nums ${row.Over ? "text-destructive" : "text-foreground"}`}>{row.Fact}{row.Over && <span className="block text-xs font-normal">{t(lang, "stats.overviewOver")}</span>}</dd></div>
            </dl>
          </article>)}</div>
          <div className="hidden lg:block"><Table density="dense" className="min-w-[20rem]" aria-label={t(lang, "stats.overviewProjects")}>
            <TableHeader><TableRow className="border-b text-left text-muted-foreground">
              <TableHead scope="col" className="px-2 py-2 font-medium">{t(lang, "stats.overviewProject")}</TableHead>
              <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "stats.overviewPlan")}</TableHead>
              <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "stats.overviewFact")}</TableHead>
            </TableRow></TableHeader>
            <TableBody>{overview.Projects.map(row => <TableRow key={row.Name} className="border-b last:border-0">
              <TableHead scope="row" className="px-2 py-2 text-left font-medium [overflow-wrap:anywhere]">{row.Name}</TableHead>
              <TableCell className="px-2 py-2 text-right tabular-nums">{row.Plan}</TableCell>
              <TableCell className={`px-2 py-2 text-right tabular-nums ${row.Over ? "text-destructive" : ""}`}>
                {row.Fact}
                {row.Over && <span className="block text-xs font-normal">{t(lang, "stats.overviewOver")}</span>}
              </TableCell>
            </TableRow>)}</TableBody>
          </Table></div>
        </>}
      </section>
      <section aria-label={t(lang, "stats.overviewPeople")} className="order-first grid gap-2 overflow-x-auto lg:order-none">
        <h2 className="type-subsection">{t(lang, "stats.overviewPeople")}</h2>
        <div className="hidden lg:block"><Table density="dense" className="min-w-[26rem]" aria-label={t(lang, "stats.overviewPeople")}>
          <TableHeader><TableRow className="border-b text-left text-muted-foreground">
            <TableHead scope="col" className="px-2 py-2 font-medium">{t(lang, "stats.overviewName")}</TableHead>
            <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "stats.overviewPlanned")}</TableHead>
            <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "stats.overviewAvailable")}</TableHead>
            <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "stats.overviewTracked")}</TableHead>
            <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "stats.overviewLoad")}</TableHead>
          </TableRow></TableHeader>
          <TableBody>{overview.People.map(row => <TableRow key={row.Name} className="border-b last:border-0">
            <TableHead scope="row" className="px-2 py-2 text-left font-medium [overflow-wrap:anywhere]">{row.Name}</TableHead>
            <TableCell className="px-2 py-2 text-right tabular-nums">{row.Planned}</TableCell>
            <TableCell className="px-2 py-2 text-right tabular-nums">{row.Available}</TableCell>
            <TableCell className="px-2 py-2 text-right tabular-nums">{row.Tracked}</TableCell>
            <TableCell className={`px-2 py-2 text-right ${row.Over ? "text-destructive" : ""}`}>{row.Mark}</TableCell>
          </TableRow>)}</TableBody>
        </Table></div>
        <div className="grid gap-2 lg:hidden">{overview.People.map(row => <article key={row.Name} className="grid gap-2 rounded-md border p-3">
          <div className="flex flex-wrap items-baseline justify-between gap-2"><strong className="min-w-0 [overflow-wrap:anywhere]">{row.Name}</strong><span className={`font-mono text-sm ${row.Over ? "text-destructive" : ""}`}>{row.Mark}</span></div>
          <dl className="grid grid-cols-3 gap-2 text-xs text-muted-foreground">
            <div><dt>{t(lang, "stats.overviewPlanned")}</dt><dd className="mt-1 font-mono text-sm tabular-nums text-foreground">{row.Planned}</dd></div>
            <div><dt>{t(lang, "stats.overviewAvailable")}</dt><dd className="mt-1 font-mono text-sm tabular-nums text-foreground">{row.Available}</dd></div>
            <div><dt>{t(lang, "stats.overviewTracked")}</dt><dd className="mt-1 font-mono text-sm tabular-nums text-foreground">{row.Tracked}</dd></div>
          </dl>
        </article>)}</div>
      </section>
    </CardContent>
  </Card>
}

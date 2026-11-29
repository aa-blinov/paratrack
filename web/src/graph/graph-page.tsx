import * as React from "react"
import { ArrowLeft, Play, Printer } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { translate as t } from "@/i18n"
import type { GraphData } from "@/dashboard/types"
import { activityColor } from "@/lib/activity-color"
import { DateTimeField } from "@/components/date-field"
import { SegmentedControl } from "@/components/segmented"
import { mountTimeline, type TimelineData } from "./timeline-chart"
import { ColorMark } from "@/components/color-mark"

const periods = ["today", "yesterday", "week", "last_week", "month", "last_month"] as const

function queryFor(data: GraphData, period = data.Period.Label, keepFilters = true) {
  const query = new URLSearchParams({ period })
  if (period === "custom") {
    query.set("start", data.PeriodStartInput)
    query.set("end", data.PeriodEndInput)
  }
  if (keepFilters) {
    if (data.ProjectFilter) query.set("project", data.ProjectFilter)
    if (data.TagFilter) query.set("tag", data.TagFilter)
    if (data.PersonFilter) query.set("person", String(data.PersonFilter))
  }
  return `?${query}`
}

// ECharts is a shared script: loaded once for the page, whichever mounts first. A failed
// load takes its tag out, so the next mount asks again instead of waiting on a script that
// will never fire its load event.
function loadECharts(): Promise<void> {
  if ("echarts" in window) return Promise.resolve()
  const existing = document.querySelector<HTMLScriptElement>('script[data-paratrack-react-echarts]')
  return new Promise((resolve, reject) => {
    const script = existing ?? document.createElement("script")
    if (!existing) {
      script.src = "/static/js/echarts.min.js"
      script.async = true
      script.dataset.paratrackReactEcharts = "true"
      document.head.appendChild(script)
    }
    script.addEventListener("load", () => resolve(), { once: true })
    script.addEventListener("error", () => {
      script.remove()
      reject(new Error("ECharts did not load"))
    }, { once: true })
  })
}

function parseTimeline(json: string): TimelineData {
  try {
    const parsed = JSON.parse(json) as Partial<TimelineData>
    return { hasData: Boolean(parsed.hasData), hours: parsed.hours ?? [], series: parsed.series ?? [] }
  } catch {
    return { hasData: false, hours: [], series: [] }
  }
}

export function GraphPage({ data }: { data: GraphData }) {
  const lang = data.Lang
  const canvasRef = React.useRef<HTMLDivElement>(null)
  const legendRef = React.useRef<HTMLDivElement>(null)
  const [chartBuilt, setChartBuilt] = React.useState(false)
  const [chartFailed, setChartFailed] = React.useState(false)
  const timeline = React.useMemo(() => parseTimeline(data.ChartJSON), [data.ChartJSON])
  const hasChart = timeline.hasData
  React.useEffect(() => {
    if (!hasChart) return
    let cleanup: (() => void) | undefined
    let alive = true
    void loadECharts().then(() => {
      if (alive && canvasRef.current) {
        cleanup = mountTimeline(canvasRef.current, timeline, legendRef.current, lang, () => setChartBuilt(true))
      }
    }, () => {
      if (alive) setChartFailed(true)
    })
    return () => { alive = false; cleanup?.() }
  }, [hasChart, timeline, lang])
  const filtered = Boolean(data.ProjectFilter || data.TagFilter || data.PersonFilter)
  const canShowGraph = data.Chart.hasData

  return <main className="mx-auto w-full max-w-6xl space-y-5">
    <header><h1 className="text-2xl font-semibold tracking-tight">{t(lang, "graph.title")}</h1><p className="mt-1 text-sm text-muted-foreground">{t(lang, "graph.pageBlurb")}</p></header>
    <a href={`/stats${queryFor(data)}`} className="inline-flex items-center gap-1 py-1 text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"><ArrowLeft aria-hidden="true" className="size-4" />{t(lang, "nav.stats")}</a>

    <SegmentedControl
      label={t(lang, "goals.period")}
      value={data.Period.Label}
      options={[...periods.map(period => ({ key: period, label: t(lang, period === "today" ? "dash.today" : `stats.${period === "last_week" ? "lastWeek" : period === "last_month" ? "lastMonth" : period}`), href: queryFor(data, period) })),
        { key: "custom", label: t(lang, "graph.customPeriod"), href: queryFor(data, "custom") }]}
      trailing={<Button type="button" variant="ghost" className="ms-auto" onClick={() => window.print()}><Printer aria-hidden="true" />{t(lang, "graph.print")}</Button>}
    />

    {/* The custom range is one of the periods: its fields belong to it, not
        to «Сегодня», where they read as a second, competing period. */}
    {data.Period.Label === "custom" && <form method="get" action="/graph" className="no-print flex flex-wrap items-end gap-3 rounded-xl border bg-card p-3">
      <div className="grid gap-1.5"><Label htmlFor="graph-start">{t(lang, "graph.customFrom")}</Label><DateTimeField id="graph-start" name="start" defaultValue={data.PeriodStartInput} required /></div>
      <div className="grid gap-1.5"><Label htmlFor="graph-end">{t(lang, "graph.customTo")}</Label><DateTimeField id="graph-end" name="end" defaultValue={data.PeriodEndInput} required /></div>
      <input type="hidden" name="period" value="custom" />
      {data.ProjectFilter && <input type="hidden" name="project" value={data.ProjectFilter} />}
      {data.TagFilter && <input type="hidden" name="tag" value={data.TagFilter} />}
      {data.PersonFilter > 0 && <input type="hidden" name="person" value={String(data.PersonFilter)} />}
      <Button type="submit">{t(lang, "graph.applyPeriod")}</Button>
    </form>}

    {filtered && <div role="status" className="flex flex-wrap items-center gap-3 rounded-xl border bg-card p-3 text-sm">
      <span className="text-muted-foreground">{t(lang, "graph.scope")}</span>{data.ProjectFilter && <strong>{data.ProjectName}</strong>}{data.TagFilter && <strong>#{data.TagFilter}</strong>}{data.PersonFilter > 0 && <strong>{data.PersonName}</strong>}
      <Button asChild variant="ghost" size="sm" className="ms-auto"><a href={queryFor(data, data.Period.Label, false)}>{t(lang, "stats.clearFilters")}</a></Button>
    </div>}

    <Card>
      <CardHeader><CardTitle>{t(lang, "graph.subtitle")}</CardTitle></CardHeader>
      <CardContent>
        {canShowGraph ? <>
          <div className="echart-wrap min-w-0" id="echart-wrap">
            <div className="relative min-w-0">
              {chartFailed && <p role="alert" className="absolute inset-0 grid place-items-center text-sm text-destructive">{t(lang, "err.generic")}</p>}
              {!chartBuilt && !chartFailed && <div id="echart-skeleton" className="sk-chart absolute inset-0" aria-hidden="true"><span style={{ height: "38%" }} /><span style={{ height: "62%" }} /><span style={{ height: "48%" }} /><span style={{ height: "78%" }} /><span style={{ height: "55%" }} /><span style={{ height: "70%" }} /><span style={{ height: "42%" }} /></div>}
              <div ref={canvasRef} id="echart-canvas" className="echart-canvas w-full" style={{ height: 380 }} role="img" aria-label={`${t(lang, "graph.subtitle")}. ${t(lang, "graph.totalTracked")} ${data.Chart.totalLabel}. ${data.Chart.legend.map(item => item.name).join(", ")}`} />
            </div>
          </div>
          <p className="mt-3 text-sm"><span className="text-muted-foreground">{t(lang, "graph.totalTracked")} </span><strong className="font-mono tabular-nums">{data.Chart.totalLabel}</strong></p>
          {data.RunningCount > 0 && <p role="note" className="mt-1 text-sm text-muted-foreground" data-stats-running>{t(lang, "stats.running", data.RunningCount, data.RunningTotal)}</p>}
        </> : <div className="py-8">
          {/* Без text-center: заголовок карточки стоит слева, и пустое
              состояние по центру под ним читалось как ошибка вёрстки. */}
          <p className="font-medium">{t(lang, "graph.noData")}</p>
          {data.RunningCount > 0 && <p role="note" className="mt-1 text-sm text-muted-foreground" data-stats-running>{t(lang, "stats.running", data.RunningCount, data.RunningTotal)}</p>}
          {filtered ? <><p className="mt-1 text-sm text-muted-foreground">{t(lang, "graph.noDataFiltered")}</p><Button asChild variant="ghost" size="sm" className="mt-3"><a href={queryFor(data, data.Period.Label, false)}>{t(lang, "stats.clearFilters")}</a></Button></> : <><p className="mt-1 text-sm text-muted-foreground">{t(lang, "graph.noDataHint")}</p><Button asChild size="sm" className="mt-3"><a href="/"><Play aria-hidden="true" />{t(lang, "graph.noDataCta")}</a></Button></>}
        </div>}
      </CardContent>
    </Card>

    {canShowGraph && <Card><CardHeader><CardTitle>{t(lang, "graph.legend")}</CardTitle></CardHeader><CardContent><div ref={legendRef} className="flex flex-wrap gap-2" id="legend-chips">
      {data.Chart.legend.map((item, index) => <Button variant="ghost" key={`${item.name}:${index}`} type="button" className="legend-chip inline-flex max-w-full items-center gap-2 rounded-full border px-3 py-1.5 text-sm hover:bg-muted" data-series-index={index} aria-pressed="true" title={t(lang, "graph.toggleSeries", item.name)}>
        <ColorMark color={activityColor(item.color)} /><span className="truncate">{item.name}</span>
      </Button>)}
    </div></CardContent></Card>}
  </main>
}

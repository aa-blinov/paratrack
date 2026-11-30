import { formatShare } from "@/lib/utils"
import { requestConfirmation } from "@/components/confirmation-dialog"
import * as React from "react"
import { BarChart3, Plus, Trash2, X } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { EmptyState } from "@/components/empty-state"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { DisclosureSection } from "@/components/disclosure-section"
import { translate as t } from "@/i18n"
import type { Session, StatsData } from "@/dashboard/types"
import { activityColor } from "@/lib/activity-color"
import { DateTimeField } from "@/components/date-field"
import { SegmentedControl } from "@/components/segmented"
import { responseMessage } from "@/lib/response-message"
import { ColorMark } from "@/components/color-mark"
import { formatDate } from "@/lib/date-format"
import { TeamWeekCard } from "@/stats/team-week-card"
import { DayMarkCard } from "@/stats/day-mark-card"
import { TeamOverviewCard } from "@/stats/team-overview-card"

const periods = ["today", "yesterday", "week", "last_week", "month", "last_month"]

// periodName maps a ?period= value onto its switcher label. "today" is the
// dashboard's word for the same window, so the two screens say the same thing.
function periodName(lang: string, period: string) {
  return t(lang, period === "today" ? "dash.today" : `stats.${period === "last_week" ? "lastWeek" : period === "last_month" ? "lastMonth" : period}`)
}

function queryFor(data: StatsData, period = data.Period.Label, project = data.ProjectFilter, tag = data.TagFilter, person = data.PersonFilter) {
  const query = new URLSearchParams({ period })
  if (period === "custom") {
    query.set("start", data.PeriodStartInput)
    query.set("end", data.PeriodEndInput)
  }
  if (project) query.set("project", project)
  if (tag) query.set("tag", tag)
  if (person) query.set("person", String(person))
  return `/stats?${query}`
}

// send reports "queued" when the offline layer took the write: the body is a
// promise to send, not a done edit. A queued action must not reload the page —
// the network-first service worker would serve offline.html while the queue
// still holds the click — and the replay reloads the page when the queue
// drains, so the edit lands on screen without another round trip.
async function send(url: string, method: string, body: URLSearchParams | undefined, csrf: string) {
  const response = await fetch(url, { method, credentials: "same-origin", body, headers: { "X-CSRF-Token": csrf, ...(body ? { "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8" } : {}) } })
  if (response.headers.get("X-Offline-Queued")) return "queued"
  if (!response.ok) throw new Error(await responseMessage(response))
  return "saved"
}

// A session longer than this is worth splitting (TIME-18). The save still goes
// through once the person confirms it.
const LONG_SESSION_MINUTES = 10 * 60

function clockMinutes(value: string): number | null {
  const match = /^(\d{1,3}):([0-5]\d)$/.exec(value.trim())
  return match ? Number(match[1]) * 60 + Number(match[2]) : null
}

// The editor sends start and end as local "YYYY-MM-DDTHH:MM" values.
function spanMinutes(start: string, end: string): number | null {
  const from = Date.parse(start)
  const to = Date.parse(end)
  return Number.isNaN(from) || Number.isNaN(to) ? null : (to - from) / 60000
}

function resultingMinutes(patch: { start_at?: string; end_at?: string; duration?: string }, start: string, end: string): number | null {
  if (patch.duration !== undefined) return clockMinutes(patch.duration)
  if (patch.start_at !== undefined || patch.end_at !== undefined) return spanMinutes(start, end)
  return null
}

function EditableSession({ data, session, onRemove }: { data: StatsData; session: Session; onRemove: (id: number) => void }) {
  const [start, setStart] = React.useState(session.StartInput || "")
  const [end, setEnd] = React.useState(session.EndInput || "")
  const [duration, setDuration] = React.useState(session.DurationInput)
  const [note, setNote] = React.useState(session.Note)
  const [project, setProject] = React.useState(session.ProjectID ? String(session.ProjectID) : "")
  const [tag, setTag] = React.useState("")
  const [error, setError] = React.useState("")
  const busy = React.useRef(false)

  // Only the field that changed is sent. The stored note travels with it, because
  // the server writes the note on every update. Sending every field would rewrite
  // the others too: a duration shown in minutes drops its seconds, and the end
  // moves with it.
  async function save(patch: Partial<{ start_at: string; end_at: string; duration: string; note: string }>) {
    // Held for the whole save, the confirmation included: the field losing focus
    // to the dialog would otherwise start a second save over the first one.
    if (busy.current) return
    busy.current = true
    try {
      const length = resultingMinutes(patch, start, end)
      if (length !== null && length > LONG_SESSION_MINUTES && !(await requestConfirmation(t(data.Lang, "stats.longSessionConfirm")))) return
      const body = new URLSearchParams({ note: session.Note ?? "", ...patch })
      setError("")
      if (await send(`/api/sessions/${session.ID}`, "PATCH", body, data.CSRFToken) === "queued") return
      window.location.reload()
    } catch (cause) { setError(cause instanceof Error ? cause.message : t(data.Lang, "err.generic")) }
    finally { busy.current = false }
  }

  function commitDuration() { if (duration !== session.DurationInput) void save({ duration }) }
  function commitNote() { if (note !== session.Note) void save({ note }) }

  // Enter saves like leaving the field. A composition in progress is not a finished
  // entry: Enter there only picks the word, so it must not save.
  function commitOnEnter(event: React.KeyboardEvent<HTMLInputElement>, commit: () => void) {
    // The default action is cancelled: a confirmation opened by this key takes focus,
    // and the same keypress would otherwise press its first button.
    if (event.key === "Enter" && !event.nativeEvent.isComposing) { event.preventDefault(); commit() }
  }

  // A project change touches this entry only. The user confirms it first, and the
  // select goes back to the stored project if the confirmation is refused.
  async function changeProject(next: string) {
    // The confirmation names what the change moves: a project put on an activity that has
    // none carries every entry of that activity without a project of its own.
    let impact: { binds: boolean; sessions: number; hours: string } | null = null
    if (next) {
      try {
        const response = await fetch(`/api/sessions/${session.ID}/project-impact?project_id=${encodeURIComponent(next)}`, { credentials: "same-origin", headers: { Accept: "application/json" } })
        if (response.ok) impact = await response.json()
      } catch {
        impact = null
      }
    }
    const message = impact?.binds
      ? t(data.Lang, "stats.projectConfirmBinds", session.ActivityName, impact.sessions, impact.hours)
      : t(data.Lang, "stats.projectConfirm", session.ActivityName)
    const confirmed = await requestConfirmation(message, { title: t(data.Lang, "stats.changeProject") })
    if (!confirmed) {
      setProject(session.ProjectID ? String(session.ProjectID) : "")
      return
    }
    setProject(next)
    // Only the project is sent, with the stored note: the edit rewrites the note, and
    // the other fields are left out so a zero-length entry can change its project.
    if (busy.current) return
    busy.current = true
    setError("")
    try { if (await send(`/api/sessions/${session.ID}`, "PATCH", new URLSearchParams({ note: session.Note ?? "", project_id: next }), data.CSRFToken) === "queued") return; window.location.reload() }
    catch (cause) { setError(cause instanceof Error ? cause.message : t(data.Lang, "err.generic")) }
    finally { busy.current = false }
  }

  async function addTag(event?: React.FormEvent) {
    event?.preventDefault()
    const name = tag.trim()
    if (!name) return
    try { if (await send(`/api/sessions/${session.ID}/tags`, "POST", new URLSearchParams({ name }), data.CSRFToken) === "queued") return; window.location.reload() }
    catch (cause) { setError(cause instanceof Error ? cause.message : t(data.Lang, "err.generic")) }
  }

  async function removeTag(name: string) {
    try { if (await send(`/api/sessions/${session.ID}/tags?name=${encodeURIComponent(name)}`, "DELETE", undefined, data.CSRFToken) === "queued") return; window.location.reload() }
    catch (cause) { setError(cause instanceof Error ? cause.message : t(data.Lang, "err.generic")) }
  }

  const fields = <>
    <div className="grid min-w-0 gap-1.5"><Label htmlFor={`session-${session.ID}-0`} className="text-xs">{t(data.Lang, "dash.startLabel")}</Label><DateTimeField id={`session-${session.ID}-0`} style={{ fontSize: 16 }} onValueChange={setStart} onCommit={next => { if (next && next !== session.StartInput) void save({ start_at: next }) }} defaultValue={session.StartInput || ""} ariaLabel={`${t(data.Lang, "dash.startLabel")} — ${session.ActivityName}`} /></div>
    <div className="grid min-w-0 gap-1.5"><Label htmlFor={`session-${session.ID}-1`} className="text-xs">{t(data.Lang, "stats.end")}</Label><DateTimeField id={`session-${session.ID}-1`} style={{ fontSize: 16 }} onValueChange={setEnd} onCommit={next => { if (next && next !== session.EndInput) void save({ end_at: next }) }} defaultValue={session.EndInput || ""} ariaLabel={`${t(data.Lang, "stats.end")} — ${session.ActivityName}`} /></div>
    <div className="grid min-w-0 gap-1.5"><Label htmlFor={`session-${session.ID}-2`} className="text-xs">{t(data.Lang, "dash.duration")}</Label><Input id={`session-${session.ID}-2`} aria-label={`${t(data.Lang, "dash.duration")} — ${session.ActivityName}`} title={t(data.Lang, "stats.durationTitle")} placeholder={t(data.Lang, "ph.duration")} value={duration} onChange={event => setDuration(event.target.value)} onBlur={commitDuration} onKeyDown={event => commitOnEnter(event, commitDuration)} /><p className="text-xs text-muted-foreground">{t(data.Lang, "stats.durationFormat")}</p></div>
    <div className="grid min-w-0 gap-1.5"><Label htmlFor={`session-${session.ID}-3`} className="text-xs">{t(data.Lang, "stats.note")}</Label><Input id={`session-${session.ID}-3`} aria-label={`${t(data.Lang, "stats.note")} — ${session.ActivityName}`} placeholder={t(data.Lang, "dash.noteShort")} value={note} onChange={event => setNote(event.target.value)} onBlur={commitNote} onKeyDown={event => commitOnEnter(event, commitNote)} /></div>
    <div className="grid min-w-0 gap-1.5"><Label htmlFor={`session-${session.ID}-4`} className="text-xs">{t(data.Lang, "stats.sessionProject")}</Label><Select value={project} onValueChange={value => void changeProject(value)}><SelectTrigger id={`session-${session.ID}-4`} aria-label={`${t(data.Lang, "stats.sessionProject")}: ${session.ActivityName}`} style={{ fontSize: 16 }}><SelectValue /></SelectTrigger><SelectContent>{data.Projects.filter(item => !item.Archived || item.ID === session.ProjectID).map(item => <SelectItem key={item.ID} value={String(item.ID)}>{item.Name}</SelectItem>)}</SelectContent></Select></div>
  </>
  return <>
    <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">{fields}</div>
    <div className="mt-2 flex flex-wrap items-center gap-2">
      {session.Tags?.map(item => <Badge key={item.ID} variant="outline" className="gap-1"><a href={queryFor(data, data.Period.Label, data.ProjectFilter, item.Name, data.PersonFilter)} title={t(data.Lang, "stats.filterByTag")} className="underline-offset-4 hover:underline">#{item.Name}</a><Button variant="ghost" size="icon-sm" type="button" aria-label={`${t(data.Lang, "stats.removeTag")} ${item.Name}`} onClick={() => void removeTag(item.Name)}><X aria-hidden="true" className="size-3" /></Button></Badge>)}
      <form className="flex max-w-xs items-center gap-1" onSubmit={addTag}><Input list="known-tags-all" aria-label={`${t(data.Lang, "stats.addTag")} — ${session.ActivityName}`} placeholder={t(data.Lang, "stats.addTag")} value={tag} onChange={event => setTag(event.target.value)} /><Button type="submit" size="icon" variant="outline" aria-label={t(data.Lang, "stats.attachTag")}><Plus aria-hidden="true" /></Button></form>
      <Button type="button" size="icon" variant="ghost" className="ml-auto text-destructive" disabled={session.Locked} title={session.Locked ? session.LockNote : t(data.Lang, "stats.deleteSession")} aria-label={t(data.Lang, "stats.deleteSession")} onClick={async () => await requestConfirmation(t(data.Lang, "stats.confirmDelete")) && onRemove(session.ID)}><Trash2 aria-hidden="true" /></Button>
    </div>
    {session.Locked && <p className="mt-2 text-xs text-muted-foreground">{session.LockNote}</p>}
    {error && <p role="alert" className="mt-2 text-xs text-destructive">{error}</p>}
  </>
}

export function StatsPage({ data }: { data: StatsData }) {
  const [error, setError] = React.useState("")
  const lang = data.Lang || "en"
  // The sessions card is an editor, not part of the report. On a phone it
  // starts folded so the first screen answers "where did the time go"; on a
  // wide screen the fold is irrelevant and the content is always shown.
  const [editorOpen, setEditorOpen] = React.useState(false)
  async function removeSession(id: number) {
    try { if (await send(`/api/sessions/${id}`, "DELETE", undefined, data.CSRFToken) === "queued") return; window.location.reload() }
    catch (cause) { setError(cause instanceof Error ? cause.message : t(lang, "err.generic")) }
  }
  const periodLabel = data.Period.Label === "custom"
    ? `${formatDate(data.PeriodStartInput.slice(0, 10), lang)} — ${formatDate(data.PeriodEndInput.slice(0, 10), lang)}`
    : periodName(lang, data.Period.Label)
  const graphQuery = new URLSearchParams({ period: data.Period.Label })
  if (data.ProjectFilter) graphQuery.set("project", data.ProjectFilter)
  if (data.TagFilter) graphQuery.set("tag", data.TagFilter)
  if (data.PersonFilter) graphQuery.set("person", String(data.PersonFilter))
  return <main className="mx-auto grid w-full max-w-6xl gap-4">
    <header><h1 className="type-page">{t(lang, "stats.title")}</h1></header>
    {data.Mods?.graph !== false && <a className="inline-flex items-center gap-2 py-1 text-sm underline underline-offset-4" href={`/graph?${graphQuery}`}><BarChart3 aria-hidden="true" className="size-4" />{data.ProjectFilter || data.TagFilter || data.PersonFilter ? t(lang, "stats.viewGraph") : t(lang, "stats.viewGraphAll")}</a>}
    <SegmentedControl label={t(lang, "stats.title")} value={data.Period.Label} options={[...periods.map(period => ({ key: period, label: periodName(lang, period), href: queryFor(data, period) })),
      { key: "custom", label: t(lang, "graph.customPeriod"), href: queryFor(data, "custom") }]} />
    {/* «Свои даты» was on the graph and missing here, so the same range could
        be charted but not totalled. */}
    {data.Period.Label === "custom" && <form method="get" action="/stats" className="flex flex-wrap items-end gap-3 rounded-xl border bg-card p-3">
      <div className="grid gap-1.5"><Label htmlFor="stats-start">{t(lang, "graph.customFrom")}</Label><DateTimeField id="stats-start" name="start" defaultValue={data.PeriodStartInput} required /></div>
      <div className="grid gap-1.5"><Label htmlFor="stats-end">{t(lang, "graph.customTo")}</Label><DateTimeField id="stats-end" name="end" defaultValue={data.PeriodEndInput} required /></div>
      <input type="hidden" name="period" value="custom" />
      {data.ProjectFilter && <input type="hidden" name="project" value={data.ProjectFilter} />}
      {data.TagFilter && <input type="hidden" name="tag" value={data.TagFilter} />}
      {data.PersonFilter > 0 && <input type="hidden" name="person" value={String(data.PersonFilter)} />}
      <Button type="submit">{t(lang, "graph.applyPeriod")}</Button>
    </form>}
    <Card><CardContent className="grid gap-3 p-3 sm:grid-cols-2">
      <div className="flex flex-wrap items-baseline justify-between gap-2"><span className="text-sm font-medium">{t(lang, "stats.total")} <span className="font-normal text-muted-foreground">{periodLabel}</span></span><span data-stats-total className="font-mono text-base font-semibold tabular-nums">{data.Total}</span></div>
      {data.AmountTotal && <div className="flex flex-wrap items-baseline justify-between gap-2"><span className="text-sm font-medium">{t(lang, "stats.amount")}</span><span data-stats-amount className="font-mono text-base font-semibold tabular-nums">{data.AmountTotal}</span></div>}
      {(data.UnpricedNote || data.Unpriced) && <p data-stats-unpriced className="text-xs text-muted-foreground">{data.UnpricedNote || t(lang, data.Unpriced === 1 ? "stats.amountUnpricedOne" : "stats.amountUnpricedMany", data.Unpriced || 0)}</p>}
    </CardContent></Card>
    {data.Overview && <TeamOverviewCard overview={data.Overview} lang={lang} />}
    {data.TeamWeek && <TeamWeekCard week={data.TeamWeek} lang={lang} />}
    {data.MarkWeek && <DayMarkCard week={data.MarkWeek} lang={lang} csrfToken={data.CSRFToken} />}
    {!!data.People?.length && <div className="flex flex-wrap items-center gap-2"><Label htmlFor="stats-person">{t(lang, "stats.person")}</Label><Select value={String(data.PersonFilter || "all")} onValueChange={value => { window.location.href = queryFor(data, data.Period.Label, data.ProjectFilter, data.TagFilter, value === "all" ? 0 : Number(value)) }}><SelectTrigger id="stats-person" className="w-full max-w-xs"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="all">{t(lang, "stats.everyone")}</SelectItem>{data.People.map(person => <SelectItem key={person.ID} value={String(person.ID)}>{person.Name}</SelectItem>)}</SelectContent></Select></div>}
    {(data.TagFilter || data.ProjectFilter) && <Card><CardContent className="flex flex-wrap items-center gap-2 p-3"><span className="text-xs uppercase text-muted-foreground">{t(lang, "stats.filteredBy")}</span>{data.ProjectFilter && <Badge variant="secondary">{data.ProjectFilter}</Badge>}{data.TagFilter && <Badge variant="secondary">#{data.TagFilter}</Badge>}<Button asChild size="sm" variant="ghost" className="ml-auto"><a href={queryFor(data, data.Period.Label, "", "")}>{t(lang, "stats.clearFilters")}</a></Button></CardContent></Card>}

    <Card><CardHeader><CardTitle>{t(lang, "stats.breakdown")}</CardTitle><p className="text-sm text-muted-foreground">{t(lang, "stats.shareOfPeriod")}</p><p className="text-sm text-muted-foreground">{t(lang, "stats.projectClickHint")}</p></CardHeader><CardContent className="grid gap-3">
      {/* «Сколько всего» — первый ответ на первый экран: человек пришёл за
          этим числом, а раньше оно стояло внизу, под всеми строками. */}
      <div className="flex items-baseline justify-between gap-3 rounded-md bg-muted/40 px-3 py-2"><span className="text-sm font-medium">{t(lang, "stats.total")}</span><span className="font-mono text-base font-semibold tabular-nums">{data.Total}</span></div>
      <p className="text-sm text-muted-foreground">{t(lang, "stats.amountHint")}</p>
      {data.RunningCount > 0 && <p role="note" className="text-sm text-muted-foreground" data-stats-running>{t(lang, "stats.running", data.RunningCount, data.RunningTotal)}</p>}
      {data.Projects?.length > 0 && <div className="flex flex-wrap gap-1"><a data-touch-chip href={queryFor(data, data.Period.Label, "")} className={`rounded-md px-2 py-1 text-xs ${!data.ProjectFilter ? "bg-primary text-primary-foreground" : "hover:bg-muted"}`}>{t(lang, "stats.all")}</a>{data.Projects.map(project => <a data-touch-chip key={project.ID} title={project.Name} href={queryFor(data, data.Period.Label, project.Slug)} className={`inline-flex max-w-full items-center gap-2 rounded-md px-2 py-1 text-xs ${data.ProjectFilter === project.Slug ? "bg-primary text-primary-foreground" : "hover:bg-muted"}`}><ColorMark color={project.Color} /><span className="truncate">{project.Name}</span></a>)}</div>}
      {!!data.AllTagNames?.length && <div className="flex flex-wrap items-center gap-1" data-tag-filter><span className="mr-1 text-xs font-medium text-muted-foreground">{t(lang, "stats.tagFilter")}</span><a data-touch-chip href={queryFor(data, data.Period.Label, data.ProjectFilter, "")} className={`rounded-md px-2 py-1 text-xs ${!data.TagFilter ? "bg-primary text-primary-foreground" : "hover:bg-muted"}`}>{t(lang, "stats.all")}</a>{data.AllTagNames.map(name => <a data-touch-chip key={name} href={queryFor(data, data.Period.Label, data.ProjectFilter, name)} className={`rounded-md px-2 py-1 text-xs ${data.TagFilter === name ? "bg-primary text-primary-foreground" : "hover:bg-muted"}`}>#{name}</a>)}</div>}
      {data.ByProject?.length ? <><div className="grid min-w-0 gap-3">{data.ByProject.map(project => <section key={`${project.ProjectID}:${project.ProjectName}`} className="min-w-0 rounded-md border"><div className="grid gap-2 p-3"><div className="flex items-start justify-between gap-3 text-sm font-semibold"><div className="flex min-w-0 items-start gap-2"><ColorMark color={project.Color} />{project.Slug ? <a className="min-w-0 break-words hover:underline" href={`/projects/${project.Slug}`}>{project.ProjectName}</a> : <span className="min-w-0 break-words">{project.ProjectName}</span>}</div><div className="flex shrink-0 flex-col items-end gap-0.5 text-right"><span data-share className="whitespace-nowrap font-mono">{project.Duration}, {formatShare(project.Share, lang)}</span>{project.Amount && <span data-project-amount className="whitespace-nowrap font-mono text-sm font-medium">{project.Amount}</span>}</div></div>{/* The bar answers "which project took the week" at a glance; the figures beside it answer "how much" for whoever needs the number. */}<div role="img" aria-label={`${project.ProjectName}: ${t(lang, "stats.amountBar")} ${formatShare(project.Share, lang)}`} className="h-1.5 overflow-hidden rounded-full bg-muted"><div className="h-full rounded-full" style={{ width: `${Math.max(project.Share, 1)}%`, backgroundColor: project.Color }} /></div></div>{project.Activities.map(activity => <div key={`${project.ProjectID}:${activity.ActivityName}`} className="flex items-start justify-between gap-3 border-t px-3 py-2 text-sm"><span className="flex min-w-0 items-start gap-2"><ColorMark color={activityColor(activity.Color)} /><span className="min-w-0 break-words">{activity.ActivityName}</span></span><span data-share className="shrink-0 whitespace-nowrap font-mono text-muted-foreground">{activity.Duration}, {formatShare(activity.Share, lang)}</span></div>)}</section>)}</div></> : <p className="py-6 text-sm text-muted-foreground">{t(lang, "stats.noSessionsPeriod")}</p>}
    </CardContent></Card>
    <DisclosureSection title={t(lang, "reports.saveCurrent")}>
      <form method="post" action="/api/reports/save" className="flex w-full min-w-0 items-center gap-2 sm:w-auto"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><input type="hidden" name="period" value={data.Period.Label} /><input type="hidden" name="project" value={data.ProjectFilter} /><input type="hidden" name="tag" value={data.TagFilter} /><Label htmlFor="report-save-name" className="sr-only">{t(lang, "reports.namePh")}</Label><Input id="report-save-name" name="name" required maxLength={40} placeholder={t(lang, "reports.namePh")} /><Button type="submit" size="default"><Plus aria-hidden="true" />{t(lang, "reports.save")}</Button></form>
    </DisclosureSection>
    {/* The list itself lives on /reports: one screen owns the saved reports, so
        the object has one home. The way in stays visible here — its count is a
        fact about this screen's own filters, not something to expand for. */}
    <p className="text-sm text-muted-foreground"><a href="/reports" className="underline underline-offset-4">{t(lang, "reports.savedTitle")} ({data.SavedReports?.length ?? 0})</a></p>
    <Card><CardHeader><div className="flex items-start justify-between gap-3"><div><CardTitle>{t(lang, "stats.editorTitle")} ({data.SessionCount})</CardTitle><p className="text-sm text-muted-foreground">{t(lang, "stats.editHint")}</p></div><Button type="button" variant="outline" size="sm" className="lg:hidden" aria-expanded={editorOpen} onClick={() => setEditorOpen(value => !value)}>{editorOpen ? t(lang, "stats.editorHide") : t(lang, "stats.editorShow")}</Button></div></CardHeader><CardContent className={`${editorOpen ? "grid" : "hidden lg:grid"} gap-4 px-4 pb-4`}>{error && <p role="alert" className="text-sm text-destructive">{error}</p>}<datalist id="known-tags-all">{data.AllTagNames?.map(name => <option key={name} value={name} />)}</datalist>
      {data.Sessions?.length ? <div className="grid gap-3">{data.Sessions.map(session => <article key={session.ID} className="min-w-0 rounded-md border p-2 sm:p-3"><div className="mb-3 flex flex-wrap items-start justify-between gap-2"><div className="flex min-w-0 items-start gap-2"><ColorMark color={activityColor(session.Color)} /><div className="min-w-0"><strong className="break-words">{session.ActivityName}</strong>{session.PersonName && <p className="text-xs text-muted-foreground">{session.PersonName}</p>}</div></div>{session.ProjectName && <Badge variant="outline">{session.ProjectName}</Badge>}</div><EditableSession data={data} session={session} onRemove={id => void removeSession(id)} /></article>)}</div> : <div className="pb-2"><EmptyState title={t(lang, "stats.noSessions")} text={t(lang, "stats.noSessionsHint")} action={<Button asChild variant="outline" size="sm"><a href="/">{t(lang, "stats.toDashboard")}</a></Button>}>{data.Elsewhere?.length ? <p data-elsewhere className="text-sm text-muted-foreground">{t(lang, "stats.elsewhere")} {data.Elsewhere.map(option => <span key={option.Label} className="whitespace-nowrap">{" "}<a className="underline underline-offset-4" href={queryFor(data, option.Label)}>{periodName(lang, option.Label)} — {option.Total}</a></span>)}</p> : null}</EmptyState></div>}
      {data.SessionsCut && <p className="text-sm text-muted-foreground">{t(lang, "stats.logCut", data.Sessions.length, data.SessionCount)} {data.Sessions.length < 500 && <a className="underline" href={data.ShowAllURL}>{t(lang, "stats.logAll")}</a>} <a className="underline" href="/export">{t(lang, "nav.csvExport")}</a></p>}
    </CardContent></Card>

  </main>
}

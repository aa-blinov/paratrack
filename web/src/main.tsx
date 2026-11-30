import type { AccessDeniedData } from "@/access-denied/access-denied-page"
import { requestConfirmation } from "@/components/confirmation-dialog"
import { installOffline, startOffline } from "@/offline/controller"
import { installConfirmForms } from "@/confirm-forms"
import { installFormMessages } from "@/form-messages"
import { MiniBar } from "@/offline/mini-bar"
import { ToastStack } from "@/offline/toast"
import { AppErrorBoundary } from "@/components/error-boundary"
import { PageSkeleton } from "@/components/page-skeleton"
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table"
import { Disclosure, DisclosureTrigger } from "@/components/ui/disclosure"
import { createElement, lazy as reactLazy, StrictMode, Suspense, startTransition, useLayoutEffect, useEffect, useMemo, useRef, useState, type ComponentType, type ComponentProps } from "react"
import { createRoot } from "react-dom/client"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Progress } from "@/components/ui/progress"
import { Separator } from "@/components/ui/separator"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { ChevronDown, MoreHorizontal } from "lucide-react"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { loadDictionary, translate as t } from "@/i18n"
import { ApplicationShell } from "@/shell/app-shell"
import { nav } from "@/components/app-sidebar"
import { clockLabel, sessionElapsedSeconds } from "@/dashboard/time"
import { StopResult } from "@/dashboard/stop-result"
import { WorkdayPanel } from "@/dashboard/workday-panel"
import { QuickStart } from "@/dashboard/quick-start"
import { onInteractiveControl, swipeIntent } from "@/dashboard/swipe"
import type { AccountingData, AuditData, AuthPageData, CalendarData, CalendarSyncData, CRMData, ClientDetailData, ClientsPageData, DashboardData, ExportData, GoalsData, GraphData, HelpData, ImportData, IntegrationDetailData, IntegrationsData, InviteAcceptData, InvoiceDetailData, InvoicesData, MarketplaceData, NotificationsData, PayrollData, PayrollDetailData, PreferencesData, ProfileData, ProjectCreateData, ProjectDetailData, ProjectListData, ReactPageBootstrap, ReactPageData, ReportRunData, ReportsData, ScheduleData, SectionsData, Session, StatsData, TagsData, TaskDetailData, TasksData, AgentActionsData, TeamInvitesData, TeamMembersData, TeamSettingsData, TimesheetData, TokensData, WebhooksData } from "@/dashboard/types"
import { activityColor } from "@/lib/activity-color"
import { isNetworkError, responseMessage } from "@/lib/response-message"
import { ColorMark } from "@/components/color-mark"

const root = document.getElementById("paratrack-react-root")
const payload = document.getElementById("react-page-data")
// React.lazy suspends on its first render even when import() was preloaded.
// Use the resolved component directly so the first frame has real content.
function lazy<C extends ComponentType<any>>(load: () => Promise<{ default: C }>) {
  let loaded: C | undefined
  let pending: Promise<{ default: C }> | undefined
  const preload = () => pending ??= load().then(module => { loaded = module.default; return module })
  const deferred = reactLazy(preload)
  return Object.assign((props: ComponentProps<C>) => createElement((loaded ?? deferred) as ComponentType<ComponentProps<C>>, props), { preload })
}
const ProjectList = lazy(() => import("@/projects/project-list").then(module => ({ default: module.ProjectList })))
const ProjectDetail = lazy(() => import("@/projects/project-detail").then(module => ({ default: module.ProjectDetail })))
const ProjectCreate = lazy(() => import("@/projects/project-create").then(module => ({ default: module.ProjectCreate })))
const ClientsPage = lazy(() => import("@/clients/clients-page").then(module => ({ default: module.ClientsPage })))
const ClientDetailPage = lazy(() => import("@/clients/client-detail").then(module => ({ default: module.ClientDetailPage })))
const GoalsPage = lazy(() => import("@/goals/goals-page").then(module => ({ default: module.GoalsPage })))
const CRMPage = lazy(() => import("@/crm/crm-page").then(module => ({ default: module.CRMPage })))
const CalendarPage = lazy(() => import("@/calendar/calendar-page").then(module => ({ default: module.CalendarPage })))
const TagsPage = lazy(() => import("@/tags/tags-page").then(module => ({ default: module.TagsPage })))
const GraphPage = lazy(() => import("@/graph/graph-page").then(module => ({ default: module.GraphPage })))
const TimesheetPage = lazy(() => import("@/timesheet/timesheet-page").then(module => ({ default: module.TimesheetPage })))
const Payroll = lazy(() => import("@/payroll/payroll-page").then(module => ({ default: module.PayrollPage })))
const PayrollDetail = lazy(() => import("@/payroll/payroll-page").then(module => ({ default: module.PayrollDetail })))
const SchedulePage = lazy(() => import("@/schedule/schedule-page").then(module => ({ default: module.SchedulePage })))
const TasksPage = lazy(() => import("@/tasks/tasks-page").then(module => ({ default: module.TasksPage })))
const TaskDetailPage = lazy(() => import("@/tasks/task-detail").then(module => ({ default: module.TaskDetailPage })))
const InvoicesPage = lazy(() => import("@/invoices/invoices-page").then(module => ({ default: module.InvoicesPage })))
const InvoiceDetailPage = lazy(() => import("@/invoices/invoices-page").then(module => ({ default: module.InvoiceDetailPage })))
const InvoiceActPage = lazy(() => import("@/invoices/invoices-page").then(module => ({ default: module.InvoiceActPage })))
const StatsPage = lazy(() => import("@/stats/stats-page").then(module => ({ default: module.StatsPage })))
const ReportsPage = lazy(() => import("@/reports/reports-page").then(module => ({ default: module.ReportsPage })))
const ReportRunPage = lazy(() => import("@/reports/reports-page").then(module => ({ default: module.ReportRunPage })))
const ExportPage = lazy(() => import("@/export/export-page").then(module => ({ default: module.ExportPage })))
const IntegrationsPage = lazy(() => import("@/integrations/integrations-page").then(module => ({ default: module.IntegrationsPage })))
const IntegrationDetailPage = lazy(() => import("@/integrations/integrations-page").then(module => ({ default: module.IntegrationDetailPage })))
const MarketplacePage = lazy(() => import("@/integrations/integrations-page").then(module => ({ default: module.MarketplacePage })))
const TokensPage = lazy(() => import("@/settings/tokens-page").then(module => ({ default: module.TokensPage })))
const ProfilePage = lazy(() => import("@/settings/profile-page").then(module => ({ default: module.ProfilePage })))
const PreferencesPage = lazy(() => import("@/settings/preferences-page").then(module => ({ default: module.PreferencesPage })))
const NotificationsPage = lazy(() => import("@/settings/notifications-page").then(module => ({ default: module.NotificationsPage })))
const CalendarSyncPage = lazy(() => import("@/settings/calendar-sync-page").then(module => ({ default: module.CalendarSyncPage })))
const TeamSettingsPage = lazy(() => import("@/settings/team-settings-page").then(module => ({ default: module.TeamSettingsPage })))
const TeamMembersPage = lazy(() => import("@/settings/team-members-page").then(module => ({ default: module.TeamMembersPage })))
const TeamInvitesPage = lazy(() => import("@/settings/team-invites-page").then(module => ({ default: module.TeamInvitesPage })))
const SectionsPage = lazy(() => import("@/settings/sections-page").then(module => ({ default: module.SectionsPage })))
const WebhooksPage = lazy(() => import("@/settings/webhooks-page").then(module => ({ default: module.WebhooksPage })))
const AuditPage = lazy(() => import("@/settings/audit-page").then(module => ({ default: module.AuditPage })))
const AccountingPage = lazy(() => import("@/accounting/accounting-page").then(module => ({ default: module.AccountingPage })))
const AgentActionsPage = lazy(() => import("@/settings/agent-actions-page").then(module => ({ default: module.AgentActionsPage })))
const HelpPage = lazy(() => import("@/help/help-page").then(module => ({ default: module.HelpPage })))
const AccessDeniedPage = lazy(() => import("@/access-denied/access-denied-page").then(module => ({ default: module.AccessDeniedPage })))
const ImportPage = lazy(() => import("@/import/import-page").then(module => ({ default: module.ImportPage })))
const InviteAcceptPage = lazy(() => import("@/settings/invite-accept-page").then(module => ({ default: module.InviteAcceptPage })))
const AuthPage = lazy(() => import("@/auth/auth-page").then(module => ({ default: module.AuthPage })))

const messageFrom = responseMessage
// A timer running past this is usually one left on by mistake (TIME-18).
const LONG_TIMER_MS = 10 * 60 * 60 * 1000
function timerIsLong(session: { StartISO: string }) {
  const started = Date.parse(session.StartISO)
  return !Number.isNaN(started) && Date.now() - started > LONG_TIMER_MS
}

function DashboardApp({ initial, restoreFocus }: { initial: DashboardData; restoreFocus: boolean }) {
  // The phone's floating button sends the person here to start something, so
  // the caret lands in the field instead of making them find it.
  const askedForTimer = new URLSearchParams(window.location.search).get("new") === "1"
  const [data, setData] = useState(initial)
  const [startOpen, setStartOpen] = useState(() => initial.ActiveSessions.length === 0 || restoreFocus || askedForTimer)
  const [activity, setActivity] = useState("")
  // Which task the shortcut picked. Leaving the select's value empty was the
  // reason its trigger kept showing «Выберите задачу» after a choice: the
  // fields around it filled in and the control said nothing.
  const [chosenTask, setChosenTask] = useState("")
  const [project, setProject] = useState(String(initial.DefaultProject || ""))
  const [note, setNote] = useState("")
  const [busy, setBusy] = useState(false)
  // The server answers a stop with the way back: X-Toast-Undo points at
  // reopen for the record it just wrote. Keep the id; the name and length come
  // from the snapshot that refresh() loads a moment later.
  const [stopped, setStopped] = useState<{ ids: number[]; message: string; taskId?: number } | null>(null)
  const [error, setError] = useState("")
  // A parked write is not an error: the line under the form says the action
  // is waiting, while the banner above counts what the connection owes.
  const [queuedNote, setQueuedNote] = useState("")
  const [showNext, setShowNext] = useState(true)
  const [backfillFailure, setBackfillFailure] = useState<{ field: string; message: string } | null>(null)
  // The "forgot to start?" hint next to the running list opens the past-session
  // form, so its disclosure state lives here rather than inside the component.
  const [backfillOpen, setBackfillOpen] = useState(false)
  // Ревизия ЦА: после «Только эта» карточки молча перерисовались. Явная строка
  // статуса с таймером жизни закрывает вопрос «а что теперь?».
  const [focusNote, setFocusNote] = useState("")
  useEffect(() => {
    if (!focusNote) return
    const timer = window.setTimeout(() => setFocusNote(""), 6000)
    return () => window.clearTimeout(timer)
  }, [focusNote])
  const [rebindWarning, setRebindWarning] = useState(false)
  const [activityRequired, setActivityRequired] = useState(false)
  // The optional-fields disclosure answers its parent too, so a default
  // project can open it without fighting an internal state copy.
  const [optionalOpen, setOptionalOpen] = useState(Boolean(data.DefaultProject))
  const lang = data.Lang || "en"

  const active = data.ActiveSessions ?? []
  const startExpanded = startOpen || active.length === 0

  useEffect(() => {
    if (startExpanded && (restoreFocus || askedForTimer)) document.getElementById("activity")?.focus()
  }, [restoreFocus, askedForTimer, startExpanded])

  // Only the newest reply may land: a tick's refresh and a mutation's
  // refresh can be in flight at once, and the stale one used to paint the
  // counts the tick asked for over the state the mutation just changed.
  const latestRefresh = useRef(0)
  async function refresh() {
    const request = ++latestRefresh.current
    const response = await fetch("/api/dashboard", { headers: { Accept: "application/json" }, credentials: "same-origin" })
    if (!response.ok) throw new Error(await response.text())
    const body = await response.json() as { data: DashboardData }
    if (request !== latestRefresh.current) return
    setData(body.data)
  }

  // «Учтено сегодня» comes from the server and would freeze while the clocks
  // on the rows tick on. Every running timer adds a second a second, so the
  // label turns over exactly when the total crosses the next minute: fetch
  // then, not on a fixed beat that left it a minute behind the rows.
  const runningCount = data.RunningCount
  useEffect(() => {
    if (runningCount <= 0) return
    const totals = [data.TodaySecs, data.ActiveSumSecs, ...(data.ActiveUnionExact ? [data.ActiveUnionSecs] : [])]
    const wait = Math.min(...totals.map(seconds => Math.ceil((60 - (seconds % 60)) / runningCount))) * 1000 + 300
    // A hidden tab catches up when it is shown again, not on a dead timer.
    const fire = () => {
      if (document.hidden) document.addEventListener("visibilitychange", fire, { once: true })
      else refresh().catch(() => {})
    }
    const id = window.setTimeout(fire, wait)
    return () => { window.clearTimeout(id); document.removeEventListener("visibilitychange", fire) }
  }, [runningCount, data.TodaySecs, data.ActiveSumSecs, data.ActiveUnionSecs, data.ActiveUnionExact])

  async function mutate(url: string, fields: Record<string, string> = {}): Promise<boolean> {
    setBusy(true)
    setError("")
    setQueuedNote("")
    if (url === "/api/sessions/backfill") setBackfillFailure(null)
    try {
      const body = new URLSearchParams({ csrf_token: data.CSRFToken, ...fields })
      const response = await fetch(url, {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8", "X-CSRF-Token": data.CSRFToken },
        body,
      })
      // The offline layer answers a parked write with 202 and this header.
      // There is no result to read and nothing to refresh: the dashboard
      // keeps what it shows, and the line under the form says the action is
      // waiting for the connection.
      if (response.headers.get("X-Offline-Queued")) {
        setQueuedNote(t(lang, "pwa.queued"))
        return true
      }
      if (url === "/api/sessions/backfill" && response.headers.get("X-Backfill-Confirm") === "long") {
        // Only the confirmed save goes through, so the form sends the same fields again.
        const accepted = await requestConfirmation(await messageFrom(response))
        return accepted ? mutate(url, { ...fields, confirm_long: "1" }) : false
      }
      if (url === "/api/start" && response.headers.get("X-Start-Confirm") === "no-project") {
        // A timer with no project asks once; the confirmed start carries the answer.
        const accepted = await requestConfirmation(await messageFrom(response))
        return accepted ? mutate(url, { ...fields, confirm_no_project: "1" }) : false
      }
      if (!response.ok) throw new Error(await messageFrom(response))
      if (url === "/api/sessions/backfill" && response.headers.get("X-Backfill-Saved") !== "true") {
        const message = await messageFrom(response)
        const field = response.headers.get("X-Backfill-Field") || "form"
        setBackfillFailure({ field, message })
        // A field error is shown under its field; the banner said it again.
        if (field !== "form") return false
        throw new Error(message)
      }
      // A saved entry names its outcome in a toast; the card shows it with no undo.
      const savedNote = decodeURIComponent(response.headers.get("X-Toast") || "")
      if (url === "/api/sessions/backfill" && savedNote) setStopped({ ids: [], message: savedNote })
      // The server answers a stop with the way back: X-Toast-Undo names the
      // reopen route for each record it just wrote — one for a single stop, one
      // per session when every timer was stopped at once.
      const undoHeader = response.headers.get("X-Toast-Undo") || ""
      const ids = [...undoHeader.matchAll(/\/sessions\/(\d+)\//g)].map(match => Number(match[1]))
      // A stop on a task also names it (X-Toast-Task), so the card can take the result line.
      const taskId = Number(response.headers.get("X-Toast-Task") || 0)
      setStopped(ids.length ? { ids, message: decodeURIComponent(response.headers.get("X-Toast") || ""), taskId } : null)
      await refresh()
      // The stopped row left the page and took the focus with it, so the
      // keyboard lands on «Отменить»: the next thing a person may want.
      if (ids.length) requestAnimationFrame(() => {
        if (document.activeElement === document.body) document.querySelector<HTMLButtonElement>("[data-stop-undo] button")?.focus()
      })
      return true
    } catch (cause) {
      // A request that never left the browser reports itself in English on
      // every screen; the person reads their own language here.
      setError(isNetworkError(cause) ? t(lang, "err.network") : cause instanceof Error ? cause.message : t(lang, "err.generic"))
      return false
    } finally { setBusy(false) }
  }

  useEffect(() => {
    const pauseAll = () => { void mutate("/api/active/pause-all") }
    window.addEventListener("paratrack:pause-all", pauseAll)
    return () => window.removeEventListener("paratrack:pause-all", pauseAll)
  }, [data.CSRFToken])

  async function start(event?: React.FormEvent) {
    event?.preventDefault()
    // The form carries noValidate so the browser stops answering an empty
    // timer with its own English bubble on a Russian screen. The hint below
    // the field is ours, sits in #main and is announced; focus lands back on
    // the field so Enter can be pressed again without reaching for the mouse.
    if (!activity.trim()) {
      setActivityRequired(true)
      document.getElementById("activity")?.focus()
      return
    }
    setActivityRequired(false)
    const task = (data.OpenTasks ?? []).find(item => String(item.ID) === chosenTask)
    const fields: Record<string, string> = task?.ActivityID
      ? { activity_id: String(task.ActivityID), note }
      : { activity: activity.trim(), project_id: project, note }
    if (!task?.ActivityID && mode !== "solo") fields.ask_no_project = "1"
    if (await mutate("/api/start", fields)) {
      setActivity("")
      setNote("")
      setChosenTask("")
      setStartOpen(false)
      // A project picked for one timer stuck to the next ones, and personal
      // «Чтение» ended up billed to a client. Back to the default after start.
      setProject(String(data.DefaultProject || ""))
      setRebindWarning(false)
    }
  }

  async function quickStart(activityID: number) {
    if (await mutate("/api/start", { activity_id: String(activityID), ask_no_project: "1" })) setStartOpen(false)
  }

  const labels = useMemo(() => ({
    title: t(lang, "nav.dashboard"), what: t(lang, "ledger.what"), start: t(lang, "dash.start"),
    active: t(lang, "dash.activeSessions"), today: t(lang, "dash.today"), tracked: t(lang, "ledger.tracked"),
    running: t(lang, "ledger.running"), paused: t(lang, "ledger.paused"), top: t(lang, "ledger.top"),
    project: t(lang, "dash.projectLabel"), uncategorized: t(lang, "dash.uncategorized"), note: t(lang, "dash.note"),
    status: t(lang, "dash.status"), started: t(lang, "dash.started"), duration: t(lang, "dash.duration"),
    pause: t(lang, "dash.pause"), resume: t(lang, "dash.resume"), stop: t(lang, "dash.stop"), focus: t(lang, "dash.focus"),
    recent: t(lang, "dash.recent"), viewAll: t(lang, "dash.viewAll"), noActive: t(lang, "dash.noActive"),
    noActiveHint: t(lang, "dash.noActiveHint"), goals: t(lang, "nav.goals"), manage: t(lang, "dash.manage"),
  }), [lang])

  const activities = data.Activities ?? []
  const projects = data.Projects ?? []
  const mode = data.Mode || "custom"
  const recent = data.Recent ?? []
  // Note and tag columns only exist when some session on the list has one: an
  // empty column squeezes the others on a tablet.
  const withNotes = recent.some(session => session.Note)
  const withTags = recent.some(session => session.Tags?.length > 0)

  function sessionActions(session: Session, compact = false) {
    const sizeClass = compact ? "max-sm:h-9" : "max-sm:h-11 max-sm:px-3"
    // On a phone the row's actions sit under its meta line, flush left; on a
    // wide screen they sit at the right of the row, beside the name. «Стоп»
    // стоит после «Только эта» и читается раньше «Паузы» (ревизия ЦА):
    // останавливать приходятся чаще, чем ставить на паузу, а промах в
    // «Паузу» оставлял таймер идти.
    // Three controls do not fit a 320px row beside a clock: the row wraps, and
    // the «Только эта» shortcut — a convenience with a swipe for the same act —
    // steps aside under 360px so «Стоп» and «Пауза» stay on screen.
    return <div className="-ml-1 flex min-w-0 flex-wrap justify-start gap-1 sm:ml-0 sm:justify-end">
      {active.length > 1 && <Button variant="ghost" size="sm" className={`${sizeClass} px-2 max-[360px]:hidden`} disabled={busy} title={t(lang, "dash.focusTitle")} aria-label={`${labels.focus}: ${session.ActivityName}`} onClick={async () => { if (await mutate(`/api/focus/${encodeURIComponent(session.ActivityName)}`)) setFocusNote(t(lang, "dash.focusDone")) }}>{labels.focus}</Button>}
      <Button variant="outline" size="sm" className={`${sizeClass} text-destructive hover:bg-destructive/10 hover:text-destructive`} disabled={busy} aria-label={`${labels.stop}: ${session.ActivityName}`} onClick={() => void mutate(`/api/sessions/${session.ID}/stop`)}>{labels.stop}</Button>
      <Button variant="ghost" size="sm" className={`${sizeClass} px-2`} disabled={busy} aria-label={`${session.Paused ? labels.resume : labels.pause}: ${session.ActivityName}`} onClick={() => void mutate(`/api/sessions/${session.ID}/${session.Paused ? "resume" : "pause"}`)}>{session.Paused ? labels.resume : labels.pause}</Button>
    </div>
  }

  // «Только эта» жестом (UX-32): провод пальцем влево по строке ставит
  // остальные таймеры на паузу и оставляет идти этот. Жест читает весь свой
  // ход: вертикальный проезд остаётся скроллом, проезд от кнопки — кнопкой.
  const swipe = useRef({ x: 0, y: 0, onControl: false, fired: false })
  const focusSwipe = {
    onTouchStart: (event: React.TouchEvent) => {
      const start = event.touches[0]
      swipe.current = { x: start.clientX, y: start.clientY, onControl: onInteractiveControl(event.target as Element), fired: false }
    },
    onTouchMove: (event: React.TouchEvent) => {
      if (swipe.current.fired) return
      const point = event.touches[0]
      if (swipeIntent({ dx: point.clientX - swipe.current.x, dy: point.clientY - swipe.current.y, onControl: swipe.current.onControl }) !== "focus") return
      const name = event.currentTarget.getAttribute("data-focus-name")
      if (!name) return
      swipe.current.fired = true
      void mutate(`/api/focus/${encodeURIComponent(name)}`).then(ok => { if (ok) setFocusNote(t(lang, "dash.focusDone")) })
    },
  }

  // Stopping is the moment a person is most likely to want it back, and the
  // moment they are most likely to have written it wrong. Both are one tap.
  const undoWidget = stopped && <Card data-stop-undo><CardContent className="flex flex-wrap items-center gap-2 p-3">
    <span className="text-sm">{stopped.message}</span>
    {stopped.ids.map(id => {
      const row = recent.find(item => item.ID === id)
      // Several stopped at once: the name gets its own line, so a long one
      // cannot push the buttons out of the card or truncate all three alike.
      const many = stopped.ids.length > 1
      return <span key={id} className={`flex min-w-0 max-w-full flex-wrap items-center gap-1 ${many ? "basis-full" : ""}`}>
        {many && row && <span className="min-w-0 basis-full truncate text-sm font-medium sm:basis-auto sm:me-2">{row.ActivityName}</span>}
        <Button variant="outline" size="sm" disabled={busy} aria-label={many && row ? `${t(lang, "dash.undo")}: ${row.ActivityName}` : undefined} onClick={() => void mutate(`/api/sessions/${id}/reopen`)}>{t(lang, "dash.undo")}</Button>
        <Button variant="ghost" size="sm" className="min-w-0 shrink" disabled={busy} aria-label={row ? t(lang, "dash.fix", row.ActivityName) : undefined} onClick={() => { setStopped(null); window.location.assign(`/stats?log=all&session=${id}`) }}><span className="truncate">{row && !many ? t(lang, "dash.fix", row.ActivityName) : t(lang, "dash.fixShort")}</span></Button>
      </span>
    })}
    {!!stopped.taskId && stopped.ids.length === 1 && <StopResult taskId={stopped.taskId} csrfToken={data.CSRFToken} lang={lang} />}
  </CardContent></Card>

  const goalsWidget = data.Widgets?.goals && data.Mods?.goals && data.Goals?.length > 0 && <Card><CardHeader className="flex-row items-center justify-between space-y-0"><CardTitle>{labels.goals}</CardTitle><a className="py-1 text-sm underline underline-offset-4" href="/goals">{labels.manage}</a></CardHeader><CardContent className="grid gap-4">{data.Goals.map(goal => <div key={goal.ID} className="grid gap-2"><div className="flex flex-col gap-1 text-sm xl:flex-row xl:justify-between xl:gap-2"><span className="min-w-0 [overflow-wrap:anywhere]">{goal.ActivityName} <span className="text-muted-foreground">{goal.PeriodRangeLabel}</span></span><span className={`shrink-0 font-mono xl:whitespace-nowrap${goal.Kind === "max" && goal.Percent >= 100 ? " text-destructive" : ""}`}>{goal.AchievedLabel} / {goal.TargetLabel}</span></div><Progress value={Math.min(goal.Percent, 100)} className={goal.Kind === "max" && goal.Percent >= 100 ? "[&>*]:bg-destructive" : goal.Kind === "max" && goal.Percent >= 80 ? "[&>*]:bg-pending" : undefined} aria-label={goal.ActivityName} /></div>)}</CardContent></Card>
  const unbilledWidget = data.Widgets?.unbilled && data.Mods?.invoices && data.Unbilled?.length > 0 && data.CanManage && <Card><CardHeader><CardTitle>{t(lang, "inv.unbilled")}</CardTitle><CardDescription>{t(lang, "inv.unbilledHint")}</CardDescription></CardHeader><CardContent className="grid gap-2">{data.Unbilled.map(item => <div key={item.ProjectID} className="flex items-center justify-between gap-3 border-b pb-3 text-sm last:border-0 last:pb-0"><div className="grid min-w-0 flex-1"><a className="min-w-0 [overflow-wrap:anywhere] py-1 underline-offset-4 hover:underline" href={`/projects/${item.Slug}`}>{item.ProjectName}</a><span className="font-mono text-muted-foreground">{item.Hours} {t(lang, "inv.hoursShort")} / {item.Amount}</span></div><Button asChild variant="outline" size="sm"><a href={`/invoices?project=${item.ProjectID}&from=${item.SinceISO}#new`}>{t(lang, "inv.billNow")}</a></Button></div>)}{data.UnbilledTotal && <p className="flex items-baseline justify-between gap-2 border-t pt-2 text-sm font-semibold" data-unbilled-total><span className="text-muted-foreground">{t(lang, "dash.unbilledTotal")}</span><span className="font-mono tabular-nums">{data.UnbilledTotal}</span></p>}</CardContent></Card>

  return <main className="mx-auto grid w-full max-w-6xl gap-4" aria-busy={busy}>
    {/* «Сколько сегодня» — первое, за чем открывают обзор, поэтому итог
        стоит в шапке, а не четвёртой цифрой в ряду под таймерами. */}
    {/* The right-hand stack is five lines tall; aligned to the bottom it
        pushed the page title 60px below the line every other screen draws it
        on. The title keeps the top, the figures hang from it. */}
    <header className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2"><div className="min-w-0"><h1 className="type-page">{labels.title}</h1></div>
      <div className="grid justify-items-start sm:justify-items-end" data-today-total><span className="text-xs text-muted-foreground">{t(lang, "dash.trackedToday")}</span><span className="font-mono type-page tabular-nums">{data.TodayTotal}</span><span className="text-xs text-muted-foreground">{t(lang, "dash.dayNorm", data.DayNormLabel)}</span>{active.length > 1 && <span className="text-xs text-muted-foreground">{t(lang, "dash.todayIsSum", String(active.length))}</span>}{data.MonthTotal && <span className="grid gap-0.5 text-sm" data-month-worked><span className="flex flex-wrap items-baseline justify-start gap-1 sm:justify-end"><span className="text-muted-foreground">{t(lang, "dash.monthWorked")}</span><span className="whitespace-nowrap font-mono text-base font-semibold tabular-nums">{data.MonthTotal}{data.MonthAmount && ` / ${data.MonthAmount}`}</span></span>{data.MonthAmount && <span className="text-xs text-muted-foreground">{t(lang, "dash.monthRateBasis")}</span>}{data.MonthUnpricedNote && <span className="text-xs text-muted-foreground">{data.MonthUnpricedNote}</span>}</span>}{(data.Earned || data.Owed) && <span className="grid gap-0.5 text-sm" data-earned>
        {data.Earned && <span className="flex flex-wrap items-baseline justify-start gap-1 sm:justify-end"><span className="text-muted-foreground">{t(lang, "dash.earnedLabel")}</span><span className="whitespace-nowrap font-mono text-base font-semibold tabular-nums">{data.Earned}</span></span>}
        {data.Owed && <span className="flex flex-wrap items-baseline justify-start gap-1 sm:justify-end"><a className="text-muted-foreground underline-offset-4 hover:underline" href="/invoices">{t(lang, "dash.owedLabel")}</a><span className="whitespace-nowrap font-mono text-base font-semibold tabular-nums">{data.Owed}</span></span>}
        {data.UnbilledTotal && <span className="flex flex-wrap items-baseline justify-start gap-1 sm:justify-end"><a className="text-muted-foreground underline-offset-4 hover:underline" href="/invoices">{t(lang, "dash.unbilledTotal")}</a><span className="whitespace-nowrap font-mono text-base font-semibold tabular-nums">{data.UnbilledTotal}</span></span>}
      </span>}{data.TopToday && <span className="text-xs text-muted-foreground">{labels.top}: {data.TopToday}</span>}</div></header>
    {mode !== "solo" && mode !== "freelance" && <WorkdayPanel lang={lang} csrfToken={data.CSRFToken} started={data.Workday?.Started ?? ""} ended={data.Workday?.Ended ?? ""} />}
    {undoWidget}
    {error && <p role="alert" className="rounded-xl border border-destructive/40 p-3 text-sm text-destructive">{error}</p>}
    {queuedNote && <p role="status" className="rounded-xl border p-3 text-sm text-muted-foreground">{queuedNote}</p>}
    {!data.HasSession && <section className="rounded-xl border p-4 max-lg:border-0 max-lg:bg-card"><p className="font-medium">{t(lang, "onb.try")}</p><p className="mt-1 text-sm text-muted-foreground">{t(lang, "onb.tryHint")}</p><div className="mt-3 flex flex-wrap items-center gap-2"><span className="text-sm text-muted-foreground">{t(lang, "onb.examples")}</span>{t(lang, "onb.exampleList").split(",").map(item => item.trim()).filter(Boolean).map(item => <Button key={item} data-chip variant="outline" size="sm" disabled={busy} onClick={() => { setActivity(item); void mutate("/api/start", { activity: item, project_id: project }) }}>{item}</Button>)}</div></section>}
    <Card>
      <CardContent className="grid gap-5 p-5">
        {startExpanded ? <form onSubmit={start} noValidate className="grid gap-3">
          {active.length > 0 && <div className="flex justify-end"><Button type="button" variant="ghost" size="sm" data-collapse-timer onClick={() => setStartOpen(false)}>{t(lang, "dash.collapseTimer")}</Button></div>}
          {data.OpenTasks?.length ? <div className="grid gap-1.5">
            <Label htmlFor="start-task" className="text-xs">{t(lang, "dash.taskChoose")}</Label>
            {/* Choosing a task starts the time on its own activity; the task moves to "in progress" (TIME-04). */}
            <Select value={chosenTask} onValueChange={value => { setChosenTask(value); const task = (data.OpenTasks ?? []).find(item => String(item.ID) === value); if (task) { setActivity(task.Title); setActivityRequired(false); setProject(String(task.ProjectID)) } }}>
              <SelectTrigger id="start-task" className="w-full"><SelectValue placeholder={t(lang, "dash.taskPlaceholder")} /></SelectTrigger>
              <SelectContent>{data.OpenTasks.map(task => <SelectItem key={task.ID} value={String(task.ID)}>{task.Title}</SelectItem>)}</SelectContent>
            </Select>
          </div> : null}
          <Label htmlFor="activity">{labels.what}</Label>
          <div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
            <Input id="activity" name="activity" list="known-activities" autoComplete="off" value={activity} onChange={e => { setActivity(e.target.value); setChosenTask(""); setActivityRequired(false); const known = activities.find(item => item.Name.toLocaleLowerCase() === e.target.value.trim().toLocaleLowerCase()); setRebindWarning(Boolean(known && String(known.ProjectID) !== (project || "0"))) }} placeholder={t(lang, "dash.activityHint")} required aria-invalid={activityRequired || undefined} aria-describedby={activityRequired ? "activity-required" : undefined} />
            <datalist id="known-activities">{activities.map(item => <option key={item.ID} value={item.Name} data-project={item.ProjectID} />)}</datalist>
            <Button type="submit" disabled={busy} data-action-primary>{labels.start}</Button>
          </div>
          {/* Always in the DOM and always an alert region: a region that
              appears with its message is not announced reliably. Empty text
              adds nothing to the layout. */}
          <p id="activity-required" role="alert" className="text-sm text-destructive">{activityRequired ? t(lang, "dash.activityRequired") : ""}</p>
          <Disclosure open={optionalOpen || Boolean(data.DefaultProject)} onOpenChange={setOptionalOpen} className="group border-t pt-3">
            {/* A disclosure without a chevron reads as a caption: measured, the person who
                starts a timer did not open it, and the session landed without a project. */}
            <DisclosureTrigger className="flex min-h-11 cursor-pointer items-center gap-1 text-sm text-muted-foreground sm:min-h-0">{t(lang, "dash.optionalFields")}{project && <span className="ml-1 font-medium text-foreground">{projects.find(item => item.ID === Number(project))?.Name}</span>}<ChevronDown aria-hidden="true" className={`size-4 transition-transform ${optionalOpen || Boolean(data.DefaultProject) ? "rotate-180" : ""}`} /></DisclosureTrigger>
            <div className="ledger-split grid mt-3 gap-3">
              <div className="grid gap-2"><Label htmlFor="project_id">{t(lang, "dash.fieldProject")}</Label>
            <Select value={project || "none"} disabled={Boolean(chosenTask)} onValueChange={value => { setProject(value === "none" ? "" : value); const known = activities.find(item => item.Name.toLocaleLowerCase() === activity.trim().toLocaleLowerCase()); setRebindWarning(Boolean(known && String(known.ProjectID) !== (value === "none" ? "0" : value))) }}>
              <SelectTrigger id="project_id" aria-label={t(lang, "dash.fieldProject")} data-value={project || "0"}><SelectValue placeholder={labels.project} /></SelectTrigger>
              <SelectContent><SelectItem value="none">{labels.uncategorized}</SelectItem>{projects.map(item => <SelectItem key={item.ID} value={String(item.ID)}>{item.Name}</SelectItem>)}</SelectContent>
            </Select>
              </div>
              <div className="grid gap-2"><Label htmlFor="timer-note">{t(lang, "stats.note")}</Label>
          <Input id="timer-note" aria-label={t(lang, "stats.note")} name="note" value={note} onChange={e => setNote(e.target.value)} placeholder={t(lang, "dash.noteHint")} />
              </div>
            </div>
          </Disclosure>
          <p id="ledger-project-rebind" className="text-xs text-muted-foreground" hidden={!rebindWarning}>{t(lang, "dash.projectHistoryHint")}</p>
        </form> : <div data-timer-start-compact className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" data-new-timer onClick={() => { setStartOpen(true); window.setTimeout(() => document.getElementById("activity")?.focus(), 0) }}>{t(lang, "dash.newTimer")}</Button>
          <QuickStart lang={lang} activities={activities} projects={projects} tasks={data.OpenTasks ?? []} active={active} busy={busy} onStart={activityID => void quickStart(activityID)} />
        </div>}
        <Separator />
        <section id="active-list" aria-labelledby="active-heading" className="grid gap-3">
          <div className="flex items-center justify-between gap-2"><CardTitle id="active-heading" className="text-sm font-medium">{labels.active}</CardTitle><div className="flex items-center gap-1">{data.Widgets?.backfill && <button type="button" className="py-1 text-xs font-medium text-muted-foreground underline underline-offset-4 hover:text-foreground" data-backfill-hint onClick={() => { setBackfillOpen(true); window.setTimeout(() => { document.getElementById("backfill")?.scrollIntoView({ behavior: "smooth", block: "start" }) }, 50) }}>{t(lang, "dash.backfillHint")}</button>}{active.length > 1 && <DropdownMenu><DropdownMenuTrigger asChild><Button variant="ghost" size="icon" className="size-10" disabled={busy} aria-label={t(lang, "dash.allTimers")} title={t(lang, "dash.allTimers")}><MoreHorizontal aria-hidden="true" /></Button></DropdownMenuTrigger><DropdownMenuContent align="end">
            <DropdownMenuItem disabled={data.RunningCount === 0} onSelect={() => void mutate("/api/active/pause-all")}>{t(lang, "dash.pauseAll")}</DropdownMenuItem>
            <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={async () => { if (!(await requestConfirmation(t(lang, "dash.stopAllConfirm", active.length), { title: t(lang, "dash.stopAllTitle"), action: t(lang, "dash.stopAllAction") }))) return; void mutate("/api/active/stop-all") }}>{t(lang, "dash.stopAll")}</DropdownMenuItem>
          </DropdownMenuContent></DropdownMenu>}</div></div>
          {active.length ? <div className="grid gap-3">{active.length > 1 && <div data-timer-totals data-sum-seconds={data.ActiveSumSecs} data-union-seconds={data.ActiveUnionSecs} data-overlap-seconds={data.ActiveOverlapSecs} data-exact={data.ActiveUnionExact} role="group" aria-label={t(lang, "dash.timerTotalsTitle")} className="grid gap-2 rounded-xl border border-warning/40 p-3">
            <dl className="grid grid-cols-2 gap-3">
              <div className="grid gap-1"><dt className="text-xs text-muted-foreground">{t(lang, "dash.timerSum")}</dt><dd className="font-mono text-base font-semibold tabular-nums">{data.ActiveSumTotal}</dd></div>
              <div className="grid gap-1"><dt className="text-xs text-muted-foreground">{t(lang, "dash.timerUnion")}</dt><dd className="font-mono text-base font-semibold tabular-nums">{data.ActiveUnionExact ? data.ActiveUnionTotal : "—"}</dd></div>
            </dl>
            {data.ActiveUnionExact
              ? <p className="text-xs text-muted-foreground">{t(lang, "dash.timerOverlap", data.ActiveOverlapTotal)}</p>
              : <p className="text-xs text-muted-foreground">{t(lang, "dash.timerUnionUnavailable")}</p>}
          </div>}{active.some(timerIsLong) && <p className="rounded-xl border border-warning/40 p-2 text-sm">{t(lang, "dash.longTimerHint")}</p>}{active.map((session, index) => index === 0 ? <div key={session.ID} data-session-id={session.ID} data-focus-name={session.ActivityName} {...focusSwipe} className="max-lg:order-first grid gap-2 border-t border-border/70 py-3 first:border-t-0 first:pt-0 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
            {/* Название и часы на одной строке: часы и есть ответ на «сколько
                уже идёт». Статус виден только на паузе, идущий таймер его не
                называет; проект и время начала уходят в строку под ними. */}
            <div className="min-w-0"><div className="flex min-w-0 items-baseline gap-2"><ColorMark color={activityColor(session.Color)} /><strong className="ledger-activity min-w-0 break-words">{session.ActivityName}</strong><LiveClock session={session} className={`ms-auto shrink-0 text-base font-semibold sm:ms-2 ${session.Paused ? "text-muted-foreground" : ""}`} /></div>
              <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">{session.Paused && <Badge variant="secondary" className="status-pill is-paused" data-state="paused">{t(lang, "dash.statusPaused")}</Badge>}{projects.length > 0 ? <Select value={String(session.ProjectID || 0)} onValueChange={value => void mutate(`/api/activities/${session.ActivityID}/project`, { project_id: value })}><SelectTrigger aria-label={labels.project} className="ledger-project h-7 w-fit max-w-40 border-0 bg-transparent px-2 text-xs sm:max-w-40 dark:bg-transparent" data-value={session.ProjectID || 0}><SelectValue /></SelectTrigger><SelectContent><SelectItem value="0">{labels.uncategorized}</SelectItem>{projects.map(item => <SelectItem key={item.ID} value={String(item.ID)}>{item.Name}</SelectItem>)}</SelectContent></Select> : session.ProjectName && <span>{session.ProjectName}</span>}<span>{t(lang, "dash.started")} {session.StartLocal}</span></div></div>
            {sessionActions(session)}
          </div> : <div key={session.ID} data-session-id={session.ID} data-focus-name={session.ActivityName} {...focusSwipe} data-timer-compact className="max-lg:order-first flex items-center gap-x-2 border-t border-border/70 py-2 first:border-t-0 first:pt-0">
            {/* Ревизия ЦА (UX-45): на телефоне вторая идущая карточка начиналась
                за нижним краем экрана. Одна полная карточка — у первой строки;
                остальные — одной строкой имя, часы и те же действия. */}
            <ColorMark color={activityColor(session.Color)} /><strong className="min-w-0 truncate text-sm">{session.ActivityName}</strong>{session.Paused && <Badge variant="secondary" className="status-pill is-paused shrink-0" data-state="paused">{t(lang, "dash.statusPaused")}</Badge>}
            {/* The first card says which project the time goes to and when it started;
                the compact ones used to say neither, so two of three timers could not
                be attributed without opening the projects screen. */}
            <span className="hidden min-w-0 truncate text-xs text-muted-foreground sm:inline">{session.ProjectName || labels.uncategorized}</span>
            <span className="hidden shrink-0 text-xs text-muted-foreground sm:inline">{t(lang, "dash.started")} {session.StartLocal}</span>
            <LiveClock session={session} className={`ms-auto shrink-0 font-mono text-sm tabular-nums ${session.Paused ? "text-muted-foreground" : ""}`} />
            {<div className="flex shrink-0 items-center gap-1 max-lg:ms-auto">{sessionActions(session, true)}</div>}
          </div>)}</div> : <div className="py-5 text-sm text-muted-foreground"><p>{labels.noActive}</p><p>{labels.noActiveHint}</p></div>}
          {focusNote && <p role="status" className="text-sm text-muted-foreground">{focusNote}</p>}
        </section>
      </CardContent>
    </Card>
    {!data.HasProject && data.HasSession && showNext && <nav aria-label={t(lang, "onb.next")} className="flex flex-wrap items-center gap-4 rounded-md border px-4 py-3 text-sm"><strong>{t(lang, "onb.next")}</strong><a href="/stats" className="underline-offset-4 hover:underline">{t(lang, "onb.nextStats")}</a>{data.Mods?.invoices && <a href="/projects/new" className="underline-offset-4 hover:underline">{t(lang, "onb.nextProject")}</a>}<Button type="button" size="sm" variant="ghost" className="ml-auto" onClick={() => setShowNext(false)}>{t(lang, "onb.hide")}</Button></nav>}
    <div data-dashboard-widgets className="grid min-w-0 gap-4 lg:grid-cols-2 [&:has(>_:only-child)]:lg:grid-cols-1">
    {mode === "freelance" ? <>{unbilledWidget}{goalsWidget}</> : <>{goalsWidget}{unbilledWidget}</>}
    </div>
    {data.Widgets?.backfill && <Backfill data={data} failure={backfillFailure} onSubmit={fields => mutate("/api/sessions/backfill", fields)} busy={busy} open={backfillOpen} onOpenChange={setBackfillOpen} />}
    {data.Widgets?.recent && recent.length > 0 && <Card><CardHeader className="flex-row items-center justify-between space-y-0"><CardTitle>{labels.recent}</CardTitle><a className="py-1 text-sm underline underline-offset-4" href="/stats">{labels.viewAll}</a></CardHeader><CardContent>
      <div className="hidden overflow-x-auto sm:block"><Table className="w-full text-left text-sm"><TableHeader><TableRow className="border-b text-muted-foreground"><TableHead className="p-2">{t(lang, "dash.activity")}</TableHead><TableHead className="p-2">{t(lang, "dash.startLabel")}</TableHead><TableHead className="p-2">{t(lang, "stats.end")}</TableHead><TableHead className="p-2">{labels.duration}</TableHead>{withNotes && <TableHead className="p-2">{t(lang, "stats.note")}</TableHead>}{withTags && <TableHead className="p-2">{t(lang, "stats.tags")}</TableHead>}<TableHead className="p-2" /></TableRow></TableHeader><TableBody>{recent.map(session => <TableRow key={session.ID} className="border-b last:border-0"><TableCell className="whitespace-normal p-2"><ColorMark className="mr-2" color={activityColor(session.Color)} /><span className="[overflow-wrap:anywhere]">{session.ActivityName}</span>{session.ProjectName && <div><Badge variant="outline" className="h-auto max-w-full items-start whitespace-normal [overflow-wrap:anywhere]">{session.ProjectName}</Badge></div>}</TableCell><TableCell className="whitespace-normal whitespace-nowrap p-2 font-mono">{session.StartLocal}</TableCell><TableCell className="whitespace-normal whitespace-nowrap p-2 font-mono">{session.EndLocal}</TableCell><TableCell className="whitespace-normal whitespace-nowrap p-2 font-mono">{session.Duration}</TableCell>{withNotes && <TableCell className="whitespace-normal p-2 [overflow-wrap:anywhere]">{session.Note}</TableCell>}{withTags && <TableCell className="whitespace-normal p-2">{session.Tags?.map(tag => <a key={tag.ID} className="mr-1 inline-block py-1 [overflow-wrap:anywhere]" href={`/stats?tag=${encodeURIComponent(tag.Name)}`}>#{tag.Name}</a>)}</TableCell>}<TableCell className="whitespace-normal p-2"><Button variant="ghost" size="sm" aria-label={`${t(lang, "dash.again")}: ${session.ActivityName}`} onClick={() => void mutate("/api/start", { activity: session.ActivityName })}>{t(lang, "dash.again")}</Button></TableCell></TableRow>)}</TableBody></Table></div>
      <div data-recent-sessions-mobile className="grid gap-2 sm:hidden">{recent.map(session => <article key={session.ID} className="grid min-w-0 gap-2 border-t border-border/70 py-3 text-sm first:border-t-0 first:pt-0"><div className="flex min-w-0 items-start gap-2"><ColorMark color={activityColor(session.Color)} /><div className="min-w-0"><strong className="break-all">{session.ActivityName}</strong>{session.ProjectName && <div className="mt-1"><Badge variant="outline" className="h-auto max-w-full whitespace-normal break-all">{session.ProjectName}</Badge></div>}</div></div><div className="flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground"><span>{session.StartLocal}</span><span aria-hidden="true">→</span><span>{session.EndLocal}</span><span className="font-mono text-foreground">{session.Duration}</span></div>{session.Note && <p className="break-words text-muted-foreground">{session.Note}</p>}{session.Tags?.length > 0 && <div className="flex flex-wrap gap-2">{session.Tags.map(tag => <a key={tag.ID} className="py-1 text-primary underline-offset-4 hover:underline" href={`/stats?tag=${encodeURIComponent(tag.Name)}`}>#{tag.Name}</a>)}</div>}<Button className="w-fit" variant="outline" size="sm" aria-label={`${t(lang, "dash.again")}: ${session.ActivityName}`} onClick={() => void mutate("/api/start", { activity: session.ActivityName })}>{t(lang, "dash.again")}</Button></article>)}</div>
    </CardContent></Card>}

  </main>
}

function Backfill({ data, failure, onSubmit, busy, open, onOpenChange }: { data: DashboardData; failure: { field: string; message: string } | null; onSubmit: (fields: Record<string, string>) => Promise<boolean>; busy: boolean; open: boolean; onOpenChange: (open: boolean) => void }) {
  const [fields, setFields] = useState(() => ({ activity: "", start: "", end: "", project_id: data.DefaultProject ? String(data.DefaultProject) : "", note: "" }))
  const [dismissed, setDismissed] = useState<string[]>([])
  // A session without a project stays out of project reports: the first save asks, the second one saves.
  const [confirmNoProject, setConfirmNoProject] = useState(false)
  const startRef = useRef<HTMLInputElement>(null)
  useEffect(() => {
    setDismissed([])
    if (failure?.field === "start") startRef.current?.focus()
  }, [failure])
  const lang = data.Lang
  const set = (key: keyof typeof fields, value: string) => { setFields(previous => ({ ...previous, [key]: value })); setDismissed(previous => [...previous, key]) }
  const fieldError = (key: string) => failure?.field === key && !dismissed.includes(key) ? failure.message : ""
  return <section className="border-t border-border/70 pt-4"><Disclosure id="backfill" open={open} onOpenChange={onOpenChange}><DisclosureTrigger className="flex min-h-11 cursor-pointer list-none items-center py-1 text-sm font-medium text-muted-foreground hover:text-foreground sm:min-h-0">{t(lang, "dash.backfillTitle")}</DisclosureTrigger><div className="grid gap-3 pb-2 pt-3">
    <p className="text-sm text-muted-foreground">{t(lang, "dash.backfillBlurb")}</p>
    <form className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-3" onSubmit={async event => { event.preventDefault(); if (!fields.project_id && !confirmNoProject) { setConfirmNoProject(true); return }; if (await onSubmit(fields)) { setConfirmNoProject(false); setFields({ activity: "", start: "", end: "", project_id: data.DefaultProject ? String(data.DefaultProject) : "", note: "" }) } }}>
      {data.OpenTasks?.length ? <div className="grid gap-1.5"><Label htmlFor="b-task" className="text-xs">{t(lang, "dash.taskChoose")}</Label>
        <Select value="" onValueChange={value => { const task = (data.OpenTasks ?? []).find(item => String(item.ID) === value); if (task) { set("activity", task.Title); set("project_id", String(task.ProjectID)) } }}>
          <SelectTrigger id="b-task" className="w-full"><SelectValue placeholder={t(lang, "dash.taskPlaceholder")} /></SelectTrigger>
          <SelectContent>{data.OpenTasks.map(task => <SelectItem key={task.ID} value={String(task.ID)}>{task.Title}</SelectItem>)}</SelectContent>
        </Select>
      </div> : null}
      <div className="grid gap-1.5"><Label htmlFor="b-activity" className="text-xs">{t(lang, "dash.activity")}</Label><Input id="b-activity" list="known-activities" placeholder={t(lang, "ph.activity")} value={fields.activity} onChange={event => set("activity", event.target.value)} required />{fieldError("activity") && <span className="text-xs text-destructive">{fieldError("activity")}</span>}<span className="text-xs text-muted-foreground">{t(lang, "ts.noProjectHint")}</span></div>
      <div className="grid gap-1.5"><Label htmlFor="b-start" className="text-xs">{t(lang, "dash.startLabel")}</Label><Input id="b-start" ref={startRef} aria-invalid={fieldError("start") ? true : undefined} aria-describedby="b-start-error" placeholder={t(lang, "ph.start")} value={fields.start} onChange={event => set("start", event.target.value)} required /><span id="b-start-error" role="alert" className="text-xs text-destructive">{fieldError("start")}</span></div>
      <div className="grid gap-1.5"><Label htmlFor="b-end" className="text-xs">{t(lang, "stats.end")}</Label><Input id="b-end" aria-invalid={fieldError("end") ? true : undefined} placeholder={t(lang, "ph.end")} value={fields.end} onChange={event => set("end", event.target.value)} required /><span id="b-end-error" role="alert" className="text-xs text-destructive">{fieldError("end")}</span></div>
      <div className="grid gap-1.5"><Label htmlFor="b-project" className="text-xs">{t(lang, "dash.projectLabel")}</Label><Select value={fields.project_id || "none"} onValueChange={value => { set("project_id", value === "none" ? "" : value); setConfirmNoProject(false) }}><SelectTrigger id="b-project" data-value={fields.project_id || "0"}><SelectValue placeholder={t(lang, "dash.projectLabel")} /></SelectTrigger><SelectContent><SelectItem value="none">{t(lang, "dash.uncategorized")}</SelectItem>{data.Projects.map(item => <SelectItem key={item.ID} value={String(item.ID)}>{item.Name}</SelectItem>)}</SelectContent></Select></div>
      <div className="grid gap-1.5"><Label htmlFor="b-note" className="text-xs">{t(lang, "stats.note")}</Label><Input id="b-note" name="note" placeholder={t(lang, "dash.noteShort")} value={fields.note} onChange={event => set("note", event.target.value)} /></div>
      {confirmNoProject && <p role="alert" className="text-sm text-muted-foreground sm:col-span-2 lg:col-span-3">{t(lang, "dash.noProjectWarning")}</p>}
      <Button type="submit" className="self-end" disabled={busy}>{t(lang, confirmNoProject ? "dash.saveWithoutProject" : "dash.addSession")}</Button>
    </form>
  </div></Disclosure></section>
}

function LiveClock({ session, className = "" }: { session: Session; className?: string }) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [])
  return <time className={`font-mono tabular-nums ${className}`} data-state={session.Paused ? undefined : "running"}>{clockLabel(sessionElapsedSeconds(session, now))}</time>
}

function PageReady({ onReady }: { onReady?: () => void }) {
  useEffect(() => { onReady?.() }, [onReady])
  return null
}

function PageScreen({ bootstrap, restoreFocus, routeKey, onReady }: { bootstrap: ReactPageBootstrap; restoreFocus: boolean; routeKey: string; onReady?: () => void }) {
  const data = bootstrap.data
  return (
    <Suspense fallback={<PageSkeleton lang={bootstrap.shell.lang} />}>
      {/* A public door centres its one card on the page, so its column reaches the
          bottom of the shell; a signed-in page scrolls inside its own sheet. */}
      <div key={`${routeKey}:${bootstrap.shell.lang}`} className={bootstrap.shell.user ? undefined : "flex flex-1 flex-col"}>
          {"NewProject" in data && data.NewProject
            ? <ProjectCreate data={data as ProjectCreateData} />
            // Карточка клиента и список клиентов делят с проектами ветку
            // ShowArchived, поэтому обе их проверки выше общей ветки проектов.
            : "ClientDetailReact" in data && data.ClientDetailReact
            ? <ClientDetailPage data={data as ClientDetailData} />
            : "ClientsReact" in data && data.ClientsReact
            ? <ClientsPage data={data as ClientsPageData} />
            : "GoalsReact" in data && data.GoalsReact
            ? <GoalsPage data={data as GoalsData} />
            : "CRMReact" in data && data.CRMReact
            ? <CRMPage data={data as CRMData} viewerID={bootstrap.shell.user?.id ?? 0} />
            : "CalendarReact" in data && data.CalendarReact
            ? <CalendarPage data={data as CalendarData} viewerID={bootstrap.shell.user?.id ?? 0} />
            : "ReactTags" in data && data.ReactTags
            ? <TagsPage data={data as TagsData} />
            : "GraphReact" in data && data.GraphReact
            ? <GraphPage data={data as GraphData} />
            : "TimesheetReact" in data && data.TimesheetReact
            ? <TimesheetPage initial={data as TimesheetData} />
            : "PayrollReact" in data && data.PayrollReact
            ? "PayrollDetail" in data && data.PayrollDetail
              ? <PayrollDetail data={data as PayrollDetailData} />
              : <Payroll data={data as PayrollData} />
            : "ScheduleReact" in data && data.ScheduleReact
            ? <SchedulePage initial={data as ScheduleData} />
            : "TasksReact" in data && data.TasksReact
            ? <TasksPage data={data as TasksData} />
            : "TaskDetailReact" in data && data.TaskDetailReact
            ? <TaskDetailPage data={data as TaskDetailData} />
            : "InvoicesReact" in data && data.InvoicesReact
            ? <InvoicesPage data={data as InvoicesData} />
            : (("InvoiceReact" in data && data.InvoiceReact) || ("InvoiceActReact" in data && data.InvoiceActReact))
            ? "InvoiceActReact" in data && data.InvoiceActReact
              ? <InvoiceActPage data={data as InvoiceDetailData} />
              : <InvoiceDetailPage data={data as InvoiceDetailData} />
            : "ByProject" in data && "Sessions" in data && data.Active === "stats"
            ? <StatsPage data={data as StatsData} />
            : "ReportRunReact" in data && data.ReportRunReact
            ? <ReportRunPage data={data as ReportRunData} />
            : "ReportsReact" in data && data.ReportsReact
            ? <ReportsPage data={data as ReportsData} />
            : "ReportsEnabled" in data
            ? <ExportPage data={data as ExportData} />
            : "MarketReact" in data && data.MarketReact
            ? <MarketplacePage data={data as MarketplaceData} />
            : "IntegrationReact" in data && data.IntegrationReact
            ? <IntegrationDetailPage data={data as IntegrationDetailData} />
            : "IntegrationsReact" in data && data.IntegrationsReact
            ? <IntegrationsPage data={data as IntegrationsData} />
            : "TokensReact" in data && data.TokensReact
            ? <TokensPage data={data as TokensData} />
            : "ProfileReact" in data && data.ProfileReact
            ? <ProfilePage data={data as ProfileData} />
            : "PrefsReact" in data && data.PrefsReact
            ? <PreferencesPage data={data as PreferencesData} />
            : "NotificationsReact" in data && data.NotificationsReact
            ? <NotificationsPage data={data as NotificationsData} />
            : "CalendarSyncReact" in data && data.CalendarSyncReact
            ? <CalendarSyncPage data={data as CalendarSyncData} />
            : "TeamSettingsReact" in data && data.TeamSettingsReact
            ? <TeamSettingsPage data={data as TeamSettingsData} />
            : "MembersReact" in data && data.MembersReact
            ? <TeamMembersPage data={data as TeamMembersData} />
            : "InvitesReact" in data && data.InvitesReact
            ? <TeamInvitesPage data={data as TeamInvitesData} />
            : "SectionsReact" in data && data.SectionsReact
            ? <SectionsPage data={data as SectionsData} />
            : "WebhooksReact" in data && data.WebhooksReact
            ? <WebhooksPage data={data as WebhooksData} />
            : "AgentActionsReact" in data && data.AgentActionsReact
            ? <AgentActionsPage data={data as AgentActionsData} />
            : "AuditReact" in data && data.AuditReact
            ? <AuditPage data={data as AuditData} />
            : "AccountingReact" in data && data.AccountingReact
            ? <AccountingPage data={data as AccountingData} />
            : "AccessDeniedReact" in data && data.AccessDeniedReact
            ? <AccessDeniedPage data={data as AccessDeniedData} />
            : "HelpReact" in data && data.HelpReact
            ? <HelpPage data={data as HelpData} />
            : "ImportReact" in data && data.ImportReact
            ? <ImportPage data={data as ImportData} />
            : "InviteReact" in data && data.InviteReact
            ? <InviteAcceptPage data={data as InviteAcceptData} />
            : "AuthReact" in data && data.AuthReact
            ? <AuthPage data={data as AuthPageData} />
            : "Sessions" in data
            ? <ProjectDetail data={data as ProjectDetailData} />
            : "ShowArchived" in data
            ? <ProjectList data={data as ProjectListData} />
            : <DashboardApp initial={data as DashboardData} restoreFocus={restoreFocus} />}
        <PageReady onReady={onReady} />
      </div>
    </Suspense>
  )
}

function parseBootstrap(html: string): { bootstrap: ReactPageBootstrap; title: string; translations: Record<string, string> } | null {
  const document = new DOMParser().parseFromString(html, "text/html")
  const payload = document.getElementById("react-page-data")
  if (!payload) return null
  try {
    const bootstrap = JSON.parse(payload.textContent || "") as ReactPageBootstrap
    if (!bootstrap.data || !bootstrap.shell) return null
    return { bootstrap, title: document.title, translations: Object.fromEntries(Object.entries(document.body.dataset).filter(([key]) => key.startsWith("i18n"))) as Record<string, string> }
  } catch {
    return null
  }
}

function preloadInitialPage(data: ReactPageData): Promise<unknown> {
  if ("NewProject" in data && data.NewProject) return ProjectCreate.preload()
  if ("ClientDetailReact" in data && data.ClientDetailReact) return ClientDetailPage.preload()
  if ("ClientsReact" in data && data.ClientsReact) return ClientsPage.preload()
  if ("GoalsReact" in data && data.GoalsReact) return GoalsPage.preload()
  if ("CRMReact" in data && data.CRMReact) return CRMPage.preload()
  if ("CalendarReact" in data && data.CalendarReact) return CalendarPage.preload()
  if ("ReactTags" in data && data.ReactTags) return TagsPage.preload()
  if ("GraphReact" in data && data.GraphReact) return GraphPage.preload()
  if ("TimesheetReact" in data && data.TimesheetReact) return TimesheetPage.preload()
  if ("PayrollReact" in data && data.PayrollReact) return "PayrollDetail" in data && data.PayrollDetail ? PayrollDetail.preload() : Payroll.preload()
  if ("ScheduleReact" in data && data.ScheduleReact) return SchedulePage.preload()
  if ("TasksReact" in data && data.TasksReact) return TasksPage.preload()
  if ("TaskDetailReact" in data && data.TaskDetailReact) return TaskDetailPage.preload()
  if ("InvoicesReact" in data && data.InvoicesReact) return InvoicesPage.preload()
  if ("InvoiceActReact" in data && data.InvoiceActReact) return InvoiceActPage.preload()
  if ("InvoiceReact" in data && data.InvoiceReact) return InvoiceDetailPage.preload()
  if ("ByProject" in data && "Sessions" in data && data.Active === "stats") return StatsPage.preload()
  if ("ReportRunReact" in data && data.ReportRunReact) return ReportRunPage.preload()
  if ("ReportsReact" in data && data.ReportsReact) return ReportsPage.preload()
  if ("ReportsEnabled" in data) return ExportPage.preload()
  if ("MarketReact" in data && data.MarketReact) return MarketplacePage.preload()
  if ("IntegrationReact" in data && data.IntegrationReact) return IntegrationDetailPage.preload()
  if ("IntegrationsReact" in data && data.IntegrationsReact) return IntegrationsPage.preload()
  if ("TokensReact" in data && data.TokensReact) return TokensPage.preload()
  if ("ProfileReact" in data && data.ProfileReact) return ProfilePage.preload()
  if ("PrefsReact" in data && data.PrefsReact) return PreferencesPage.preload()
  if ("NotificationsReact" in data && data.NotificationsReact) return NotificationsPage.preload()
  if ("CalendarSyncReact" in data && data.CalendarSyncReact) return CalendarSyncPage.preload()
  if ("TeamSettingsReact" in data && data.TeamSettingsReact) return TeamSettingsPage.preload()
  if ("MembersReact" in data && data.MembersReact) return TeamMembersPage.preload()
  if ("InvitesReact" in data && data.InvitesReact) return TeamInvitesPage.preload()
  if ("SectionsReact" in data && data.SectionsReact) return SectionsPage.preload()
  if ("WebhooksReact" in data && data.WebhooksReact) return WebhooksPage.preload()
  if ("AgentActionsReact" in data && data.AgentActionsReact) return AgentActionsPage.preload()
  if ("AuditReact" in data && data.AuditReact) return AuditPage.preload()
  if ("AccountingReact" in data && data.AccountingReact) return AccountingPage.preload()
  if ("AccessDeniedReact" in data && data.AccessDeniedReact) return AccessDeniedPage.preload()
  if ("HelpReact" in data && data.HelpReact) return HelpPage.preload()
  if ("ImportReact" in data && data.ImportReact) return ImportPage.preload()
  if ("InviteReact" in data && data.InviteReact) return InviteAcceptPage.preload()
  if ("AuthReact" in data && data.AuthReact) return AuthPage.preload()
  if ("Sessions" in data) return ProjectDetail.preload()
  if ("ShowArchived" in data) return ProjectList.preload()
  return Promise.resolve()
}

// A form's answer rides in ?flash=… and a failed sign-in in ?error=…, for the
// one page that shows it. The page keeps the message in its own state, so the
// address drops the code: the bar shows the page, and a reload does not repeat
// the message.
function withoutAnswer(href: string) {
  const url = new URL(href)
  url.searchParams.delete("flash")
  url.searchParams.delete("error")
  return url.href
}

// The menu item that leads to this address: its name, and the key the sidebar
// lights it by. The page's own title arrives only with the page, so the menu's
// name stands in while it loads, and the menu lights that item meanwhile.
function menuTarget(url: URL): { title: string; key: string } | null {
  const link = [...document.querySelectorAll<HTMLAnchorElement>('[data-sidebar="sidebar"] a[href], [data-mobile-nav] a[href], [role="dialog"] a[href]')]
    .find(item => new URL(item.href, location.href).pathname === url.pathname)
  const title = link?.textContent?.replace(/\s+/g, " ").trim()
  if (!title) return null
  return { title, key: nav.find(item => item.href === url.pathname)?.key ?? "" }
}

function AppRouter({ initial, onReady }: { initial: ReactPageBootstrap; onReady?: () => void }) {
  const [route, setRoute] = useState(() => ({
    bootstrap: initial,
    title: document.title,
    translations: Object.fromEntries(Object.entries(document.body.dataset).filter(([key]) => key.startsWith("i18n"))) as Record<string, string>,
    key: location.pathname + location.search,
    restoreFocus: document.activeElement instanceof HTMLInputElement && document.activeElement.name === "activity",
    focusMain: false,
  }))
  // The destination of a navigation that is taking a while: its menu name, shown
  // in a skeleton in place of the old page. Null while the old page is fine.
  const [loading, setLoading] = useState<{ title: string; key: string; path: string } | null>(null)
  useLayoutEffect(() => {
    document.documentElement.lang = route.bootstrap.shell.lang
    document.title = route.title
    Object.assign(document.body.dataset, route.translations)
    document.dispatchEvent(new Event("paratrack:languagechange"))
  }, [route.bootstrap.shell.lang, route.title, route.translations])
  const request = useRef<AbortController | null>(null)
  const scrollPositions = useRef(new Map<string, number>())

  useEffect(() => {
    history.replaceState({ ...history.state, paratrack: true }, "", withoutAnswer(location.href))
    // "replace" swaps the page in place: same history entry, same scroll. A
    // settings choice uses it to show the server's answer, not a stale copy.
    const navigate = async (url: URL, mode: "push" | "pop" | "replace", restoreFocus = false) => {
      request.current?.abort()
      const controller = new AbortController()
      request.current = controller
      // A menu destination has a name the screen can show before its page arrives.
      // Anything else has none, so it keeps the old page.
      const destination = mode === "replace" ? null : menuTarget(url)
      // The old page stays on screen until the new one is ready. After a short
      // wait the screen says that something is on its way: a menu destination
      // gets a skeleton under its name, anything else dims the old page. A fast
      // page never shows either.
      const pending = window.setTimeout(() => {
        root?.setAttribute("data-navigating", "")
        setLoading(destination ? { ...destination, path: url.pathname } : null)
      }, 150)
      if (mode === "push") {
        const currentKey = location.pathname + location.search
        scrollPositions.current.set(currentKey, window.scrollY)
      }
      try {
        const response = await fetch(url, { credentials: "same-origin", signal: controller.signal, headers: { Accept: "text/html" } })
        if (!response.ok || new URL(response.url).origin !== location.origin) throw new Error("Navigation response unavailable")
        const result = parseBootstrap(await response.text())
        if (!result) throw new Error("Navigation did not return a React page")
        // Keep the current screen and navigation intact until the next chunk
        // is ready. A newer navigation must also supersede a pending import.
        await Promise.all([preloadInitialPage(result.bootstrap.data), loadDictionary(result.bootstrap.shell.lang)])
        if (controller.signal.aborted) return
        const finalURL = new URL(response.url)
        if (url.hash) finalURL.hash = url.hash
        if (mode === "push") history.pushState({ paratrack: true }, "", withoutAnswer(finalURL.href))
        if (mode === "replace") history.replaceState({ paratrack: true }, "", withoutAnswer(finalURL.href))
        // A replaced page gets a new key even at the same address, so it mounts
        // again with the data the server just sent.
        const key = finalURL.pathname + finalURL.search + (mode === "replace" ? `#${Date.now()}` : "")
        // The skeleton leaves in the same frame the new page arrives, so no
        // frame shows the old page again.
        startTransition(() => {
          setLoading(null)
          setRoute({ bootstrap: result.bootstrap, title: result.title, translations: result.translations, key, restoreFocus, focusMain: true })
        })
        requestAnimationFrame(() => {
          if (mode === "pop") window.scrollTo(0, scrollPositions.current.get(finalURL.pathname + finalURL.search) || 0)
          else if (finalURL.hash) document.getElementById(decodeURIComponent(finalURL.hash.slice(1)))?.scrollIntoView()
          else if (mode === "push") window.scrollTo(0, 0)
        })
      } catch (error) {
        if (controller.signal.aborted) return
        location.assign(url.href)
      } finally {
        window.clearTimeout(pending)
        // A newer navigation owns the indicator while it is on its way.
        if (request.current === controller) root?.removeAttribute("data-navigating")
      }
    }
    const click = (event: MouseEvent) => {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      const target = event.target
      if (!(target instanceof Element)) return
      const anchor = target.closest("a[href]")
      if (!(anchor instanceof HTMLAnchorElement)) return
      const inReactRoot = root?.contains(anchor) === true
      const inMobileSidebar = anchor.closest('[data-sidebar="sidebar"]') !== null
      if (!inReactRoot && !inMobileSidebar) return
      if (anchor.target && anchor.target !== "_self" || anchor.hasAttribute("download") || anchor.relList.contains("external")) return
      const url = new URL(anchor.href, location.href)
      if (url.origin !== location.origin || !["http:", "https:"].includes(url.protocol)) return
      if (url.pathname === location.pathname && url.search === location.search) {
        // A link to the page you are on is not a reload. Left alone, the browser
        // fetches the same document again and the screen blanks. An anchor on this
        // page keeps the browser's own jump.
        if (url.hash) return
        event.preventDefault()
        window.scrollTo({ top: 0 })
        return
      }
      event.preventDefault()
      void navigate(url, "push")
    }
    const submit = (event: SubmitEvent) => {
      if (event.defaultPrevented) return
      const form = event.target
      if (!(form instanceof HTMLFormElement) || !root?.contains(form)) return
      const submitter = event.submitter instanceof HTMLButtonElement || event.submitter instanceof HTMLInputElement ? event.submitter : null
      const method = (submitter?.getAttribute("formmethod") || form.method || "get").toLowerCase()
      const target = submitter?.getAttribute("formtarget") || form.target
      if (method !== "get" || target && target !== "_self") return
      const url = new URL(submitter?.getAttribute("formaction") || form.action || location.href, location.href)
      if (url.origin !== location.origin || !["http:", "https:"].includes(url.protocol)) return
      if (url.pathname.startsWith("/api/")) return
      const params = new URLSearchParams()
      for (const [key, value] of new FormData(form, submitter || undefined)) {
        if (typeof value === "string") params.append(key, value)
        else return
      }
      url.search = params.toString()
      event.preventDefault()
      void navigate(url, "push")
    }
    const pop = () => { void navigate(new URL(location.href), "pop") }
    const customNavigate = (event: Event) => {
      const navigation = event as CustomEvent<{ url?: string; focusActivity?: boolean; replace?: boolean }>
      if (!navigation.detail?.url) return
      event.preventDefault()
      const url = new URL(navigation.detail.url, location.href)
      if (url.origin === location.origin) void navigate(url, navigation.detail.replace ? "replace" : "push", navigation.detail.focusActivity === true)
    }
    document.addEventListener("click", click)
    root?.addEventListener("submit", submit)
    window.addEventListener("popstate", pop)
    window.addEventListener("paratrack:navigate", customNavigate)
    return () => {
      request.current?.abort()
      document.removeEventListener("click", click)
      root?.removeEventListener("submit", submit)
      window.removeEventListener("popstate", pop)
      window.removeEventListener("paratrack:navigate", customNavigate)
    }
  }, [])

  useEffect(() => {
    if (route.focusMain && !route.restoreFocus) document.getElementById("main")?.focus({ preventScroll: true })
  }, [route.focusMain, route.key, route.restoreFocus])

  const { shell } = route.bootstrap
  // While a menu destination loads, the menu lights that destination, not the page being left.
  const shownShell = loading ? { ...shell, active: loading.key, requestPath: loading.path } : shell
  return <ApplicationShell shell={shownShell}>{loading ? <PageSkeleton lang={shell.lang} title={loading.title} /> : <PageScreen bootstrap={route.bootstrap} restoreFocus={route.restoreFocus} routeKey={route.key} onReady={onReady} />}<ToastStack />{shownShell.user && shownShell.active !== "dashboard" && <MiniBar lang={shell.lang} />}</ApplicationShell>
}

// The offline layer wraps fetch before any page request goes out.
installOffline()
startOffline()
installConfirmForms()
installFormMessages()
if (root && payload) {
  try {
    const initial = JSON.parse(payload.textContent || "{}") as ReactPageBootstrap
    await Promise.all([preloadInitialPage(initial.data), loadDictionary(initial.shell.lang)])
    if (root.isConnected) {
      await new Promise<void>(resolve => {
        // The boundary turns a render crash into a card with a reload,
        // instead of the blank page the crash used to leave behind.
        createRoot(root).render(<StrictMode><AppErrorBoundary><AppRouter initial={initial} onReady={resolve} /></AppErrorBoundary></StrictMode>)
      })
    }
  } catch (error) {
    console.error("Could not initialize dashboard", error)
  }
}

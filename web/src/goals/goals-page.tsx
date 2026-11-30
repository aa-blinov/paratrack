import { requestConfirmation } from "@/components/confirmation-dialog"
import * as React from "react"
import { Flag, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Progress } from "@/components/ui/progress"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { DisclosureSection } from "@/components/disclosure-section"
import { translate as t } from "@/i18n"
import { durationLabel } from "@/dashboard/time"
import type { GoalView, GoalsData } from "@/dashboard/types"
import { responseMessage } from "@/lib/response-message"
import { ColorMark } from "@/components/color-mark"
import { DEFAULT_ACTIVITY_COLOR } from "@/lib/activity-color"

type ProgressItem = { goal: { id: number; activity_id: number; period: string; target_minutes: number; kind?: string }; activity_name: string; achieved_minutes: number; percent_complete: number; period_start: string; period_end: string }

// Each period edge is midnight in the workspace zone, and the first ten characters of its
// text are that calendar day there. The label is built from the day, not from the instant:
// a browser west of UTC would show the day before, and one east of it could show the day after.
function dayOf(edge: string) {
  return new Date(`${edge.slice(0, 10)}T00:00:00Z`)
}

function dateLabel(day: Date, lang: string) {
  return new Intl.DateTimeFormat(lang === "ru" ? "ru-RU" : "en-US", { month: "short", day: "numeric", timeZone: "UTC" }).format(day)
}

export function GoalsPage({ data }: { data: GoalsData }) {
  const [goals, setGoals] = React.useState(data.Goals)
  const [period, setPeriod] = React.useState("daily")
  const [kind, setKind] = React.useState("min")
  const [busy, setBusy] = React.useState(false)
  const [error, setError] = React.useState("")
  const lang = data.Lang
  const canPlan = data.CanPlan ?? data.CanManage

  // Offline, the action is queued and the progress list refreshes when the
  // connection is back, so a failed refresh is not the person's failure.
  function failureText(cause: unknown): string {
    if (cause instanceof TypeError) return t(lang, "pwa.offline")
    return cause instanceof Error ? cause.message : t(lang, "err.generic")
  }
  async function refreshQuietly() {
    try { await refresh() } catch { /* the list catches up when the connection returns */ }
  }

  async function request(url: string, method: string, body?: URLSearchParams) {
    const response = await fetch(url, { method, credentials: "same-origin", headers: { "X-CSRF-Token": data.CSRFToken, ...(body ? { "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8" } : {}) }, body })
    // The offline layer answers a queued write with 202: the goal is a
    // promise to send, not a done change, and the page keeps its state
    // until the replay lands.
    if (response.headers.get("X-Offline-Queued")) return "queued"
    if (!response.ok) throw new Error(await responseMessage(response))
    return "saved"
  }

  async function refresh() {
    const response = await fetch("/api/goals/progress", { credentials: "same-origin", headers: { Accept: "application/json" } })
    if (!response.ok) throw new Error(response.statusText)
    const payload = await response.json() as { progress: ProgressItem[] }
    const colors = new Map(data.Activities.map(activity => [activity.Name, activity.Color]))
    setGoals(payload.progress.map(item => ({
      ID: item.goal.id, ActivityName: item.activity_name, Color: colors.get(item.activity_name) || DEFAULT_ACTIVITY_COLOR, Period: item.goal.period,
      TargetMinutes: item.goal.target_minutes, TargetLabel: durationLabel(item.goal.target_minutes * 60, lang), Kind: item.goal.kind,
      AchievedMinutes: item.achieved_minutes, AchievedLabel: durationLabel(item.achieved_minutes * 60, lang), Percent: item.percent_complete,
      PeriodStartLabel: dateLabel(dayOf(item.period_start), lang), PeriodEndLabel: dateLabel(new Date(dayOf(item.period_end).getTime() - 864e5), lang), PeriodRangeLabel: t(lang, `goals.${item.goal.period}`),
    })))
  }

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const formElement = event.currentTarget
    const form = new FormData(formElement)
    const body = new URLSearchParams({ activity: String(form.get("activity") || ""), period, minutes: String(form.get("minutes") || ""), kind })
    setBusy(true); setError("")
    try {
      // A queued goal is taken: the form clears, the banner says it waits,
      // and the progress list catches up after the replay.
      if (await request("/api/goals", "POST", body) === "queued") { formElement.reset(); return }
      await refresh()
      formElement.reset()
    } catch (cause) { setError(failureText(cause)) }
    finally { setBusy(false) }
  }

  async function remove(goal: GoalView) {
    if (!await requestConfirmation(t(lang, "goals.confirmDelete"))) return
    setBusy(true); setError("")
    try {
      if (await request(`/api/goals?${new URLSearchParams({ activity: goal.ActivityName, period: goal.Period })}`, "DELETE") === "queued") return
      await refresh()
    } catch (cause) { setError(failureText(cause)) }
    finally { setBusy(false) }
  }

  React.useEffect(() => {
    const timer = window.setInterval(() => void refreshQuietly(), 60_000)
    return () => window.clearInterval(timer)
  }, [])

  return <main className="mx-auto w-full max-w-6xl space-y-5">
    <header><h1 className="type-page">{t(lang, "nav.goals")}</h1><p className="mt-1 text-sm text-muted-foreground">{t(lang, "goals.blurbFull")}{!canPlan && ` ${t(lang, "goals.managersSet")}`}</p></header>
    {error && <p role="alert" className="rounded-xl border border-destructive/40 p-3 text-sm text-destructive">{error}</p>}
    {canPlan && <DisclosureSection title={t(lang, "goals.new")} defaultOpen={!goals.length}>
      <form onSubmit={submit} className="goal-form" aria-busy={busy}>
        <datalist id="goal-activities">{data.Activities.map(activity => <option key={activity.ID} value={activity.Name} />)}</datalist>
        <div className="grid gap-2"><Label htmlFor="goal-activity">{t(lang, "dash.activity")}</Label><Input id="goal-activity" name="activity" list="goal-activities" placeholder={t(lang, "ph.activity")} required /></div>
        <div className="grid gap-2"><Label htmlFor="goal-period">{t(lang, "goals.period")}</Label><Select value={period} onValueChange={setPeriod}><SelectTrigger id="goal-period" className="w-full"><SelectValue /></SelectTrigger><SelectContent>{(["daily", "weekly", "monthly"] as const).map(item => <SelectItem key={item} value={item}>{t(lang, `goals.${item}`)}</SelectItem>)}</SelectContent></Select></div>
        <div className="grid gap-2"><Label htmlFor="goal-kind">{t(lang, "goals.kind")}</Label><Select value={kind} onValueChange={setKind}><SelectTrigger id="goal-kind" className="w-full"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="min">{t(lang, "goals.kindMin")}</SelectItem><SelectItem value="max">{t(lang, "goals.kindMax")}</SelectItem></SelectContent></Select></div>
        <div className="grid gap-2"><Label htmlFor="goal-minutes">{t(lang, "goals.minutes")}</Label><Input id="goal-minutes" name="minutes" type="number" min="1" max="10000" required placeholder="120" /></div>
        <Button type="submit" disabled={busy}><Flag aria-hidden="true" />{t(lang, "goals.set")}</Button>
      </form>
    </DisclosureSection>}
    {goals.length ? <Card><CardHeader><CardTitle>{t(lang, "goals.current")}</CardTitle></CardHeader><CardContent className="grid gap-5">
      {goals.map(goal => <div key={`${goal.ActivityName}:${goal.Period}`} className="grid gap-2">
        <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-sm">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2"><strong className="inline-flex items-start gap-2"><ColorMark color={goal.Color} />{goal.ActivityName}</strong><span className="text-muted-foreground">{goal.PeriodRangeLabel} ({goal.PeriodStartLabel} – {goal.PeriodEndLabel})</span></div>
          <div className="flex items-center gap-2"><span className={`whitespace-nowrap font-mono tabular-nums${goal.Kind === "max" && goal.Percent >= 100 ? " text-destructive" : ""}`}>{goal.AchievedLabel}<span className="text-muted-foreground"> / {goal.Kind === "max" ? t(lang, "goals.limitOf", goal.TargetLabel) : goal.TargetLabel}</span></span>{canPlan && <Button variant="ghost" size="icon" disabled={busy} title={t(lang, "goals.delete")} aria-label={t(lang, "goals.delete")} onClick={() => void remove(goal)}><Trash2 aria-hidden="true" /></Button>}</div>
        </div>
        <Progress value={Math.min(goal.Percent, 100)} className={goal.Kind === "max" && goal.Percent >= 100 ? "[&>*]:bg-destructive" : goal.Kind === "max" && goal.Percent >= 80 ? "[&>*]:bg-pending" : undefined} aria-label={`${goal.ActivityName}: ${goal.AchievedLabel} / ${goal.TargetLabel}`} />
      </div>)}
    </CardContent></Card> : <div className="py-8 text-center text-sm text-muted-foreground"><p className="font-medium">{t(lang, "goals.noGoals")}</p><p>{canPlan ? t(lang, "goals.noGoalsHint") : t(lang, "goals.noGoalsMember")}</p></div>}
  </main>
}

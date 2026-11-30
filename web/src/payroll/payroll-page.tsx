import * as React from "react"
import { Flash } from "@/components/flash"
import { Disclosure, DisclosureTrigger, openDisclosure } from "@/components/ui/disclosure"
import { ArrowLeft, Download, Plus, Printer, Trash2 } from "lucide-react"
import { EmptyState } from "@/components/empty-state"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { DisclosureSection } from "@/components/disclosure-section"
import { translate as t } from "@/i18n"
import type { PayrollData, PayrollDetailData, PayrollRecalcPreview } from "@/dashboard/types"
import { DateField } from "@/components/date-field"
import { OverlapConfirm } from "@/payroll/overlap-confirm"

type PayrollPreview = {
  hours: string
  amount: string
  lines: number
  blockedHours?: string
  blockedAmount?: string
  paidHours?: string
  paidAmount?: string
  overlaps?: Array<{ ID: number; Number: string }>
  paidRuns?: Array<{ ID: number; Number: string }>
  weeks?: Array<{ date: string; last: string; label: string; included: boolean; paidUsers: number }>
  fingerprint?: string
}

function Status({ lang, status }: { lang: string; status: string }) {
  // Same reason as the invoice status: the colour belongs to the role in
  // ui.css, so the variant must not paint a background of its own.
  return <Badge variant="secondary" className={`doc-status is-${status}`}>{t(lang, `status.${status}`)}</Badge>
}

export function PayrollPage({ data }: { data: PayrollData }) {
  const lang = data.Lang
  const members = data.Members ?? []
  const initialSelected = React.useMemo(() => {
    if (data.DefUserIDs && data.DefUserIDs.length > 0) return data.DefUserIDs
    return members.map(m => m.ID)
  }, [data.DefUserIDs, members])
  const [selectedIds, setSelectedIds] = React.useState<number[]>(initialSelected)
  const [period, setPeriod] = React.useState({ start: data.DefStart, end: data.DefEnd })
  const [excludedWeeks, setExcludedWeeks] = React.useState<string[]>(data.DefExcludedWeeks ?? [])
  const [preview, setPreview] = React.useState<PayrollPreview | null>(null)
  const [previewing, setPreviewing] = React.useState(false)
  const toggleMember = (id: number) => setSelectedIds(prev => prev.includes(id) ? prev.filter(x => x !== id) : [...prev, id])
  const allSelected = members.length > 0 && selectedIds.length === members.length

  React.useEffect(() => {
    if (!period.start || !period.end || selectedIds.length === 0) {
      setPreview(null)
      setPreviewing(false)
      return
    }
    const controller = new AbortController()
    setPreview(null)
    setPreviewing(true)
    const timer = window.setTimeout(async () => {
      try {
        const query = new URLSearchParams({ start: period.start, end: period.end })
        for (const id of selectedIds) query.append("user_id", String(id))
        for (const week of excludedWeeks) query.append("excluded_week", week)
        const response = await fetch(`/payroll/preview?${query}`, { credentials: "same-origin", signal: controller.signal })
        if (!response.ok) return
        setPreview(await response.json() as PayrollPreview)
      } catch {
        // The server still validates and prices the run on submit.
      } finally {
        if (!controller.signal.aborted) setPreviewing(false)
      }
    }, 250)
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [period.start, period.end, selectedIds, excludedWeeks])
  return <main className="mx-auto w-full max-w-6xl space-y-5">
    <Flash message={data.Flash} ok={data.FlashOK} />
    <header className="flex flex-wrap items-end justify-between gap-3"><div><h1 className="type-page">{t(lang, "pay.title")}</h1></div>{data.CanManage && data.Items.length > 0 && <Button asChild size="sm"><a href="#new-payroll" onClick={() => openDisclosure("new-payroll")}>{t(lang, "pay.generate")}</a></Button>}</header>
    {!!data.Overlap && <OverlapConfirm lang={lang} csrfToken={data.CSRFToken} overlap={data.Overlap} start={data.DefStart} end={data.DefEnd} notes={data.DefNotes} userIds={data.DefUserIDs} excludedWeeks={data.DefExcludedWeeks} expect={data.DefExpect} />}



    {data.Items.length ? <Card><CardHeader><CardTitle>{t(lang, "pay.list")}</CardTitle></CardHeader><CardContent>
      <div className="grid gap-3 sm:hidden">{data.Items.map(item => <article key={item.ID} className="grid gap-2 border-b pb-3 last:border-0 last:pb-0"><div className="flex flex-wrap items-center justify-between gap-2"><a href={`/payroll/${item.ID}`} className="py-1 font-mono type-section underline-offset-4 hover:underline">{item.Number}</a><Status lang={lang} status={item.Status} /></div><p className="text-xs text-muted-foreground">{item.Period}{item.DuplicateOf && <span className="block mt-0.5">{t(lang, "pay.duplicateOf", item.DuplicateOf)}</span>}</p>{item.Members && <p className="text-xs text-muted-foreground">{item.Members}</p>}<dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm"><div><dt className="text-xs text-muted-foreground">{t(lang, "inv.hours")}</dt><dd className="font-mono tabular-nums">{item.Hours}</dd></div><div><dt className="text-xs text-muted-foreground">{t(lang, "inv.amount")}</dt><dd className="font-mono tabular-nums">{item.Total}</dd></div></dl></article>)}</div>
      <div className="hidden overflow-x-auto sm:block"><Table>
        <TableHeader><TableRow><TableHead>{t(lang, "inv.number")}</TableHead><TableHead>{t(lang, "pay.members")}</TableHead><TableHead>{t(lang, "inv.period")}</TableHead><TableHead className="text-right">{t(lang, "inv.hours")}</TableHead><TableHead className="text-right">{t(lang, "inv.amount")}</TableHead><TableHead>{t(lang, "team.status")}</TableHead></TableRow></TableHeader>
        <TableBody>{data.Items.map(item => <TableRow key={item.ID}>
          <TableCell><a href={`/payroll/${item.ID}`} className="font-mono underline-offset-4 hover:underline">{item.Number}</a></TableCell><TableCell className="whitespace-nowrap text-xs text-muted-foreground">{item.Members}</TableCell><TableCell className="whitespace-nowrap text-xs text-muted-foreground">{item.Period}{item.DuplicateOf && <span className="block mt-0.5">{t(lang, "pay.duplicateOf", item.DuplicateOf)}</span>}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{item.Hours}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{item.Total}</TableCell><TableCell><Status lang={lang} status={item.Status} /></TableCell>
        </TableRow>)}</TableBody>
      </Table>
      </div>
    </CardContent></Card> : <Card><CardContent className="p-5">
      <EmptyState title={t(lang, "pay.empty")} text={t(lang, "pay.emptyHint")}>
        <ol className="grid list-decimal gap-1.5 ps-5 text-sm text-muted-foreground">
          <li><a className="text-foreground underline underline-offset-4" href="/settings/members">{t(lang, "pay.stepRates")}</a></li>
          <li>{t(lang, "pay.stepTime")}</li>
          <li>{t(lang, "pay.stepForm")}</li>
        </ol>
      </EmptyState>
    </CardContent></Card>}
    {data.CanManage && <DisclosureSection id="new-payroll" title={t(lang, "pay.generate")} description={t(lang, "pay.newHint")} defaultOpen>
      <form method="POST" action="/payroll" className="grid gap-4 pb-40 sm:grid-cols-2 lg:grid-cols-4 lg:items-end lg:pb-0">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="order-1 space-y-2"><Label htmlFor="pay-start">{t(lang, "inv.from")}</Label><DateField id="pay-start" name="start" required defaultValue={period.start} onValueChange={iso => setPeriod(previous => ({ ...previous, start: iso }))} buttonAriaLabel={t(lang, "pay.chooseNewStart")} /></div>
        <div className="order-1 space-y-2"><Label htmlFor="pay-end">{t(lang, "inv.to")}</Label><DateField id="pay-end" name="end" required defaultValue={period.end} onValueChange={iso => setPeriod(previous => ({ ...previous, end: iso }))} buttonAriaLabel={t(lang, "pay.chooseNewEnd")} /></div>
        <div className="order-3 grid min-w-0 gap-2 sm:col-span-2 lg:order-2"><Label htmlFor="pay-notes">{t(lang, "stats.note")}</Label><Input id="pay-notes" type="text" name="notes" defaultValue={data.DefNotes} className="min-w-0" placeholder={t(lang, "pay.notesPh")} /></div>
        <div className="sticky bottom-44 z-10 order-2 rounded-xl bg-card pb-2 sm:col-span-2 lg:order-3 lg:col-span-4 lg:static lg:bottom-auto lg:bg-transparent lg:pb-0" aria-live="polite">
          {previewing
            ? <p className="text-xs text-muted-foreground">{t(lang, "pay.previewLoading")}</p>
            : preview && <div data-payroll-preview className="grid gap-1 rounded-xl border bg-muted/40 px-3 py-2 text-sm">
              <span className="font-medium">{t(lang, "pay.previewTitle")}</span>
              {!!preview.overlaps?.length && <span className="text-xs text-warning-ink">{t(lang, "pay.previewOverlap")} {preview.overlaps.map(run => <a key={run.ID} className="mr-2 underline underline-offset-4" href={`/payroll/${run.ID}`}>{run.Number}</a>)}</span>}
              {!!preview.paidRuns?.length && <span className="text-xs text-muted-foreground">{t(lang, "pay.previewPaidRuns")} {preview.paidRuns.map(run => <a key={run.ID} className="mr-2 underline underline-offset-4" href={`/payroll/${run.ID}`}>{run.Number}</a>)}</span>}
              {preview.blockedHours && <span className="text-xs text-warning-ink">{t(lang, "pay.previewBlocked", preview.blockedHours, preview.blockedAmount || "—")}</span>}
              {preview.paidHours && <span className="text-xs text-muted-foreground">{t(lang, "pay.previewPaid", preview.paidHours, preview.paidAmount || "—")}</span>}
              <span className="flex flex-wrap items-baseline gap-x-4 gap-y-1"><span className="text-muted-foreground">{t(lang, "inv.hours")}: <span className="font-mono tabular-nums text-foreground">{preview.hours}</span></span><span className="text-muted-foreground">{t(lang, "inv.amount")}: <span className="font-mono tabular-nums text-foreground">{preview.amount}</span></span></span>
              {preview.lines === 0 && !preview.paidHours && !preview.blockedHours && <span className="text-xs text-muted-foreground">{t(lang, "pay.previewEmpty")}</span>}
            </div>}
          {!previewing && preview && <p className="mt-1 text-xs text-muted-foreground">{t(lang, "pay.previewHint")}</p>}
          {excludedWeeks.map(week => <input key={week} type="hidden" name="excluded_week" value={week} />)}
          {preview?.fingerprint && <input type="hidden" name="expect" value={preview.fingerprint} />}
          <Button type="submit" className="mt-2" disabled={previewing || !preview || members.length > 0 && selectedIds.length === 0}>{t(lang, "pay.create")}</Button>
        </div>
        {members.length > 1 && <div className="space-y-2 sm:col-span-2 lg:col-span-4 border-t pt-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs type-section text-muted-foreground">{t(lang, "pay.filterMembers")}</span>
            <Button type="button" size="sm" variant={allSelected ? "secondary" : "ghost"} className="h-6 px-2 text-xs" onClick={() => setSelectedIds(members.map(m => m.ID))}>{t(lang, "pay.filterAll")}</Button>
            {members.some(m => m.PayKind === "hourly") && <Button type="button" size="sm" variant="ghost" className="h-6 px-2 text-xs" onClick={() => setSelectedIds(members.filter(m => m.PayKind === "hourly").map(m => m.ID))}>{t(lang, "pay.filterHourly")}</Button>}
            {members.some(m => m.PayKind === "monthly") && <Button type="button" size="sm" variant="ghost" className="h-6 px-2 text-xs" onClick={() => setSelectedIds(members.filter(m => m.PayKind === "monthly").map(m => m.ID))}>{t(lang, "pay.filterMonthly")}</Button>}
          </div>
          <div className="flex flex-wrap gap-2">
            {members.map(m => {
              const checked = selectedIds.includes(m.ID)
              return <label key={m.ID} className={`inline-flex cursor-pointer items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs transition-colors ${checked ? "border-primary/50 bg-primary/5 type-section" : "border-border text-muted-foreground"}`}>
                <input type="checkbox" checked={checked} onChange={() => toggleMember(m.ID)} className="accent-primary" />
                {!allSelected && checked && <input type="hidden" name="user_id" value={String(m.ID)} />}
                <span>{m.Name}</span>
              </label>
            })}
          </div>
        </div>}
        {!!preview?.weeks?.length && <fieldset className="grid gap-2 border-t pt-3 sm:col-span-2 lg:col-span-4">
          <legend className="type-section">{t(lang, "pay.weeksTitle")}</legend>
          <p className="text-xs text-muted-foreground">{t(lang, "pay.weeksHint")}</p>
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {preview.weeks.map(week => {
              const checked = !excludedWeeks.includes(week.date)
              return <label key={week.date} className={`flex min-w-0 items-start gap-2 rounded-md border p-2 text-sm ${checked ? "border-primary/40 bg-primary/5" : "text-muted-foreground"}`}>
                <input type="checkbox" className="mt-1 accent-primary" checked={checked} onChange={() => setExcludedWeeks(previous => checked ? [...previous, week.date] : previous.filter(date => date !== week.date))} />
                <span className="min-w-0"><span className="block">{week.label}</span>{week.paidUsers > 0 && <span className="block text-xs text-warning-ink">{t(lang, "pay.weekPaidUsers", week.paidUsers)}</span>}</span>
              </label>
            })}
          </div>
        </fieldset>}
      </form>
      <p className="mt-3 text-xs text-muted-foreground">{t(lang, "pay.rateHint")} <a href="/settings/members" className="underline underline-offset-4">{t(lang, "pay.rateLink")}</a></p>
    </DisclosureSection>}
    {/* The window of the check is its own question, so it keeps its own card: beside
        the lists' title it read as a filter of the card below it. No action attribute:
        the form comes back to this page. */}
    <Card aria-labelledby="check-range-title" className="gap-3 p-4">
      <h2 id="check-range-title" className="type-section">{t(lang, "pay.checkRange")}</h2>
      <form method="GET" className="flex flex-wrap items-end gap-3">
        <div className="space-y-1"><Label htmlFor="unapproved-from">{t(lang, "inv.from")}</Label><DateField id="unapproved-from" name="unapproved_from" required defaultValue={data.UnapprovedFrom} buttonAriaLabel={t(lang, "pay.chooseCheckStart")} /></div>
        <div className="space-y-1"><Label htmlFor="unapproved-to">{t(lang, "inv.to")}</Label><DateField id="unapproved-to" name="unapproved_to" required defaultValue={data.UnapprovedTo} buttonAriaLabel={t(lang, "pay.chooseCheckEnd")} /></div>
        <Button type="submit" size="default" variant="outline">{t(lang, "pay.checkPeriod")}</Button>
      </form>
      <p className="text-xs text-muted-foreground">{t(lang, "pay.checkRangeHint")}</p>
    </Card>
    <Card aria-labelledby="unapproved-title" className="gap-3 p-4">
      <h2 id="unapproved-title" className="type-section">{t(lang, "pay.unapprovedTitle")}</h2>
      {data.UnapprovedWeeks?.length ? <div role="status" className="space-y-2">
        <p>{t(lang, "pay.unapprovedHint")}</p>
        <ul className="flex flex-col gap-2">{data.UnapprovedWeeks.map(week => <li key={week.Date} className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <a className="type-section underline underline-offset-4" href={`/timesheet?date=${week.Date}`}>{t(lang, "pay.unapprovedWeek", week.Label, week.Count)}</a>
          <span className="text-sm text-muted-foreground">{t(lang, "pay.unapprovedSummary", week.Hours, week.Amount)}</span>
          {/* Approving here saves the trip to the timesheet; the approval itself is the same one the timesheet makes. */}
          {data.CanManage && <form method="POST" action="/api/timesheet/approve" className="inline">
            <input type="hidden" name="csrf_token" value={data.CSRFToken} />
            <input type="hidden" name="start" value={week.Date} />
            <input type="hidden" name="end" value={week.Last} />
            <Button type="submit" size="sm" variant="outline">{t(lang, "pay.approveWeek")}</Button>
          </form>}
        </li>)}</ul>
      </div> : data.UnapprovedAsked ? <p className="text-muted-foreground">{t(lang, "pay.unapprovedNone")}</p> : null}
    </Card>
    <Card id="period" aria-labelledby="period-title" className="gap-3 p-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <h2 id="period-title" className="type-section">{t(lang, "pay.periodTitle")}</h2>
        {/* Any day in the month names the month; the store closes the whole month. */}
        <form method="POST" action="/api/period/close" className="flex flex-wrap items-end gap-2">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <div className="space-y-1"><Label htmlFor="period-day">{t(lang, "pay.periodMonthLabel")}</Label><DateField id="period-day" name="month" required buttonAriaLabel={t(lang, "pay.chooseMonth")} /></div>
          <Button type="submit" size="default" variant="outline">{t(lang, "pay.periodCloseAction")}</Button>
        </form>
      </div>
      <p className="text-muted-foreground">{t(lang, "pay.periodHint")}</p>
      {data.ClosedMonths?.length ? <ul className="flex flex-col gap-2">{data.ClosedMonths.map(month => <li key={month.Month} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="min-w-0"><span className="type-section">{month.Label}</span><span className="ms-2 text-xs text-muted-foreground">{month.ClosedBy ? `${month.ClosedBy}, ${month.ClosedOn}` : month.ClosedOn}</span></div>
        {month.CanReopen && <form method="POST" action="/api/period/reopen" className="inline">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <input type="hidden" name="month" value={month.Month} />
          <Button type="submit" size="default" variant="outline">{t(lang, "pay.periodReopenAction")}</Button>
        </form>}
      </li>)}</ul> : <p className="text-muted-foreground">{t(lang, "pay.periodNone")}</p>}
    </Card>
  </main>
}

export function PayrollDetail({ data }: { data: PayrollDetailData }) {
  const lang = data.Lang
  const members = data.Members ?? []
  const [adjUser, setAdjUser] = React.useState(members[0] ? String(members[0].ID) : "")
  const [adjUnit, setAdjUnit] = React.useState<"amount" | "percent">("amount")
  return <main className="mx-auto w-full max-w-5xl space-y-5">
    <Flash message={data.Flash} ok={data.FlashOK} />
    {data.CanManage && data.RecalcPreview && <RecalcPreview lang={lang} runID={data.Run.ID} csrfToken={data.CSRFToken} preview={data.RecalcPreview} />}
    <div className="no-print space-y-3">
      <div className="flex flex-wrap items-center gap-2 text-sm"><a href="/payroll" className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground"><ArrowLeft aria-hidden="true" className="size-4" />{t(lang, "pay.title")}</a><span aria-hidden="true" className="text-muted-foreground">/</span><span className="font-mono">{data.Run.Number}</span><Status lang={lang} status={data.Run.Status} /></div>
      <div className="flex flex-wrap items-center gap-2">
        {data.Run.Status !== "paid" && <form method="POST" action={`/payroll/${data.Run.ID}/paid`} className="flex flex-wrap items-center gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><DateField name="paid_on" ariaLabel={t(lang, "pay.paidOn")} defaultValue={data.Run.TodayISO} className="w-36" /><Button type="submit" size="default">{t(lang, "pay.markPaid")}</Button></form>}
        {data.Run.Status === "paid" && data.Run.PaidOn && <span className="text-sm text-muted-foreground">{t(lang, "pay.paidOnLabel")}: {data.Run.PaidOn}</span>}
        {/* A payout marked by mistake, or on the wrong day, goes back to a
            draft with a reason; a payout in a closed month stays. */}
        {data.Run.Status === "paid" && <Disclosure className="text-sm"><DisclosureTrigger className="cursor-pointer text-muted-foreground">{t(lang, "pay.unpaid")}</DisclosureTrigger><form method="POST" action={`/payroll/${data.Run.ID}/unpaid`} className="mt-2 flex flex-wrap items-center gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Input name="reason" required maxLength={200} placeholder={t(lang, "inv.reverseReasonPh")} aria-label={t(lang, "inv.reverseReasonPh")} className="h-8 min-w-48" /><Button type="submit" size="default" variant="outline">{t(lang, "pay.unpaid")}</Button></form></Disclosure>}
        {/* After a timesheet edit the draft would otherwise pay the old
            hours, and a percent bonus would stay worked out from them. */}
        {data.CanManage && data.Run.Status === "draft" && !data.RecalcPreview && <Button asChild size="sm" variant="outline" title={t(lang, "pay.recalculateHint")}><a href={`/payroll/${data.Run.ID}?preview=recalculate#recalc-preview`}>{t(lang, "pay.recalculate")}</a></Button>}
        <Button type="button" variant="outline" size="sm" data-print><Printer aria-hidden="true" />{t(lang, "inv.print")}</Button>
        <Button asChild variant="outline" size="sm"><a href={`/payroll/${data.Run.ID}/export.csv`} download><Download aria-hidden="true" />{t(lang, "pay.exportCSV")}</a></Button>
        <Button asChild variant="outline" size="sm"><a href={`/payroll/${data.Run.ID}/export.csv?by=day`} download><Download aria-hidden="true" />{t(lang, "pay.exportDays")}</a></Button>
        <Button asChild variant="outline" size="sm"><a href={`/payroll/${data.Run.ID}/export.csv?format=excel`} download><Download aria-hidden="true" />{t(lang, "rep.csvExcel")}</a></Button>
        {!data.CanManage ? null : data.Run.Status === "paid"
          ? <p className="ms-auto max-w-sm text-xs text-muted-foreground">{t(lang, "pay.deleteLocked")}</p>
          : <form method="POST" action={`/payroll/${data.Run.ID}/delete`} className="ms-auto" data-confirm={t(lang, "pay.confirmDelete", data.Run.Number)}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" variant="destructive" size="sm" aria-label={t(lang, "pay.delete")}><Trash2 aria-hidden="true" />{t(lang, "pay.delete")}</Button></form>}
      </div>
    </div>

    <Card className="print:border-0 print:shadow-none"><CardContent className="space-y-5 p-5 sm:p-7">
      <header><h1 className="type-page">{t(lang, "pay.run")} <span className="font-mono">{data.Run.Number}</span></h1><p className="mt-1 font-mono text-sm text-muted-foreground">{data.Run.PeriodLabel}</p>{data.Run.WeeksLabel && <p className="mt-1 text-sm text-muted-foreground">{t(lang, "pay.weeksOf", data.Run.WeeksLabel)}</p>}</header>
      <div className="grid gap-3 sm:hidden print:hidden">{data.Run.Lines.map((line, index) => <article key={`${line.Label}:${index}`} className={`grid gap-3 border-b pb-3 last:border-0 last:pb-0${line.Under ? " ps-4" : ""}`}><h2 className={`break-words ${line.Under ? "text-muted-foreground" : "type-section"}`}>{line.Label}</h2>{line.Projects && line.Projects.length > 0 && <PayrollProjects lang={lang} projects={line.Projects} />}{line.Days && line.Days.length > 0 && <PayrollDays lang={lang} days={line.Days} />}<dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm"><div><dt className="text-xs text-muted-foreground">{t(lang, "inv.hours")}</dt><dd className="font-mono tabular-nums">{line.Hours}</dd></div><div><dt className="text-xs text-muted-foreground">{t(lang, "pay.payRate")}</dt><dd className="font-mono tabular-nums">{line.Rate}</dd></div><div><dt className="text-xs text-muted-foreground">{t(lang, "inv.amount")}</dt><dd className="font-mono type-section tabular-nums">{line.Amount}</dd></div></dl></article>)}<dl className="grid grid-cols-2 gap-x-4 border-t pt-3 text-sm font-semibold"><div><dt className="text-xs text-muted-foreground">{t(lang, "stats.total")}</dt><dd className="flex items-baseline justify-between gap-2 font-mono tabular-nums"><span className="font-sans text-xs text-muted-foreground">{t(lang, "inv.hours")}</span>{data.Run.Hours}</dd></div><div><dt className="text-xs text-muted-foreground">{t(lang, "stats.total")}</dt><dd className="flex items-baseline justify-between gap-2 font-mono tabular-nums"><span className="font-sans text-xs text-muted-foreground">{t(lang, "inv.amount")}</span>{data.Run.Total}</dd></div></dl></div>
      <div className="hidden overflow-x-auto sm:block print:block"><Table className="doc-table">
        <TableHeader><TableRow><TableHead>{t(lang, "pay.member")}</TableHead><TableHead className="text-right">{t(lang, "inv.hours")}</TableHead><TableHead className="text-right">{t(lang, "pay.payRate")}</TableHead><TableHead className="text-right">{t(lang, "inv.amount")}</TableHead></TableRow></TableHeader>
        <TableBody>{data.Run.Lines.map((line, index) => <TableRow key={`${line.Label}:${index}`}><TableCell className={line.Under ? "ps-6 text-muted-foreground" : undefined}>{line.Label}{line.Projects && line.Projects.length > 0 && <PayrollProjects lang={lang} projects={line.Projects} />}{line.Days && line.Days.length > 0 && <PayrollDays lang={lang} days={line.Days} />}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{line.Hours}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{line.Rate}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums"><span className="inline-flex items-center gap-2">{line.Amount}{data.CanManage && data.Run.Status === "draft" && line.Adjustment && line.ID ? <form method="POST" action={`/payroll/${data.Run.ID}/adjustments/${line.ID}/delete`} className="no-print inline"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" variant="ghost" size="icon" className="size-7 text-muted-foreground hover:text-destructive" aria-label={t(lang, "pay.adjDelete")}><Trash2 aria-hidden="true" className="size-3.5" /></Button></form> : null}</span></TableCell></TableRow>)}</TableBody>
        <tfoot><tr className="border-t font-semibold"><td className="p-2">{t(lang, "pdf.total")}</td><td className="whitespace-nowrap p-2 text-right font-mono">{data.Run.Hours}</td><td /><td className="whitespace-nowrap p-2 text-right font-mono">{data.Run.Total}</td></tr></tfoot>
      </Table></div>
      {data.Run.Notes && <p className="whitespace-pre-line text-sm">{data.Run.Notes}</p>}
      <p className="text-xs text-muted-foreground">{t(lang, "pay.footNote")}</p>
    </CardContent></Card>
    {data.CanManage && data.Run.Status === "draft" && members.length > 0 && <div className="no-print">
      <DisclosureSection id="payroll-adjustment" title={t(lang, "pay.adjTitle")} defaultOpen={false}>
        <form method="POST" action={`/payroll/${data.Run.ID}/adjustments`} className="grid gap-3 sm:grid-cols-2 lg:grid-cols-[11rem_1fr_9rem_9rem_auto] lg:items-end">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <input type="hidden" name="user_id" value={adjUser} />
          <input type="hidden" name="unit" value={adjUnit} />
          <div className="space-y-1.5">
            <Label htmlFor="adj-user">{t(lang, "pay.adjMember")}</Label>
            <Select value={adjUser} onValueChange={setAdjUser}><SelectTrigger id="adj-user" className="w-full"><SelectValue /></SelectTrigger><SelectContent>{members.map(m => <SelectItem key={m.ID} value={String(m.ID)}>{m.Name}</SelectItem>)}</SelectContent></Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="adj-label">{t(lang, "pay.adjLabel")}</Label>
            <Input id="adj-label" name="label" required maxLength={160} placeholder={t(lang, "pay.adjLabelPh")} style={{ fontSize: 16 }} />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="adj-unit">{t(lang, "pay.adjUnit")}</Label>
            <Select value={adjUnit} onValueChange={value => setAdjUnit(value === "percent" ? "percent" : "amount")}><SelectTrigger id="adj-unit" className="w-full"><SelectValue /></SelectTrigger><SelectContent><SelectItem value="amount">{t(lang, "pay.adjUnitAmount")}</SelectItem><SelectItem value="percent">{t(lang, "pay.adjUnitPercent")}</SelectItem></SelectContent></Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="adj-amount">{adjUnit === "percent" ? "%" : t(lang, "pay.adjAmount")}</Label>
            <Input id="adj-amount" name="amount" required inputMode="decimal" placeholder={adjUnit === "percent" ? "6 или -13" : t(lang, "pay.adjAmountPh")} style={{ fontSize: 16 }} />
          </div>
          <Button type="submit" variant="outline"><Plus aria-hidden="true" />{t(lang, "pay.adjAdd")}</Button>
        </form>
      </DisclosureSection>
    </div>}
  </main>
}

// PayrollDays is the day-by-day hours behind one line, closed until someone asks for them (FIN-18).
function PayrollDays({ lang, days }: { lang: string; days: Array<{ Day: string; Hours: string }> }) {
  return <Disclosure className="mt-1 text-xs font-normal text-muted-foreground"><DisclosureTrigger className="cursor-pointer">{t(lang, "pay.byDay")}</DisclosureTrigger><ul className="mt-1 grid gap-0.5">{days.map(day => <li key={day.Day} className="flex justify-between gap-3"><span>{day.Day}</span><span className="font-mono tabular-nums">{day.Hours}</span></li>)}</ul></Disclosure>
}

function PayrollProjects({ lang, projects }: { lang: string; projects: Array<{ Project: string; Hours: string }> }) {
  return <Disclosure className="mt-1 text-xs font-normal text-muted-foreground"><DisclosureTrigger className="cursor-pointer">{t(lang, "pay.byProject")}</DisclosureTrigger><ul className="mt-1 grid gap-0.5">{projects.map(p => <li key={p.Project} className="flex justify-between gap-3"><span>{p.Project}</span><span className="font-mono tabular-nums">{p.Hours}</span></li>)}</ul></Disclosure>
}

// RecalcPreview is what "Recalculate" would change, per person, before any of
// it is written. Applying sends the fingerprint of every person's new amount;
// if anyone's moved in between, the server refuses and shows a fresh preview.
function RecalcPreview({ lang, runID, csrfToken, preview }: { lang: string; runID: number; csrfToken: string; preview: PayrollRecalcPreview }) {
  const people = preview.People ?? []
  return <Card id="recalc-preview" className="no-print scroll-mt-20">
    <CardHeader><CardTitle>{t(lang, "pay.recalcPreviewTitle")}</CardTitle></CardHeader>
    <CardContent className="space-y-4 text-sm">
      {!preview.Changed && <p>{t(lang, "pay.recalcNoChange")}</p>}
      {people.length > 0 && <div className="overflow-x-auto"><Table>
        <TableHeader><TableRow><TableHead>{t(lang, "pay.member")}</TableHead><TableHead className="text-right">{t(lang, "pay.recalcNow")}</TableHead><TableHead className="text-right">{t(lang, "pay.recalcThen")}</TableHead><TableHead className="text-right">{t(lang, "pay.recalcDelta")}</TableHead></TableRow></TableHeader>
        <TableBody>
          {people.map(p => <TableRow key={p.UserID} className={p.Changed ? "type-section" : "text-muted-foreground"}>
            <TableCell>{p.Name}{p.HoursChanged && <span className="block text-xs font-normal text-muted-foreground">{t(lang, "pay.recalcHours", p.HoursBefore, p.HoursAfter)}</span>}</TableCell>
            <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{p.Before}</TableCell>
            <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{p.After}</TableCell>
            <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{p.Changed ? p.Delta : ""}</TableCell>
          </TableRow>)}
          <TableRow className="border-t font-semibold"><TableCell>{t(lang, "pdf.total")}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{preview.Before}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{preview.After}</TableCell><TableCell /></TableRow>
        </TableBody>
      </Table></div>}
      {(preview.NoEarnings?.length ?? 0) > 0 && <p role="status" className="rounded-xl border border-warning/40 bg-warning/5 p-3">{t(lang, "pay.recalcNoEarnings", (preview.NoEarnings ?? []).join(", "))}</p>}
      {(preview.NotInRun?.length ?? 0) > 0 && <p role="status" className="rounded-xl border border-border p-3 text-muted-foreground">{t(lang, "pay.recalcNotInRun", (preview.NotInRun ?? []).join(", "))}</p>}
      <div className="flex flex-wrap items-center gap-2">
        {preview.Changed && <form method="POST" action={`/payroll/${runID}/recalculate`}><input type="hidden" name="csrf_token" value={csrfToken} /><input type="hidden" name="expect" value={preview.Expect} /><Button type="submit" size="sm">{t(lang, "pay.recalcApply")}</Button></form>}
        <Button asChild size="sm" variant="ghost"><a href={`/payroll/${runID}`}>{preview.Changed ? t(lang, "pay.recalcCancel") : t(lang, "pay.recalcClose")}</a></Button>
      </div>
    </CardContent>
  </Card>
}

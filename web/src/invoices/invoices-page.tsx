import { Flash } from "@/components/flash"
import { openDisclosure } from "@/components/ui/disclosure"
import { Disclosure, DisclosureTrigger } from "@/components/ui/disclosure"
import * as React from "react"
import { AlertTriangle, ChevronDown, Download, Link as LinkIcon, Mail, Plus, Printer, RefreshCw, Send, Trash2 } from "lucide-react"
import { EmptyState } from "@/components/empty-state"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Textarea } from "@/components/ui/textarea"
import { DisclosureSection } from "@/components/disclosure-section"
import { formatMoney } from "@/lib/money"
import { translate as t } from "@/i18n"
import type { InvoiceDetailData, InvoicesData } from "@/dashboard/types"
import { DateField } from "@/components/date-field"
import { requestConfirmation } from "@/components/confirmation-dialog"
import { filterInvoices } from "./invoice-filter"
import { AccountantExport } from "./accountant-export"
import { ClientLink } from "./client-link"
import { ReconcileCard } from "./reconcile-card"
import { PaymentBatches } from "./payment-batches"
import { ExchangePackageCard } from "./exchange-package-card"

function InvoiceStatus({ lang, status }: { lang: string; status: string }) {
  // The badge variant stays neutral on purpose: `variant` paints a utility
  // background that outranks the role styles in ui.css, and a paid invoice
  // measured as a near-black pill because of exactly that. The word stays,
  // the colour comes from .doc-status.
  return <Badge variant="secondary" className={`doc-status is-${status}`}>{t(lang, `status.${status}`)}</Badge>
}

function InvoiceFlash({ data }: { data: { Flash: string; FlashOK: boolean } }) {
  return <Flash message={data.Flash} ok={data.FlashOK} />
}

type ClientFields = { name: string; email: string; details: string }
type InvoicePreview = { hours: string; amount: string; lines: number }

export function InvoicesPage({ data }: { data: InvoicesData }) {
  const [project, setProject] = React.useState(data.Projects.find(item => item.Selected)?.ID.toString() ?? "__all__")
  const [client, setClient] = React.useState<ClientFields>({ name: data.Prefill.ClientName, email: data.Prefill.ClientEmail, details: data.Prefill.ClientDetails })
  // Договор не поле формы: он приходит с карточки клиента и уходит в черновик
  // скрытым полем, чтобы у документа было основание, которое назовёт юрист.
  const [contract, setContract] = React.useState(data.Prefill.Contract ?? "")
  // Юрлицо клиента: у группы один договор и три компании, и счёт выставляется
  // одной из них — её имя и реквизиты печатаются как заказчик, её ряд нумерует
  // документ (FIN-36).
  const [entity, setEntity] = React.useState("")
  const entities = (data.Projects.find(item => String(item.ID) === project)?.Entities) ?? []
  const [period, setPeriod] = React.useState({ start: data.DefStart, end: data.DefEnd })
  const [preview, setPreview] = React.useState<InvoicePreview | null>(null)
  const [previewing, setPreviewing] = React.useState(false)
  // Период предзаполняется только не тронутым руками: если человек вписал
  // свой период, выбор проекта его не переписывает.
  const periodTouched = React.useRef({ start: false, end: false })
  // Номер предзаполнения вместо ключа-от-даты: поле пересоздаётся только
  // в момент предзаполнения, а не на каждый валидный ввод (фокус бы терялся).
  const [prefillNo, setPrefillNo] = React.useState(0)
  const autoFilled = React.useRef<Record<keyof ClientFields, boolean>>({ name: false, email: false, details: false })
  const lang = data.Lang

  React.useEffect(() => {
    if (!period.start || !period.end) {
      setPreview(null)
      setPreviewing(false)
      return
    }
    const controller = new AbortController()
    setPreview(null)
    setPreviewing(true)
    const timer = window.setTimeout(async () => {
      try {
        const query = new URLSearchParams({ start: period.start, end: period.end, project_id: project === "__all__" ? "" : project })
        const response = await fetch(`/invoices/preview?${query}`, { credentials: "same-origin", signal: controller.signal })
        if (!response.ok) return
        setPreview(await response.json() as InvoicePreview)
      } catch {
        // The form still submits and the server remains the authority.
      } finally {
        if (!controller.signal.aborted) setPreviewing(false)
      }
    }, 250)
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [project, period.start, period.end])

  function setProjectAndPrefill(value: string) {
    setProject(value)
    const selected = data.Projects.find(item => String(item.ID) === value)
    if (!selected) return
    setContract(selected.Contract ?? "")
    setEntity("")
    // Ревизия ЦА (UX-47): при выборе проекта период должен подставляться сам,
    // вот от этого момента идёт невыставленное время, — как клиент и реквизиты.
    if (value === "__all__" && !periodTouched.current.start) setPeriod(previous => ({ ...previous, start: data.DefStart }))
    const since = data.Unbilled.find(item => String(item.ProjectID) === value)?.SinceISO
    if (since && !periodTouched.current.start) setPeriod(previous => ({ ...previous, start: since }))
    // Клиент считает период по своим книгам: с 25-го по 24-е, а не по календарю.
    // Тогда форма предлагает тот период, который у него закрылся, — обе даты,
    // потому что конец периода клиента не «сегодня».
    if (selected.BillingDay && selected.BillingDay > 1 && selected.PeriodStart && selected.PeriodEnd) {
      setPeriod(previous => ({
        start: periodTouched.current.start ? previous.start : selected.PeriodStart!,
        end: periodTouched.current.end ? previous.end : selected.PeriodEnd!,
      }))
    }
    const periodPrefilled = Boolean(selected.BillingDay && selected.BillingDay > 1 && selected.PeriodStart)
    if ((!periodTouched.current.start && (value === "__all__" || since)) || periodPrefilled) setPrefillNo(no => no + 1)
    setClient(previous => {
      const next = { ...previous }
      const values: ClientFields = { name: selected.ClientName, email: selected.ClientEmail, details: selected.ClientDetails }
      for (const field of Object.keys(values) as Array<keyof ClientFields>) {
        if (!next[field] || autoFilled.current[field]) {
          next[field] = values[field]
          autoFilled.current[field] = Boolean(values[field])
        }
      }
      return next
    })
  }

  function editClientField(field: keyof ClientFields, value: string) {
    autoFilled.current[field] = false
    setClient(previous => ({ ...previous, [field]: value }))
  }

  // Money is priced from rounded time. Say the rule once, quietly, instead of
  // letting a person wonder why the amount does not match the hours.
  const rounding = (() => {
    if (!data.Billable) return null
    if (!data.RoundMinutes) return t(lang, "inv.roundHint", t(lang, "inv.roundNone"))
    const [up, down] = data.RoundMode === "up" ? [true, false] : data.RoundMode === "down" ? [false, true] : [false, false]
    const rule = t(lang, up ? "inv.roundUp" : down ? "inv.roundDown" : "inv.roundNearest", data.RoundMinutes)
    return t(lang, "inv.roundHint", rule)
  })()

  // The list filters on what the page already has: no second request for a small list.
  const [statusFilter, setStatusFilter] = React.useState("all")
  const [issuedFrom, setIssuedFrom] = React.useState("")
  const [issuedTo, setIssuedTo] = React.useState("")
  const [unpaidOnly, setUnpaidOnly] = React.useState(false)
  const filtered = statusFilter !== "all" || Boolean(issuedFrom) || Boolean(issuedTo) || unpaidOnly
  const visible = filterInvoices(data.Items, { status: statusFilter, issuedFrom, issuedTo, unpaidOnly })
  // The footer is part of the table: it names what the rows above it still owe.
  // Unfiltered it is the server's own figure; filtered, the rows decide, because
  // a total of every invoice under one visible row is a number nobody can check.
  const visibleOwed = (() => {
    const byCurrency = new Map<string, number>()
    for (const item of visible) {
      if (item.OutstandingCents > 0) byCurrency.set(item.Currency, (byCurrency.get(item.Currency) || 0) + item.OutstandingCents)
    }
    return [...byCurrency.entries()].map(([currency, cents]) => formatMoney(cents, currency, lang)).join(", ")
  })()
  const owed = filtered ? visibleOwed : data.Outstanding
  const hasOwed = filtered ? visibleOwed !== "" : data.HasOutstanding
  // A period with unapproved billable time asks the manager first (FIN-12). The
  // server checks again when the form posts, so this only decides whether to ask.
  const unapprovedChecked = React.useRef(false)
  // One check at a time: a second press while the first is still asking the server must not
  // start a second check and a second submit, which the first one's hours would then block.
  const checking = React.useRef(false)
  async function askAboutUnapprovedWeeks(event: React.FormEvent<HTMLFormElement>) {
    const form = event.currentTarget
    if (unapprovedChecked.current) {
      unapprovedChecked.current = false
      return
    }
    event.preventDefault()
    if (checking.current) return
    checking.current = true
    try {
      const fields = new FormData(form)
      const query = new URLSearchParams({ start: String(fields.get("start") ?? ""), end: String(fields.get("end") ?? ""), project_id: String(fields.get("project_id") ?? "") })
      // Any failure here falls through to the form: the server still makes the same check.
      let weeks: string[] = []
      try {
        const response = await fetch(`/invoices/unapproved?${query}`, { credentials: "same-origin" })
        if (response.ok) weeks = ((await response.json()) as { weeks: string[] }).weeks
      } catch {
        weeks = []
      }
      if (weeks.length > 0) {
        const confirmed = await requestConfirmation(t(lang, "inv.unapprovedBody", weeks.join(", ")), { title: t(lang, "inv.unapprovedTitle"), action: t(lang, "inv.unapprovedConfirm") })
        if (!confirmed) return
        const answer = document.createElement("input")
        answer.type = "hidden"
        answer.name = "confirm_unapproved"
        answer.value = "1"
        form.append(answer)
      }
      unapprovedChecked.current = true
    } finally {
      checking.current = false
    }
    form.requestSubmit()
  }
  const flash = <InvoiceFlash data={data} />
  return <main className="mx-auto w-full max-w-6xl space-y-5">
    <header className="flex flex-wrap items-end justify-between gap-3"><div><h1 className="type-page">{t(lang, "inv.title")}</h1></div>{data.CanManage && data.Items.length > 0 && <Button asChild size="sm" className="hidden sm:inline-flex"><a href="#new" onClick={() => openDisclosure("new")}><Plus aria-hidden="true" />{t(lang, "inv.generate")}</a></Button>}</header>
    {flash}
    <PaymentBatches data={data} />
    {data.RequisitesEmpty && <p role="note" className="rounded-md border border-border bg-muted/40 p-3 text-sm">{t(lang, "inv.requisitesEmpty")} <a href="/settings/money#requisites" className="underline underline-offset-4">{t(lang, "inv.requisitesFill")}</a></p>}

    {rounding && <p data-rounding className="text-xs text-muted-foreground">{rounding}</p>}

    {!data.Billable && <div role="alert" className="flex flex-col gap-3 rounded-xl border border-warning/40 bg-warning/5 p-4 text-sm sm:flex-row sm:items-center">
      <div className="flex min-w-0 flex-1 gap-3">
        <AlertTriangle aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-warning-ink" />
        <div className="min-w-0"><p className="font-medium">{t(lang, "inv.noRateTitle")}</p><p className="text-muted-foreground">{t(lang, "inv.noRateHint")}</p></div>
      </div>
      <Button asChild size="sm" className="shrink-0 self-start sm:self-auto"><a href={data.Projects.length ? "/projects" : "/projects/new"}>{data.Projects.length ? t(lang, "inv.noRateCta") : t(lang, "inv.createProject")}</a></Button>
    </div>}

    {!!data.Unbilled.length && <Card>
      <CardHeader><CardTitle className="text-base">{t(lang, "inv.unbilled")}</CardTitle><CardDescription>{t(lang, "inv.unbilledHint")}</CardDescription></CardHeader>
      <CardContent><ul className="divide-y">
        {data.Unbilled.map(item => <li key={item.ProjectID} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 py-2 first:pt-0 last:pb-0">
          <div className="grid min-w-0 flex-1 basis-40">
            <a href={`/projects/${item.Slug}`} className="min-w-0 truncate py-1 font-medium underline-offset-4 hover:underline">{item.ProjectName}</a>
            <span className="break-words font-mono tabular-nums">{item.Hours} {t(lang, "inv.hoursShort")} / {item.Amount}</span>
            <span className="text-xs text-muted-foreground">{t(lang, "inv.since")} {item.Since}</span>
          </div>
          {data.CanManage && <Button asChild size="sm" variant="outline" className="shrink-0"><a href={`/invoices?project=${item.ProjectID}&from=${item.SinceISO}#new`}>{t(lang, "inv.billNow")}</a></Button>}
        </li>)}
      </ul></CardContent>
    </Card>}

    {data.CanManage && !!data.Unassigned.length && <Disclosure className="group rounded-xl border bg-card">
      <DisclosureTrigger className="flex cursor-pointer items-start gap-3 p-4 text-sm marker:hidden">
        <AlertTriangle aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <span className="min-w-0 flex-1"><strong>{t(lang, "inv.unassignedTitle")}</strong><span className="mt-1 block text-muted-foreground">{t(lang, "inv.unassignedHint")}</span></span><ChevronDown aria-hidden="true" className="mt-0.5 size-4 shrink-0 transition-transform group-data-[state=open]:rotate-180" />
      </DisclosureTrigger>
      <div className="space-y-4 px-4 pb-4">
        {data.Unassigned.map(activity => <div key={activity.ID} className="min-w-0 border-t pt-3">
          <p className="type-subsection">{activity.Name} <span className="font-normal text-sm text-muted-foreground">{t(lang, "inv.assignCount", activity.Sessions)}</span></p>
          {activity.Billed ? <p className="mt-1 text-sm text-muted-foreground">{t(lang, "inv.assignLocked")}</p> : data.Billable ? <form method="POST" action="/invoices/assign" className="mt-2 flex flex-col items-start gap-3">
            <input type="hidden" name="csrf_token" value={data.CSRFToken} /><input type="hidden" name="activity_id" value={activity.ID} />
            <div className="w-full max-w-md space-y-2"><Label htmlFor={`assign-activity-${activity.ID}`}>{t(lang, "inv.assignProject")}</Label>
              <Select name="project_id" required><SelectTrigger id={`assign-activity-${activity.ID}`}><SelectValue placeholder={t(lang,"inv.assignChoose")}/></SelectTrigger><SelectContent>{data.Projects.filter(item=>item.Eligible).map(item=><SelectItem key={item.ID} value={String(item.ID)}>{item.Name}</SelectItem>)}</SelectContent></Select>
            </div>
            <label className="flex cursor-pointer items-start gap-2 text-sm"><Checkbox name="confirm_history" value="1" required className="mt-0.5" /><span>{t(lang, "inv.assignHistory")}</span></label>
            <Button type="submit" size="sm">{t(lang, "inv.assignAction")}</Button>
          </form> : <p className="mt-1 text-sm text-muted-foreground">{t(lang, "inv.noRateHint")} <a href="/projects/new" className="underline underline-offset-4">{t(lang, "projects.createNew")}</a></p>}
        </div>)}
      </div>
    </Disclosure>}



    {data.Items.length ? <div className="flex flex-wrap items-end gap-3">
      <div className="grid min-w-40 gap-2"><Label htmlFor="inv-filter-status">{t(lang, "inv.filterStatus")}</Label>
        <Select value={statusFilter} onValueChange={setStatusFilter}><SelectTrigger id="inv-filter-status" className="w-full"><SelectValue /></SelectTrigger><SelectContent>
          <SelectItem value="all">{t(lang, "inv.filterAll")}</SelectItem><SelectItem value="draft">{t(lang, "status.draft")}</SelectItem><SelectItem value="sent">{t(lang, "status.sent")}</SelectItem><SelectItem value="void">{t(lang, "status.void")}</SelectItem><SelectItem value="paid">{t(lang, "status.paid")}</SelectItem><SelectItem value="overdue">{t(lang, "inv.overdue")}</SelectItem>
        </SelectContent></Select></div>
      <div className="grid gap-2"><Label htmlFor="inv-filter-from">{t(lang, "inv.filterFrom")}</Label><DateField id="inv-filter-from" onValueChange={setIssuedFrom} buttonAriaLabel={`${t(lang, "date.choose")}: ${t(lang, "inv.filterFrom")}`} /></div>
      <div className="grid gap-2"><Label htmlFor="inv-filter-to">{t(lang, "inv.filterTo")}</Label><DateField id="inv-filter-to" onValueChange={setIssuedTo} buttonAriaLabel={`${t(lang, "date.choose")}: ${t(lang, "inv.filterTo")}`} /></div>
      <label className="flex cursor-pointer items-center gap-2 pb-2 text-sm"><Checkbox checked={unpaidOnly} onCheckedChange={value => setUnpaidOnly(value === true)} />{t(lang, "inv.filterUnpaid")}</label>
    </div> : null}
    {visible.length ? <Card><CardHeader><CardTitle>{t(lang, "inv.list")}</CardTitle></CardHeader><CardContent>
      <div className="grid gap-3 sm:hidden">{visible.map(item => <article key={item.ID} className="grid gap-2 border-b pb-3 last:border-0 last:pb-0"><div className="flex flex-wrap items-center justify-between gap-2"><a href={`/invoices/${item.ID}`} className="py-1 font-mono font-medium underline-offset-4 hover:underline">{item.Number}</a><InvoiceStatus lang={lang} status={item.Status} /></div><p className="font-medium">{item.Client}</p><p className="text-xs text-muted-foreground">{item.Period}</p>{item.IssuedLabel && <p className="text-xs text-muted-foreground">{t(lang, "inv.issuedOn")}: {item.IssuedLabel}</p>}{item.Partial && <p className="text-xs text-muted-foreground">{item.Partial}</p>}{item.Overdue && <p className="text-xs text-destructive">{t(lang, "inv.overdueOn", item.Due)}</p>}<dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm"><div><dt className="text-xs text-muted-foreground">{t(lang, "inv.hours")}</dt><dd className="font-mono tabular-nums">{item.Hours}</dd></div><div><dt className="text-xs text-muted-foreground">{t(lang, "inv.amount")}</dt><dd className="font-mono tabular-nums">{item.Total}</dd></div></dl></article>)}</div>{hasOwed ? <p className="flex items-baseline justify-between gap-2 border-t pt-3 text-sm font-semibold sm:hidden"><span className="text-xs text-muted-foreground">{t(lang, "inv.outstanding")}</span><span className="font-mono tabular-nums">{owed}</span></p> : null}
      <div className="hidden overflow-x-auto sm:block"><Table>
        <TableHeader><TableRow><TableHead>{t(lang, "inv.number")}</TableHead><TableHead>{t(lang, "inv.client")}</TableHead><TableHead>{t(lang, "inv.period")}</TableHead><TableHead>{t(lang, "inv.issued")}</TableHead><TableHead className="text-right">{t(lang, "inv.hours")}</TableHead><TableHead className="text-right">{t(lang, "inv.amount")}</TableHead><TableHead>{t(lang, "team.status")}</TableHead></TableRow></TableHeader>
        <TableBody>{visible.map(item => <TableRow key={item.ID}><TableCell><a href={`/invoices/${item.ID}`} className="whitespace-nowrap font-mono underline-offset-4 hover:underline">{item.Number}</a></TableCell><TableCell>{item.Client}</TableCell><TableCell className="whitespace-nowrap text-xs text-muted-foreground">{item.Period}</TableCell><TableCell className="whitespace-nowrap text-xs">{item.IssuedLabel || <span className="text-muted-foreground">{t(lang, "inv.draftNoDay")}</span>}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{item.Hours}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{item.Total}</TableCell><TableCell><InvoiceStatus lang={lang} status={item.Status} />{item.Overdue && <p className="mt-1 text-xs text-destructive">{t(lang, "inv.overdueOn", item.Due)}</p>}{item.Partial && <p className="mt-1 text-xs text-muted-foreground">{item.Partial}</p>}</TableCell></TableRow>)}</TableBody>
        {/* What the client still owes. Every row carried its own amount and
            nothing carried the sum, so "they say they paid 50 000" had no
            answer on this screen. Footer only when something is outstanding —
            a paid-up list does not need a reminder. */}
        {hasOwed ? <TableFooter><TableRow className="border-t font-semibold"><TableCell colSpan={6}>{t(lang, "inv.outstanding")}</TableCell><TableCell className="whitespace-nowrap font-mono tabular-nums text-right">{owed}</TableCell></TableRow></TableFooter> : null}
      </Table>
      </div>
    </CardContent></Card> : data.Items.length ? <p className="text-sm text-muted-foreground">{t(lang, "inv.filterEmpty")}</p> : <Card><CardContent className="p-5">
      <EmptyState title={t(lang, "inv.empty")} text={t(lang, "inv.emptyHint")} />
    </CardContent></Card>}
    {data.CanManage && <DisclosureSection id="new" title={t(lang, "inv.generate")} description={t(lang, "inv.newHint")} defaultOpen={!data.Items.length || project !== "__all__" || location.hash === "#new" || !data.FlashOK && Boolean(data.Flash)}>
      <form method="POST" action="/invoices" className="grid gap-4 sm:grid-cols-2" onSubmit={askAboutUnapprovedWeeks}>
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <input type="hidden" name="project_id" value={project === "__all__" ? "" : project} />
        <input type="hidden" name="contract" value={contract} />
        <input type="hidden" name="client_entity_id" value={entity} />
        <div className="space-y-2 sm:col-span-2"><Label htmlFor="inv-project">{t(lang, "dash.projectLabel")}</Label>
          <Select value={project} onValueChange={setProjectAndPrefill}><SelectTrigger id="inv-project" className="w-full"><SelectValue /></SelectTrigger><SelectContent>
            <SelectItem value="__all__">{t(lang, "stats.all")}</SelectItem>{data.Projects.map(option => <SelectItem key={option.ID} value={String(option.ID)}>{option.Name}{option.Rate ? ` — ${option.Rate}/${t(lang, "inv.hourShort")}` : ""}</SelectItem>)}
          </SelectContent></Select><p className="text-xs text-muted-foreground">{(() => { const sel = data.Projects.find(item => String(item.ID) === project); if (sel?.Rate) return t(lang, "inv.rateFrom", sel.Name, sel.Rate); return t(lang, "inv.projectHint") })()}</p>
        </div>
        <div className="space-y-2 sm:col-span-2"><Label htmlFor="inv-client">{t(lang, "inv.client")}</Label><Input id="inv-client" type="text" name="client" required placeholder={t(lang, "ph.client")} value={client.name} onChange={event => editClientField("name", event.target.value)} /></div>
        {entities.length > 0 && <div className="space-y-2 sm:col-span-2"><Label htmlFor="inv-entity">{t(lang, "inv.clientEntity")}</Label>
          <Select value={entity || "__none__"} onValueChange={value => {
            const chosen = value === "__none__" ? undefined : entities.find(item => String(item.ID) === value)
            setEntity(chosen ? String(chosen.ID) : "")
            // Реквизиты и договор компании заменяют карточку: счёт выставляется
            // ей, и юрист заказчика сверяет их с её договором.
            if (chosen) {
              setClient(previous => ({ ...previous, name: chosen.Name, details: chosen.Details || previous.details }))
              if (chosen.Contract) setContract(chosen.Contract)
            }
          }}>
            <SelectTrigger id="inv-entity" className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="__none__">{t(lang, "inv.clientEntityNone")}</SelectItem>
              {entities.map(item => <SelectItem key={item.ID} value={String(item.ID)}>{item.Name}</SelectItem>)}
            </SelectContent>
          </Select>
          <p className="text-xs text-muted-foreground">{t(lang, "inv.clientEntityHint")}</p>
        </div>}

        <div className="space-y-2"><Label htmlFor="inv-start">{t(lang, "inv.from")}</Label><DateField id="inv-start" name="start" required defaultValue={period.start} key={`period-start-${prefillNo}`} onValueChange={iso => { periodTouched.current.start = true; setPeriod(previous => ({ ...previous, start: iso })) }} buttonAriaLabel={t(lang, "inv.chooseStart")} /></div>
        <div className="space-y-2"><Label htmlFor="inv-end">{t(lang, "inv.to")}</Label><DateField id="inv-end" name="end" required defaultValue={period.end} key={`period-end-${prefillNo}`} onValueChange={iso => { periodTouched.current.end = true; setPeriod(previous => ({ ...previous, end: iso })) }} buttonAriaLabel={t(lang, "inv.chooseEnd")} /></div>
        {/* Даты у клиента не «с начала месяца по сегодня»: говорим, чьё это
            правило, иначе подставленный конец периода выглядит случайным. */}
        {(() => {
          const selected = data.Projects.find(item => String(item.ID) === project)
          // A project with no client card bills the calendar month: it has no
          // period of its own, and «с 0-го числа» was the card's zero leaking out.
          if (!selected?.BillingLabel || (selected.BillingDay ?? 0) < 1) return null
          if (selected.BillingDay === 1 && (selected.BillingEndDay ?? 31) >= 31) return null
          return <p className="text-xs text-muted-foreground sm:col-span-2">{t(lang, "inv.clientPeriod", selected.BillingLabel)}</p>
        })()}
        <div className="sm:col-span-2" aria-live="polite">
          {previewing
            ? <p className="text-xs text-muted-foreground">{t(lang, "inv.previewLoading")}</p>
            : preview && (preview.lines > 0
              ? <div data-invoice-preview className="flex flex-wrap items-baseline justify-between gap-2 rounded-xl border bg-muted/40 px-3 py-2 text-sm"><span className="font-medium">{t(lang, "inv.previewTitle")}</span><span className="font-mono tabular-nums">{preview.hours} / {preview.amount}</span></div>
              : <p className="text-xs text-muted-foreground">{t(lang, "inv.previewEmpty")}</p>)}
          {!previewing && preview && <p className="mt-1 text-xs text-muted-foreground">{t(lang, "inv.previewHint")}</p>}
        </div>
        <Disclosure open={Boolean(client.email || client.details)} className="sm:col-span-2">
          <DisclosureTrigger className="inline-flex cursor-pointer items-center gap-1 text-sm text-muted-foreground">{t(lang, "inv.optionalFields")}<ChevronDown aria-hidden="true" className="size-4" /></DisclosureTrigger>
          <div className="mt-3 grid gap-4 sm:grid-cols-2">
        <div className="space-y-2"><Label htmlFor="inv-email">{t(lang, "inv.clientEmail")} <span className="text-muted-foreground">({t(lang, "projects.optional")})</span></Label><Input id="inv-email" type="email" name="client_email" autoComplete="off" placeholder="buh@romashka.ru" value={client.email} onChange={event => editClientField("email", event.target.value)} /></div>
        <div className="space-y-2 sm:col-span-2"><Label htmlFor="inv-client-details">{t(lang, "inv.clientDetails")} <span className="text-muted-foreground">({t(lang, "projects.optional")})</span></Label><Textarea id="inv-client-details" name="client_details" rows={3} maxLength={2000} placeholder={t(lang, "inv.clientDetailsPh")} value={client.details} onChange={event => editClientField("details", event.target.value)} /></div>
        {data.Projects.find(item => String(item.ID) === project)?.HasClientCard && <label className="flex cursor-pointer items-start gap-2 text-sm sm:col-span-2"><Checkbox name="update_client_card" value="1" className="mt-0.5" /><span>{t(lang, "inv.updateClientCard")}<span className="mt-1 block text-xs text-muted-foreground">{t(lang, "inv.updateClientCardHint")}</span></span></label>}
        <label className="flex cursor-pointer items-start gap-2 text-sm sm:col-span-2"><Checkbox name="by_person" value="1" className="mt-0.5" /><span>{t(lang, "inv.byPerson")}<span className="mt-1 block text-xs text-muted-foreground">{t(lang, "inv.byPersonHint")}</span></span></label>
        {/* The payment term is set with the document, not after it: a sent
            invoice keeps its look, so a term added later never reaches the
            client's copy and the «просрочен» filter has nothing to match. */}
        <div className="space-y-2 sm:col-span-2"><Label htmlFor="inv-due">{t(lang, "inv.due")} <span className="text-muted-foreground">({t(lang, "projects.optional")})</span></Label><DateField id="inv-due" name="due" buttonAriaLabel={`${t(lang, "date.choose")}: ${t(lang, "inv.due")}`} /><p className="text-xs text-muted-foreground">{t(lang, "inv.dueHint")}</p></div>
        <div className="space-y-2 sm:col-span-2"><Label htmlFor="inv-notes">{t(lang, "stats.note")}</Label><Input id="inv-notes" type="text" name="notes" placeholder={t(lang, "inv.notesPh")} /></div>
          </div>
        </Disclosure>
        <div className="sm:col-span-2"><Button type="submit"><Plus aria-hidden="true" />{t(lang, "inv.create")}</Button></div>
      </form>
      <p className="mt-3 text-xs text-muted-foreground">{t(lang, "inv.rateHint")}</p>
    </DisclosureSection>}
    <AccountantExport lang={lang} clients={Array.from(new Set(data.Items.map(item => item.Client).filter(Boolean)))} />
    <ReconcileCard lang={lang} reconcile={data.Reconcile} />
  </main>
}

function InvoiceActions({ data }: { data: InvoiceDetailData }) {
  const { Inv: inv } = data
  const lang = data.Lang
  return <div className="no-print space-y-3">
    <div className="flex flex-wrap items-center gap-2 text-sm"><a href="/invoices" className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">{t(lang, "inv.title")}</a><span aria-hidden="true" className="text-muted-foreground">/</span><span className="font-mono">{inv.Number}</span><InvoiceStatus lang={lang} status={inv.Status} /></div>
    <div className="flex flex-wrap items-center gap-2">
      {data.CanManage && inv.Status === "draft" && <form method="POST" action={`/invoices/${inv.ID}/status`}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><input type="hidden" name="status" value="sent" /><Button type="submit" size="sm"><Send aria-hidden="true" />{t(lang, "inv.markSent")}</Button></form>}
      {data.CanManage && inv.Status !== "paid" && <form method="POST" action={`/invoices/${inv.ID}/paid`}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" size="sm" variant={inv.Status === "sent" ? "default" : "ghost"}>{t(lang, "inv.markPaid")}</Button></form>}
      <Button asChild size="sm" variant="ghost"><a href={`/invoices/${inv.ID}/pdf`}><Download aria-hidden="true" />PDF</a></Button>
      <Button asChild size="sm" variant="ghost"><a href={`/invoices/${inv.ID}/act`}>{t(lang, "act.title")}</a></Button>
      <Button asChild size="sm" variant="ghost"><a href={`/invoices/${inv.ID}/sessions.csv`}><Download aria-hidden="true" />{t(lang, "inv.sessionsCSV")}</a></Button>
      <Button type="button" size="sm" variant="ghost" data-print><Printer aria-hidden="true" />{t(lang, "inv.print")}</Button>
      {!data.CanManage ? null : inv.PaymentURL ? <Button asChild size="sm" variant="ghost"><a href={inv.PaymentURL} target="_blank" rel="noopener"><LinkIcon aria-hidden="true" />{t(lang, "inv.payOnline")}</a></Button> : data.StripeReady ? <form method="POST" action={`/invoices/${inv.ID}/pay`}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><input type="hidden" name="mode" value="stripe" /><Button type="submit" size="sm" variant="ghost"><LinkIcon aria-hidden="true" />{t(lang, "inv.payLink")}</Button></form> : inv.Status !== "paid" && <span className="text-xs text-muted-foreground">{t(lang, "inv.noOnlineHint")}</span>}
      {inv.Status !== "draft" && <p className="ml-auto max-w-sm text-xs text-muted-foreground">{t(lang, "inv.deleteLocked")}</p>}
      {/* A sent invoice is not deleted: it is voided with a reason, keeps its
          number, and gives its hours back. Payments are reversed first. */}
      {data.CanManage && inv.Status === "sent" && !inv.PartialPaid && <Disclosure className="w-full sm:w-auto"><DisclosureTrigger className="cursor-pointer text-sm text-muted-foreground">{t(lang, "inv.void")}</DisclosureTrigger><form method="POST" action={`/invoices/${inv.ID}/void`} className="mt-2 flex flex-wrap items-center gap-2" data-confirm={t(lang, "inv.voidConfirm", inv.Number)}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Input name="reason" required maxLength={300} placeholder={t(lang, "inv.voidReasonPh")} aria-label={t(lang, "inv.voidReasonPh")} className="h-8 min-w-48" /><Button type="submit" size="sm" variant="outline" className="text-destructive">{t(lang, "inv.void")}</Button></form></Disclosure>}
      {data.CanManage && inv.Status === "draft" && <form method="POST" action={`/invoices/${inv.ID}/delete`} className="ml-auto" data-confirm={t(lang, "inv.confirmDelete", inv.Number)}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" size="icon" variant="ghost" className="text-destructive" aria-label={t(lang, "inv.delete")}><Trash2 aria-hidden="true" /></Button></form>}
    </div>
    {data.CanManage && (inv.Status === "sent" || inv.Status === "paid") && <ClientLink invoiceID={inv.ID} csrfToken={data.CSRFToken} lang={lang} />}
  </div>
}

export function InvoiceDetailPage({ data }: { data: InvoiceDetailData }) {
  const { Inv: inv } = data
  const lang = data.Lang
  return <main className="mx-auto w-full max-w-6xl space-y-5">
    <InvoiceFlash data={data} />
    <InvoiceActions data={data} />

    {inv.Status === "void" && <p role="status" className="rounded-xl border border-destructive/40 p-3 text-sm">{t(lang, "inv.voidedBecause")}{inv.VoidReason ? `: ${inv.VoidReason}` : ""}</p>}
    <Card className="print:border-0"><CardContent className="space-y-5 p-5 sm:p-7">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>{inv.Logo && <img src={inv.Logo} alt="" width={192} height={48} className="mb-3 h-12 w-48 object-contain" />}<h1 className="type-page">{t(lang, "inv.invoice")} <span className="font-mono">{inv.Number}</span></h1><p className="mt-1 text-sm text-muted-foreground">{t(lang, "pdf.issued")} {inv.IssuedLabel}</p></div>
      </header>
      <dl className="grid gap-4 sm:grid-cols-2">
        <div><dt className="text-xs text-muted-foreground">{t(lang, "pdf.from")}</dt><dd className="font-medium">{data.Seller}</dd>{inv.SellerDetails && <dd className="mt-1 whitespace-pre-line text-sm">{inv.SellerDetails}</dd>}</div>
        <div><dt className="text-xs text-muted-foreground">{t(lang, "pdf.billedTo")}</dt><dd className="font-medium">{inv.ClientName}</dd>{inv.ClientDetails && <dd className="mt-1 whitespace-pre-line text-sm">{inv.ClientDetails}</dd>}</div>
        <div className="sm:col-span-2"><dt className="text-xs text-muted-foreground">{t(lang, "inv.period")}</dt><dd className="font-mono text-sm">{inv.PeriodLabel}</dd></div>
        {inv.DueLabel && <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.due")}</dt><dd className="font-mono text-sm">{inv.DueLabel}{inv.Overdue && <span className="ms-2 text-destructive">{t(lang, "inv.overdue")}</span>}</dd></div>}
      </dl>

      <InvoiceLineCards data={data} />
      <div className="hidden overflow-x-auto sm:block print:block"><Table className="doc-table">
        <TableHeader><TableRow><TableHead>{t(lang, "pdf.work")}</TableHead><TableHead className="text-right">{t(lang, "inv.hours")}</TableHead><TableHead className="text-right">{t(lang, "inv.rate")}</TableHead><TableHead className="text-right">{t(lang, "inv.amount")}</TableHead></TableRow></TableHeader>
        <TableBody>{inv.Lines.map((line, index) => <TableRow key={`${line.Label}:${index}`}><TableCell>{line.Label}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{line.Hours}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{line.Rate}</TableCell><TableCell className="whitespace-nowrap text-right font-mono tabular-nums"><span className="inline-flex items-center gap-2">{line.Amount}{data.CanManage && inv.Status === "draft" && line.Extra && line.ID ? <form method="POST" action={`/invoices/${inv.ID}/lines/${line.ID}/delete`} className="no-print inline"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" variant="ghost" size="icon" className="size-7 text-muted-foreground hover:text-destructive" aria-label={t(lang, "inv.lineDelete")}><Trash2 aria-hidden="true" className="size-3.5" /></Button></form> : null}</span></TableCell></TableRow>)}</TableBody>
        <TableFooter><TableRow className="border-t font-semibold"><TableCell className="p-2">{t(lang, "pdf.total")}</TableCell><TableCell className="whitespace-nowrap p-2 text-right font-mono">{inv.Hours}</TableCell><TableCell /><TableCell className="whitespace-nowrap p-2 text-right font-mono">{inv.Total}{inv.VATIncluded && <span className="block text-xs font-normal text-muted-foreground">{inv.VATIncluded}</span>}</TableCell></TableRow></TableFooter>
      </Table></div>
      {inv.VATNote && <p className="text-sm">{inv.VATNote}</p>}
      {/* Пакет часов: сколько из него списал этот документ и что осталось.
          Клиентский бухгалтер читает остаток здесь, а не в переписке (FIN-20). */}
      {inv.PackageDrawnLabel && <p className="text-sm">{t(lang, "inv.packageDrawn", inv.PackageDrawnLabel, inv.PackageLeftLabel)}</p>}
      {inv.Receipt && <p className="text-sm"><span className="text-muted-foreground">{t(lang, "inv.receipt")}:</span> <span className="break-all">{inv.Receipt}</span></p>}
      {inv.PaymentURL && <p className="text-sm"><span className="text-muted-foreground">{t(lang, "inv.payOnline")}:</span> <a href={inv.PaymentURL} className="break-all underline-offset-4 hover:underline">{inv.PaymentURL}</a></p>}
      {inv.Notes && <p className="whitespace-pre-line text-sm">{inv.Notes}</p>}
      <p className="text-xs text-muted-foreground">{t(lang, "inv.footNote")}</p>
    </CardContent></Card>

    <ExchangePackageCard lang={lang} invoiceID={inv.ID} status={inv.Status} />
    <Card className="no-print"><CardHeader><CardTitle className="text-base">{t(lang, "inv.payments")}</CardTitle></CardHeader><CardContent className="space-y-4">
      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.paidSoFar")}</dt><dd className="font-mono tabular-nums">{inv.PaidLabel}</dd></div>
        <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.remaining")}</dt><dd className="font-mono tabular-nums">{inv.RemainingLabel}</dd></div>
      </dl>
      {inv.Payments.length ? <ul className="divide-y">{inv.Payments.map((payment, index) => <li key={index} className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-2 text-sm">
        <span className="font-mono">{payment.Date}</span>
        <span className="min-w-0 flex-1 text-xs text-muted-foreground [overflow-wrap:anywhere]">{payment.Note || payment.Source}</span>
        <span className="font-mono tabular-nums">{payment.Amount}</span>
        {/* A storno is a new entry, not a deletion: the mistake stays in the journal. */}
        {payment.CanReverse && <Disclosure className="w-full text-end"><DisclosureTrigger className="cursor-pointer text-xs text-muted-foreground">{t(lang, "inv.reverse")}</DisclosureTrigger><form method="POST" action={`/invoices/${inv.ID}/payments/${payment.ID}/reverse`} className="mt-2 flex items-center justify-end gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Input name="note" required maxLength={200} placeholder={t(lang, "inv.reverseReasonPh")} aria-label={t(lang, "inv.reverseReasonPh")} className="h-8 max-w-56" /><Button type="submit" size="sm" variant="outline">{t(lang, "inv.reverse")}</Button></form></Disclosure>}
      </li>)}</ul> : null}
      {inv.Remaining && <form method="POST" action={`/invoices/${inv.ID}/payments`} className="grid gap-3 border-t pt-4 sm:grid-cols-[1fr_1fr_2fr_auto] sm:items-end">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="space-y-2"><Label htmlFor="pay-amount">{t(lang, "inv.payAmount")}</Label><Input id="pay-amount" type="text" inputMode="decimal" name="amount" required placeholder="0" /></div>
        <div className="space-y-2"><Label htmlFor="pay-date">{t(lang, "inv.payDate")}</Label><DateField id="pay-date" name="paid_on" required defaultValue={inv.TodayISO} /></div>
        <div className="space-y-2"><Label htmlFor="pay-note">{t(lang, "inv.payNote")}</Label><Input id="pay-note" type="text" name="note" maxLength={200} /></div>
        <Button type="submit" size="sm">{t(lang, "inv.recordPayment")}</Button>
      </form>}
      <p className="text-xs text-muted-foreground">{t(lang, "inv.paymentsHint")}</p>
    </CardContent></Card>
    {data.CanManage && <Card className="no-print"><CardHeader><CardTitle className="text-base">{t(lang, "inv.send")}</CardTitle></CardHeader><CardContent className="space-y-5">
      {data.MailReady && (inv.Status === "sent" || inv.Status === "paid") && <form method="POST" action={`/invoices/${inv.ID}/resend`} className="flex flex-wrap gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Label className="sr-only" htmlFor="resend-to">{t(lang, "inv.clientEmail")}</Label><Input id="resend-to" type="email" name="to" required defaultValue={inv.ClientEmail} className="min-w-56 flex-1" /><Button type="submit" size="default" variant="outline"><Mail aria-hidden="true" />{t(lang, "inv.resend")}</Button><label className="flex w-full items-center gap-2 text-xs text-muted-foreground"><input type="checkbox" name="no_act" value="1" className="accent-primary" />{t(lang, "inv.sendNoAct")}</label></form>}
      <div>{data.MailReady ? inv.Status !== "draft" ? null : <><form method="POST" action={`/invoices/${inv.ID}/send`} className="flex flex-wrap gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Label className="sr-only" htmlFor="send-to">{t(lang, "inv.clientEmail")}</Label><Input id="send-to" type="email" name="to" required defaultValue={inv.ClientEmail} placeholder="buh@romashka.ru" className="min-w-56 flex-1" /><Button type="submit" size="default"><Mail aria-hidden="true" />{t(lang, "inv.send")}</Button><label className="flex w-full items-center gap-2 text-xs text-muted-foreground"><input type="checkbox" name="no_act" value="1" className="accent-primary" />{t(lang, "inv.sendNoAct")}</label></form><p className="mt-1 text-xs text-muted-foreground">{t(lang, "inv.sendHint")}</p></> : <><div className="flex flex-wrap gap-2"><Button asChild size="default" variant="ghost"><a href={`/invoices/${inv.ID}/letter.eml`}><Download aria-hidden="true" />{t(lang, "inv.letterFile")}</a></Button><Button asChild size="default" variant="ghost"><a href={data.MailtoURL}><Mail aria-hidden="true" />{t(lang, "inv.sendMailto")}</a></Button></div><p className="mt-1 text-xs text-muted-foreground">{t(lang, "inv.mailtoHint")}</p><p className="mt-1 text-xs text-muted-foreground">{t(lang, "inv.letterFileHint")}</p></>}</div>

      {inv.DriftMessage && <p role="status" className="rounded-xl border p-3 text-sm">{inv.DriftMessage}</p>}
      {inv.Status === "draft" && <Disclosure className="group border-t pt-4">
        <DisclosureTrigger className="inline-flex min-h-11 cursor-pointer items-center gap-1 font-medium sm:min-h-0">{t(lang, "inv.edit")}<ChevronDown aria-hidden="true" className="size-4 transition-transform group-data-[state=open]:rotate-180" /></DisclosureTrigger>
        <form method="POST" action={`/invoices/${inv.ID}/edit`} className="mt-3 grid gap-3 sm:grid-cols-2">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <div className="space-y-2"><Label htmlFor="edit-client">{t(lang, "inv.client")}</Label><Input id="edit-client" type="text" name="client" required defaultValue={inv.ClientName} /></div>
          <div className="space-y-2"><Label htmlFor="edit-email">{t(lang, "inv.clientEmail")}</Label><Input id="edit-email" type="email" name="client_email" defaultValue={inv.ClientEmail} /></div>
          <div className="space-y-2"><Label htmlFor="edit-due">{t(lang, "inv.due")}</Label><DateField id="edit-due" name="due" defaultValue={inv.DueISO} /><p className="text-xs text-muted-foreground">{t(lang, "inv.dueHint")}</p></div>
          <div className="space-y-2 sm:col-span-2"><Label htmlFor="edit-details">{t(lang, "inv.clientDetails")}</Label><Textarea id="edit-details" name="client_details" rows={3} maxLength={2000} defaultValue={inv.ClientDetails} /></div>
          <div className="space-y-2 sm:col-span-2"><Label htmlFor="edit-notes">{t(lang, "stats.note")}</Label><Input id="edit-notes" type="text" name="notes" defaultValue={inv.Notes} /></div>
          {/* The next invoice takes the client from the card, so a fix that
              should last goes there; the card serves every project of the
              client, hence a choice and not a side effect. */}
          {inv.HasClientCard && <label className="flex cursor-pointer items-start gap-2 text-sm sm:col-span-2"><Checkbox name="update_client_card" value="1" className="mt-0.5" /><span>{t(lang, "inv.updateClientCard")}<span className="mt-1 block text-xs text-muted-foreground">{t(lang, "inv.updateClientCardHint")}</span></span></label>}
          <div className="sm:col-span-2"><Button type="submit" size="sm">{t(lang, "inv.save")}</Button></div>
        </form>
        <form method="POST" action={`/invoices/${inv.ID}/lines`} className="mt-3 grid gap-3 border-t pt-3 sm:grid-cols-[1fr_10rem_auto] sm:items-end">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <div className="space-y-1.5"><Label htmlFor="line-label">{t(lang, "inv.lineLabel")}</Label><Input id="line-label" name="label" required maxLength={160} placeholder={t(lang, "inv.lineLabelPh")} style={{ fontSize: 16 }} /></div>
          <div className="space-y-1.5"><Label htmlFor="line-amount">{t(lang, "inv.lineAmount")}</Label><Input id="line-amount" name="amount" required inputMode="decimal" placeholder="5000 / -1500" style={{ fontSize: 16 }} /></div>
          <Button type="submit" size="sm" variant="outline">{t(lang, "inv.lineAdd")}</Button>
        </form>
        <form method="POST" action={`/invoices/${inv.ID}/rebuild`} data-confirm={t(lang, "inv.rebuildConfirm")} className="mt-3 flex flex-wrap items-center gap-2 border-t pt-3"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" size="sm" variant="ghost"><RefreshCw aria-hidden="true" />{t(lang, "inv.rebuild")}</Button><span className="text-xs text-muted-foreground">{t(lang, "inv.rebuildHint")}</span></form>
      </Disclosure>}

      <form method="POST" action={`/invoices/${inv.ID}/receipt`} className="grid gap-2 border-t pt-4">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} /><Label htmlFor="receipt">{t(lang, "inv.receipt")}</Label>
        <div className="flex gap-2"><Input id="receipt" type="text" name="receipt" defaultValue={inv.Receipt} maxLength={300} placeholder={t(lang, "inv.receiptPh")} className="min-w-0 flex-1" /><Button type="submit" size="default" variant="ghost">{t(lang, "inv.save")}</Button></div>
        <span className="text-xs text-muted-foreground">{t(lang, "inv.receiptHint")}</span>
      </form>
    </CardContent></Card>}
  </main>
}

export function InvoiceActPage({ data }: { data: InvoiceDetailData }) {
  const { Inv: invoice, Seller: seller, Lang: lang = "en" } = data
  // The act carries its own proof. A month of tracked time is many rows and a
  // column of dashes says less than none: the person column goes when every
  // name was left off the document (FIN-15).
  const sessions = invoice.Sessions ?? []
  const withPeople = invoice.SessionsWithPeople === true
  return <main className="mx-auto grid w-full max-w-4xl gap-4">
    <div className="no-print flex flex-wrap items-center gap-2"><a href={`/invoices/${invoice.ID}`} className="text-sm text-muted-foreground underline underline-offset-4">{t(lang, "inv.invoice")} {invoice.Number}</a><a href={`/invoices/${invoice.ID}/act.pdf`} className="ms-auto inline-flex items-center gap-2 rounded-md px-3 py-2 text-sm hover:bg-muted"><Download aria-hidden="true" />PDF</a><Button type="button" size="sm" variant="ghost" data-print><Printer aria-hidden="true" />{t(lang, "inv.print")}</Button></div>
    <Card className="print:border-0"><CardContent className="grid gap-4 p-6">
      {invoice.Logo && <img src={invoice.Logo} alt="" width={192} height={48} className="h-12 w-48 self-start object-contain" />}
      <h1 className="type-page">{t(lang, "act.heading")} <span className="font-mono">{invoice.Number}</span></h1>
      <p className="text-sm text-muted-foreground">{t(lang, "pdf.issued")} {invoice.IssuedLabel}, {t(lang, "inv.period")}: {invoice.PeriodLabel}{invoice.DueLabel && `, ${t(lang, "inv.due")}: ${invoice.DueLabel}`}</p>
      <dl className="grid gap-4 text-sm sm:grid-cols-2"><div><dt className="text-xs text-muted-foreground">{t(lang, "pdf.from")}</dt><dd className="font-medium">{seller}</dd>{invoice.SellerDetails && <dd className="mt-1 whitespace-pre-line">{invoice.SellerDetails}</dd>}</div><div><dt className="text-xs text-muted-foreground">{t(lang, "pdf.billedTo")}</dt><dd className="font-medium">{invoice.ClientName}</dd>{invoice.ClientDetails && <dd className="mt-1 whitespace-pre-line">{invoice.ClientDetails}</dd>}</div></dl>
      <InvoiceLineCards data={data} />
      <div className="hidden overflow-x-auto sm:block print:block"><Table className="doc-table"><TableHeader><TableRow><TableHead>{t(lang, "pdf.work")}</TableHead><TableHead className="text-right">{t(lang, "inv.hours")}</TableHead><TableHead className="text-right">{t(lang, "inv.rate")}</TableHead><TableHead className="text-right">{t(lang, "inv.amount")}</TableHead></TableRow></TableHeader><TableBody>{invoice.Lines.map((line, index) => <TableRow key={`${line.Label}-${index}`}><TableCell>{line.Label}</TableCell><TableCell className="whitespace-nowrap text-right font-mono">{line.Hours}</TableCell><TableCell className="whitespace-nowrap text-right font-mono">{line.Rate}</TableCell><TableCell className="whitespace-nowrap text-right font-mono">{line.Amount}</TableCell></TableRow>)}</TableBody><TableFooter><TableRow className="border-t font-semibold"><TableCell>{t(lang, "pdf.total")}</TableCell><TableCell className="text-right font-mono">{invoice.Hours}</TableCell><TableCell></TableCell><TableCell className="text-right font-mono">{invoice.Total}</TableCell></TableRow></TableFooter></Table></div>
      {invoice.VATNote && <p className="text-sm">{invoice.VATNote}</p>}{invoice.Receipt && <p className="break-all text-sm"><span className="text-muted-foreground">{t(lang, "inv.receipt")}:</span> {invoice.Receipt}</p>}
      <p className="text-sm">{t(lang, "act.statement")}</p>
      {invoice.Contract && <p className="text-sm">{t(lang, "act.grounds")}: {invoice.Contract}</p>}
      {sessions.length > 0 && <div className="grid gap-2">
        <h2 className="type-subsection">{t(lang, "act.breakdown")}</h2>
        <div className="overflow-x-auto"><Table density="dense" className="doc-table min-w-[32rem]">
          <TableHeader><TableRow className="text-left text-muted-foreground">
            <TableHead scope="col" className="px-2 py-2 font-medium">{t(lang, "csv.date")}</TableHead>
            {withPeople && <TableHead scope="col" className="px-2 py-2 font-medium">{t(lang, "csv.person")}</TableHead>}
            <TableHead scope="col" className="px-2 py-2 font-medium">{t(lang, "csv.project")}</TableHead>
            <TableHead scope="col" className="px-2 py-2 font-medium">{t(lang, "csv.activity")}</TableHead>
            <TableHead scope="col" className="px-2 py-2 text-right font-medium">{t(lang, "csv.hours")}</TableHead>
          </TableRow></TableHeader>
          <TableBody>{sessions.map((row, index) => <TableRow key={`${row.Day}-${index}`} className="border-b last:border-0">
            <TableCell className="whitespace-nowrap px-2 py-1.5 tabular-nums">{row.Day}</TableCell>
            {withPeople && <TableCell className="px-2 py-1.5">{row.Person}</TableCell>}
            <TableCell className="px-2 py-1.5">{row.Project}</TableCell>
            <TableCell className="px-2 py-1.5">{row.Activity}</TableCell>
            <TableCell className="whitespace-nowrap px-2 py-1.5 text-right font-mono tabular-nums">{row.Hours}</TableCell>
          </TableRow>)}</TableBody>
        </Table></div>
      </div>}
      <div className="grid gap-8 pt-6 text-sm sm:grid-cols-2">{[[t(lang, "act.executor"), seller], [t(lang, "act.customer"), invoice.ClientName]].map(([role, name]) => <div key={role} className="grid gap-1">
        <div className="text-xs text-muted-foreground">{role}: {name}</div>
        <div className="h-8 border-b border-foreground/40"></div>
        <div className="flex justify-between text-xs text-muted-foreground"><span>{t(lang, "act.signature")}</span><span>{t(lang, "act.stamp")}</span></div>
      </div>)}</div>
    </CardContent></Card>
  </main>
}

function InvoiceLineCards({ data }: { data: InvoiceDetailData }) {
  const lang = data.Lang
  const invoice = data.Inv
  return <div className="grid gap-3 sm:hidden print:hidden">
    {invoice.Lines.map((line, index) => <article key={`${line.Label}:${index}`} className="grid gap-3 border-b pb-3 last:border-0 last:pb-0">
      <h2 className="type-subsection break-words [overflow-wrap:anywhere]" title={line.Label}>{line.Label}</h2>
      {line.Detail && <p className="text-xs text-muted-foreground">{t(lang, "csv.project")}: {line.Detail}</p>}
      <dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm">
        <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.hours")}</dt><dd className="font-mono tabular-nums">{line.Hours}</dd></div>
        <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.rate")}</dt><dd className="font-mono tabular-nums">{line.Rate}</dd></div>
        <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.amount")}</dt><dd className="font-mono font-medium tabular-nums">{line.Amount}</dd></div>
      </dl>
    </article>)}
    <dl className="grid grid-cols-2 gap-x-4 border-t pt-3 text-sm font-semibold">
      <div><dt className="text-xs text-muted-foreground">{t(lang, "stats.total")}</dt><dd className="grid gap-0.5 font-mono tabular-nums"><span className="font-sans text-xs font-normal text-muted-foreground">{t(lang, "inv.hours")}</span>{invoice.Hours}</dd></div>
      <div><dt className="text-xs text-muted-foreground">{t(lang, "stats.total")}</dt><dd className="grid gap-0.5 font-mono tabular-nums"><span className="font-sans text-xs font-normal text-muted-foreground">{t(lang, "inv.amount")}</span>{invoice.Total}</dd></div>
    </dl>
  </div>
}

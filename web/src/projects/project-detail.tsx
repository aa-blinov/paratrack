import { Flash } from "@/components/flash"
import { DateField } from "@/components/date-field"
import * as React from "react"
import { ArrowLeft, Play, Trash2 } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Progress } from "@/components/ui/progress"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { DisclosureSection } from "@/components/disclosure-section"
import { translate as t } from "@/i18n"
import type { ProjectDetailData } from "@/dashboard/types"
import { ProjectStages } from "@/projects/project-stages"
import { ColorMark } from "@/components/color-mark"

function SummaryCard({ title, value, hint }: { title: string; value: string; hint?: string }) {
  return <Card><CardContent className="space-y-2 p-5"><p className="type-label text-muted-foreground">{title}</p><p className="font-mono text-2xl tabular-nums">{value}</p>{hint && <p className="text-xs text-muted-foreground">{hint}</p>}</CardContent></Card>
}

// Пустое значение client_id = «без клиента», а Radix-селект не умеет держать
// пустое значение — поэтому служебный пункт, который в форму уходит как "".
const noClient = "__no_client__"

function BudgetCard({ data }: { data: ProjectDetailData }) {
  const lang = data.Lang
  const budget = data.Budget
  // Бэкенд дописывается параллельно: без блока бюджета показывать нечего.
  // Деньги проекта видит только руководитель (D-2): участнику карточка не нужна, даже пустая.
  if (!budget || !data.CanManage) return null

  return <Card>
    <CardHeader>
      <CardTitle>{t(lang, "budget.title")}</CardTitle>
      <p className="text-sm text-muted-foreground">{t(lang, "budget.hint")}</p>
    </CardHeader>
    <CardContent className="grid gap-4">
      {budget.HasBudget ? <dl className="grid grid-cols-2 gap-3 text-xs text-muted-foreground">
        <div><dt>{t(lang, "budget.amount")}</dt><dd className="mt-1 font-mono text-base font-medium tabular-nums text-foreground">{budget.BudgetLabel}</dd></div>
        {/* Источник валюты — отдельной строкой под суммой. Разделитель «·» перед подписью выглядел как случайный символ и переносился по словам. */}
        <div><dt>{t(lang, "budget.spent")}</dt><dd className="mt-1 font-mono text-base font-medium tabular-nums text-foreground">{budget.SpentLabel}</dd>{budget.CurrencySourceLabel && <p className="mt-0.5 font-normal text-muted-foreground">{budget.CurrencySourceLabel}</p>}</div>
        {/* Перерасход — предупреждение, поэтому янтарный, а не разрушающий красный. */}
        <div><dt>{t(lang, budget.Over ? "budget.overBy" : "budget.remaining")}</dt><dd className={`mt-1 font-mono text-base font-medium tabular-nums ${budget.Over ? "text-warning-ink" : "text-positive-ink"}`}>{budget.Over ? budget.OverByLabel : budget.RemainingLabel}</dd></div>
        <div><dt>{t(lang, "inv.unbilled")}</dt><dd className="mt-1 font-mono text-base font-medium tabular-nums text-foreground">{budget.UnbilledLabel}</dd></div>
        {/* Прогноз — единственная цифра, по которой можно что-то изменить: план впереди уже оплачен временем. */}
        {budget.ForecastLabel && <div><dt>{t(lang, "budget.forecast")}</dt><dd className={`mt-1 font-mono text-base font-medium tabular-nums ${budget.ForecastOver ? "text-warning-ink" : "text-foreground"}`}>{budget.ForecastLabel}</dd>{budget.ForecastShare ? <p className="mt-0.5 font-normal text-muted-foreground">{t(lang, "budget.forecastShare", String(budget.ForecastShare))}</p> : null}</div>}
      </dl> : <p className="text-sm text-muted-foreground">{t(lang, "budget.unset")}</p>}
      {!budget.HasRate && <p className="text-sm text-muted-foreground">{t(lang, "budget.noRate")}</p>}
      {budget.Over && <p role="status" className="rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm text-warning-ink">{t(lang, "budget.over")}</p>}
    </CardContent>
  </Card>
}

const noLead = "__no_lead__"

function ProjectEdit({ data }: { data: ProjectDetailData }) {
  const [color, setColor] = React.useState(data.Project.Color)
  const [currency, setCurrency] = React.useState(data.Currency || "")
  const inheritValue = "__workspace_currency__"
  const [clientID, setClientID] = React.useState(data.Client && data.Client.ID > 0 ? String(data.Client.ID) : noClient)
  const [leadID, setLeadID] = React.useState(data.LeadInput || noLead)
  const budgetRef = React.useRef<HTMLInputElement>(null)
  // Кнопке «Убрать бюджет» надо отправить пустой budget. Кнопка с name="budget"
  // не годится: сервер берёт первое значение, а первым идёт поле формы.
  // Поэтому чистим поле и сабмитим ту же форму — остальные поля уходят как есть.
  function clearBudget() {
    if (budgetRef.current) budgetRef.current.value = ""
    budgetRef.current?.form?.requestSubmit()
  }
  // Клиент может уйти в архив и выпасть из списка — тогда его имя всё равно
  // должно быть видно в селекте, иначе поле выглядит пустым.
  const clientOptions = [...(data.ClientOptions ?? [])]
  if (data.Client && data.Client.ID > 0 && !clientOptions.some(option => option.ID === data.Client?.ID)) {
    clientOptions.unshift({ ID: data.Client.ID, Name: data.Client.Name })
  }

  return <DisclosureSection id="project-settings" title={t(data.Lang, "projects.edit")} description={t(data.Lang, "projects.settingsHint")}><div className="space-y-5">
      <form method="POST" action={`/projects/${encodeURIComponent(data.Project.Slug)}`} className="grid gap-4 md:grid-cols-2">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="space-y-2"><Label htmlFor="project-name">{t(data.Lang, "projects.name")}</Label><Input id="project-name" name="name" defaultValue={data.Project.Name} placeholder={t(data.Lang, "projects.name")} required /></div>

        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">{t(data.Lang, "projects.color")}</legend>
          <div className="flex items-center gap-2">
            <Input type="color" aria-label={t(data.Lang, "projects.colorPicker")} value={color} onChange={event => setColor(event.target.value)} className="size-10 cursor-pointer rounded-md border border-input bg-background p-1" />
            <Input name="color" aria-label={t(data.Lang, "projects.colorHex")} value={color} onChange={event => setColor(event.target.value)} pattern="^#[0-9a-fA-F]{6}$" className="font-mono" required />
          </div>
        </fieldset>

        <div className="flex items-start gap-2">
          <Checkbox id="project-archived" name="archived" value="1" defaultChecked={data.Archived} />
          <Label htmlFor="project-archived" className="font-normal">{t(data.Lang, "projects.archivedLabel")} <span className="text-muted-foreground">({t(data.Lang, "projects.archivedHint")})</span></Label>
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="project-estimate">{t(data.Lang, "projects.estimate")}</Label>
          <p className="text-xs text-muted-foreground">{t(data.Lang, "projects.estimateHint")}</p>
          <Input id="project-estimate" type="number" name="estimate_minutes" min="0" step="30" defaultValue={data.EstimateInput} placeholder="480" />
        </div>

        {data.CanManage && <>
        <div className="space-y-1.5">
          <Label htmlFor="project-rate">{t(data.Lang, "bill.rate")} {t(data.Lang, "bill.cents")}</Label>
          <p className="text-xs text-muted-foreground">{t(data.Lang, "bill.rateHint")}</p>
          <Input id="project-rate" type="text" name="rate" inputMode="decimal" autoComplete="off" defaultValue={data.RateInput} placeholder={t(data.Lang, "bill.ratePh")} />
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="project-budget">{t(data.Lang, "budget.amount")}</Label>
          <p className="text-xs text-muted-foreground">{t(data.Lang, "budget.hint")}</p>
          <Input id="project-budget" ref={budgetRef} type="text" name="budget" inputMode="decimal" autoComplete="off" defaultValue={data.Budget?.BudgetInput ?? ""} placeholder={t(data.Lang, "budget.amountPlaceholder")} />
          {data.Budget?.HasBudget && <Button type="button" variant="ghost" size="sm" onClick={clearBudget}>{t(data.Lang, "budget.clear")}</Button>}
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="project-currency">{t(data.Lang, "proj.currency")}</Label>
          <input type="hidden" name="currency" value={currency} />
          <Select value={currency || inheritValue} onValueChange={value => setCurrency(value === inheritValue ? "" : value)}>
            <SelectTrigger id="project-currency" aria-label={t(data.Lang, "proj.currency")} className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={inheritValue}>{t(data.Lang, "proj.currencyInherit")} ({data.TeamCurrency})</SelectItem>
              {data.Currencies.map(option => <SelectItem key={option.Code} value={option.Code}>{option.Label}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>

        <div className="flex items-center gap-2">
          <Checkbox id="project-billable" name="billable" value="1" defaultChecked={data.Project.Billable} />
          <Label htmlFor="project-billable" className="font-normal">{t(data.Lang, "bill.billable")}</Label>
        </div>
        </>}

        <div className="space-y-1.5">
          <Label htmlFor="project-client">{t(data.Lang, "clients.heading")}</Label>
          {clientOptions.length ? <>
            <input type="hidden" name="client_id" value={clientID === noClient ? "" : clientID} />
            <Select value={clientID} onValueChange={value => setClientID(value === noClient ? "" : value)}>
              <SelectTrigger id="project-client" aria-label={t(data.Lang, "clients.heading")} className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={noClient}>{t(data.Lang, "project.noClient")}</SelectItem>
                {clientOptions.map(option => <SelectItem key={option.ID} value={String(option.ID)}>{option.Name}</SelectItem>)}
              </SelectContent>
            </Select>
          </> : <p className="text-sm text-muted-foreground">{t(data.Lang, "project.noClientsYet")} <a href="/clients" className="font-medium text-foreground underline underline-offset-4">{t(data.Lang, data.CanManage ? "clients.new" : "clients.heading")}</a></p>}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="project-deadline">{t(data.Lang, "proj.deadlineField")}</Label>
          <DateField id="project-deadline" name="deadline" defaultValue={data.DeadlineInput} />
        </div>
        {!!data.MemberOptions?.length && <div className="space-y-1.5">
          <Label htmlFor="project-lead">{t(data.Lang, "proj.leadField")}</Label>
          <input type="hidden" name="lead_user_id" value={leadID === noLead ? "" : leadID} />
          <Select value={leadID} onValueChange={setLeadID}>
            <SelectTrigger id="project-lead" aria-label={t(data.Lang, "proj.leadField")} className="w-full"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={noLead}>{t(data.Lang, "proj.leadNone")}</SelectItem>
              {data.MemberOptions.map(option => <SelectItem key={option.ID} value={String(option.ID)}>{option.Name}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>}
        <Button type="submit" className="w-full md:col-span-2">{t(data.Lang, "projects.save")}</Button>
      </form>

      {data.CanManage && <form method="POST" action={`/projects/${encodeURIComponent(data.Project.Slug)}/delete`} data-confirm={t(data.Lang, "projects.confirmDelete")}>
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <Button variant="destructive" type="submit" className="w-full"><Trash2 aria-hidden="true" />{t(data.Lang, "projects.delete")}</Button>
      </form>}
    </div></DisclosureSection>
}

export function ProjectDetail({ data }: { data: ProjectDetailData }) {
  const project = data.Project
  const percent = Math.min(100, Math.max(0, data.EstimatePercent))
  const clientName = data.Client && data.Client.ID > 0 ? data.Client.Name : ""

  return <main className="space-y-6">
    <a href="/projects" className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"><ArrowLeft aria-hidden="true" className="size-4" />{t(data.Lang, "nav.projects")}</a>

    <header className="flex flex-wrap items-start justify-between gap-4">
      <div className="flex min-w-0 items-start gap-2">
        {/* The name is text-2xl, so the mark matches that line rather than the body line. */}
        <ColorMark className="!h-8" color={project.Color} />
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2"><h1 className="max-w-full min-w-0 type-page" title={project.Name}><span className="block truncate">{project.Name}</span></h1>{data.Archived && <Badge variant="secondary">{t(data.Lang, "projects.archivedBadge")}</Badge>}</div>
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        {data.ReportURL && <Button asChild size="sm" variant="outline"><a href={data.ReportURL}>{t(data.Lang, "projects.report")}</a></Button>}
        {!data.Archived && <Button asChild size="sm"><a href={`/?project=${project.ID}`}><Play aria-hidden="true" />{t(data.Lang, "projects.trackTime")}</a></Button>}
      </div>
    </header>

    <Flash message={data.Flash} ok={data.FlashOK} />

    {((data.CanManage && data.Budget) || data.StagesAmountLabel) && <section data-project-money-summary aria-label={t(data.Lang, "budget.title")} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {data.CanManage && data.Budget && <SummaryCard title={t(data.Lang, "inv.unbilled")} value={data.Budget.UnbilledLabel} hint={t(data.Lang, "proj.unbilledHint")} />}
      {data.StagesAmountLabel && <SummaryCard title={t(data.Lang, "stages.title")} value={data.StagesAmountLabel} hint={data.StagesHoursLabel ? `${t(data.Lang, "stages.hours")}: ${data.StagesHoursLabel}` : undefined} />}
      {data.CanManage && data.Budget && <SummaryCard title={t(data.Lang, "budget.amount")} value={data.Budget.HasBudget ? data.Budget.BudgetLabel : t(data.Lang, "budget.unset")} hint={data.Budget.HasBudget ? `${t(data.Lang, "budget.spent")}: ${data.Budget.SpentLabel}` : undefined} />}
      {data.CanManage && data.Budget?.HasBudget && <SummaryCard title={t(data.Lang, data.Budget.Over ? "budget.overBy" : "budget.remaining")} value={data.Budget.Over ? data.Budget.OverByLabel : data.Budget.RemainingLabel} />}
    </section>}

    {/* Ставку вводят в «Изменить» и больше нигде не видят: показываем её
        рядом с часами, из которых она делает деньги. */}
    <section aria-label={t(data.Lang, "projects.allTime")} className={`grid gap-4 sm:grid-cols-2 ${data.EstimateLabel && data.RateLabel ? "lg:grid-cols-4" : "lg:grid-cols-3"}`}>
      <SummaryCard title={t(data.Lang, "projects.last30")} value={data.MonthTotal} />
      <SummaryCard title={t(data.Lang, "projects.allTime")} value={data.Total} />
      {data.RateLabel && <SummaryCard title={t(data.Lang, "bill.rate")} value={data.RateLabel} hint={data.Project.Billable ? t(data.Lang, "proj.billableOn") : t(data.Lang, "proj.billableOff")} />}
      {data.RemainingLabel && <SummaryCard title={t(data.Lang, "proj.remaining")} value={data.RemainingLabel} hint={t(data.Lang, "proj.remainingHint")} />}
      {data.EstimateLabel && <Card><CardContent className="space-y-3 p-5">
        <p className="type-label text-muted-foreground">{t(data.Lang, "est.vsActual")}</p>
        <p className="font-mono text-base tabular-nums">{data.EstimateLabel} <span className="text-muted-foreground">/</span> {data.Total}</p>
        <Progress value={percent} aria-label={t(data.Lang, "est.vsActual")} />
        <p className="text-xs text-muted-foreground">{data.EstimatePercent}%</p>
      </CardContent></Card>}
    </section>

    <section className="grid gap-1 text-sm" aria-label={t(data.Lang, "proj.deadline")}>
      <p><span className="text-muted-foreground">{t(data.Lang, "proj.deadline")}: </span>{data.DeadlineLabel ? `${data.DeadlineLabel}${data.DeadlineNote ? `, ${data.DeadlineNote}` : ""}` : "—"}</p>
      <p><span className="text-muted-foreground">{t(data.Lang, "proj.lead")}: </span>{data.LeadLabel || t(data.Lang, "proj.leadNone")}</p>
    </section>

    <Card>
      <CardContent className="space-y-3 p-5">
        <p className="type-label text-muted-foreground">{t(data.Lang, "proj.people")}</p>
        {data.People?.length ? <Table className="w-full text-sm" aria-label={t(data.Lang, "proj.people")}>
          <TableHeader><TableRow className="border-b text-muted-foreground">
            <TableHead className="p-2 text-left font-medium">{t(data.Lang, "rep.key")}</TableHead>
            <TableHead className="p-2 text-right font-medium">{t(data.Lang, "sch.planned")}</TableHead>
            {data.CanPlan && <TableHead className="p-2 text-right font-medium">{t(data.Lang, "sch.tracked")}</TableHead>}
          </TableRow></TableHeader>
          <TableBody>{data.People.map(person => <TableRow key={person.Name} className="border-b last:border-0">
            <TableCell className="p-2">{person.Name}</TableCell>
            <TableCell className="p-2 text-right font-mono tabular-nums">{person.Planned}</TableCell>
            {data.CanPlan && <TableCell className="p-2 text-right font-mono tabular-nums">{person.Tracked || "—"}</TableCell>}
          </TableRow>)}</TableBody>
          <TableFooter><TableRow className="font-medium">
            <TableCell className="p-2">{t(data.Lang, "proj.totalAllTime")}</TableCell>
            <TableCell className="p-2 text-right font-mono tabular-nums">{data.PlannedLabel}</TableCell>
            {data.CanPlan && <TableCell className="p-2 text-right font-mono tabular-nums">{data.TrackedLabel}</TableCell>}
          </TableRow></TableFooter>
        </Table> : <p className="text-sm text-muted-foreground">{t(data.Lang, "proj.noPlanned")}</p>}
      </CardContent>
    </Card>

    {/* The weekly norm (PLAN-02): a week that strays from it by more than a tenth is marked.
        Past weeks are judged by the tracked time where the viewer may see it, the rest by the plan. */}
    {data.Weeks?.length ? <Card>
      <CardContent className="space-y-4 p-5">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <p className="type-label text-muted-foreground">{t(data.Lang, "proj.weeksTitle")}</p>
          {data.WeeklyNormLabel && <p className="text-sm"><span className="text-muted-foreground">{t(data.Lang, "proj.weekNorm")}: </span><span className="font-mono tabular-nums">{data.WeeklyNormLabel}</span></p>}
        </div>
        <Table className="w-full text-sm" aria-label={t(data.Lang, "proj.weeksTitle")}>
          <TableHeader><TableRow className="border-b text-muted-foreground">
            <TableHead className="p-2 text-left font-medium">{t(data.Lang, "proj.weekCol")}</TableHead>
            <TableHead className="p-2 text-right font-medium">{t(data.Lang, "sch.planned")}</TableHead>
            {data.CanPlan && <TableHead className="p-2 text-right font-medium">{t(data.Lang, "sch.tracked")}</TableHead>}
            <TableHead className="p-2 text-right font-medium">{t(data.Lang, "proj.deviation")}</TableHead>
          </TableRow></TableHeader>
          <TableBody>{data.Weeks.map(week => <TableRow key={week.Start} className={`border-b last:border-0 ${week.Current ? "font-medium" : ""}`}>
            <TableCell className="p-2">{week.Label}</TableCell>
            <TableCell className="p-2 text-right font-mono tabular-nums">{week.Planned}</TableCell>
            {data.CanPlan && <TableCell className="p-2 text-right font-mono tabular-nums">{week.Tracked || "—"}</TableCell>}
            <TableCell className={`p-2 text-right font-mono tabular-nums ${week.Off ? "font-medium text-warning-ink" : "text-muted-foreground"}`}>{week.Deviation || "—"}</TableCell>
          </TableRow>)}</TableBody>
        </Table>
        {data.CanPlan && <form method="POST" action={`/projects/${encodeURIComponent(data.Project.Slug)}/norm`} className="flex flex-wrap items-end gap-3 border-t pt-4">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <div className="space-y-1.5"><Label htmlFor="project-weekly-norm">{t(data.Lang, "proj.weekNorm")}</Label>
            <Input id="project-weekly-norm" type="text" name="weekly_norm" inputMode="numeric" autoComplete="off" defaultValue={data.WeeklyNormInput} placeholder="30:00" className="w-28" /></div>
          <Button type="submit" size="sm">{t(data.Lang, "proj.weekNormSave")}</Button>
          <p className="basis-full text-xs text-muted-foreground">{t(data.Lang, "proj.weekNormHint")}</p>
        </form>}
      </CardContent>
    </Card> : null}

    {data.StagesOn && <ProjectStages data={data} slug={data.Project.Slug} />}

    <div className="grid min-w-0 gap-6 lg:grid-cols-3 lg:items-start">
      <Card className="min-w-0 lg:col-span-2">
        <CardHeader><CardTitle>{t(data.Lang, "projects.recentSessions")}</CardTitle></CardHeader>
        <CardContent>
          {data.Sessions?.length ? <Table aria-label={t(data.Lang, "projects.recentSessions")}>
            <TableHeader><TableRow><TableHead>{t(data.Lang, "dash.activity")}</TableHead><TableHead className="hidden sm:table-cell">{t(data.Lang, "dash.started")}</TableHead><TableHead>{t(data.Lang, "dash.duration")}</TableHead></TableRow></TableHeader>
            <TableBody>{data.Sessions.map(session => <TableRow key={session.ID}>
              <TableCell><ColorMark className="mr-2" color={session.Color} />{session.ActivityName}</TableCell>
              <TableCell className="hidden font-mono text-xs text-muted-foreground sm:table-cell">{session.StartLocal}</TableCell>
              <TableCell className="font-mono text-xs tabular-nums">{session.Duration}</TableCell>
            </TableRow>)}</TableBody>
          </Table> : <p className="text-sm text-muted-foreground">{t(data.Lang, "projects.noSessions")}</p>}
        </CardContent>
      </Card>

      <aside className="grid min-w-0 gap-4">
        <Card><CardHeader><CardTitle>{t(data.Lang, "clients.heading")}</CardTitle></CardHeader><CardContent>
          {/* A link, not a label: the customer's page holds the projects you
              cannot see from here, and the notes about how they pay. */}
          {clientName
            ? <a href={`/clients/${data.Client!.ID}`} className="text-sm [overflow-wrap:anywhere] hover:underline">{clientName}</a>
            : <p className="text-sm [overflow-wrap:anywhere]">{t(data.Lang, "project.noClient")}</p>}
        </CardContent></Card>

        <BudgetCard data={data} />

        {!!data.Unbilled?.length && <Card><CardHeader><CardTitle>{t(data.Lang, "inv.unbilled")}</CardTitle></CardHeader><CardContent className="divide-y divide-border">
          {data.Unbilled.map(item => <div key={item.ProjectID} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-3 first:pt-0 last:pb-0">
            <a href={`/projects/${encodeURIComponent(item.Slug)}`} className="min-w-0 truncate font-medium">{item.ProjectName}</a>
            <span className="font-mono text-sm tabular-nums">{item.Hours} {t(data.Lang, "inv.hoursShort")} / {item.Amount}</span>
            <span className="text-xs text-muted-foreground">{t(data.Lang, "inv.since")} {item.Since}</span>
            <Button asChild size="sm" className="ms-auto"><a href={`/invoices?project=${item.ProjectID}&from=${encodeURIComponent(item.SinceISO)}#new`}>{t(data.Lang, "inv.billNow")}</a></Button>
          </div>)}
        </CardContent></Card>}

        <Card><CardHeader><CardTitle>{t(data.Lang, "projects.activities")} ({data.Activities?.length ?? 0})</CardTitle></CardHeader><CardContent>
          {data.Activities?.length ? <ul className="space-y-2">{data.Activities.map(activity => <li key={activity.ID} className="flex min-w-0 items-center gap-2 text-sm">
            <ColorMark color={activity.Color} />
            <span className="min-w-0 truncate">{activity.Name}</span>
            {activity.Archived && <Badge variant="secondary" className="h-5">{t(data.Lang, "projects.archivedBadge")}</Badge>}
          </li>)}</ul> : <p className="text-sm text-muted-foreground">{t(data.Lang, "projects.noActivities")}</p>}
        </CardContent></Card>

      </aside>
    </div>
    {data.CanPlan && <ProjectEdit data={data} />}
  </main>
}

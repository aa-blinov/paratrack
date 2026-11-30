import { Flash } from "@/components/flash"
import { EmptyState } from "@/components/empty-state"
import * as React from "react"
import { Archive, ArchiveRestore, Pencil, Plus, Users } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { Table, TableHeader, TableBody, TableRow, TableHead } from "@/components/ui/table"
import { DisclosureSection } from "@/components/disclosure-section"
import { translate as t } from "@/i18n"
import type { ClientRow, ClientsPageData, CurrencyOption } from "@/dashboard/types"

// Пустой код валюты означает «как у команды», а Radix-селект не умеет держать
// пустое значение — поэтому служебный пункт, который в форму уходит как "".
const inheritCurrency = "__workspace_currency__"

const blankClient = { Name: "", Email: "", Details: "", Notes: "", Contract: "", Currency: "", BillingDay: 1, BillingEndDay: 31 }

// Начало периода — день, который есть в любом месяце (1-е — календарный месяц),
// конец — любой день до 31, где 31 значит «последний день месяца».
const billingStartDays = Array.from({ length: 28 }, (_, index) => index + 1)
const billingEndDays = Array.from({ length: 31 }, (_, index) => index + 1)

// Поля формы создания и правки одни и те же: бэкенд ждёт одинаковый набор в
// обоих POST, и держать две копии значит дать им разойтись.
function ClientFields({ id, lang, currencies, values, autoFocus = false }: {
  id: string
  lang: string
  currencies: CurrencyOption[]
  values: { Name: string; Email: string; Details: string; Notes: string; Contract: string; Currency: string; BillingDay: number; BillingEndDay: number }
  autoFocus?: boolean
}) {
  const [currency, setCurrency] = React.useState(values.Currency || inheritCurrency)
  const [billingDay, setBillingDay] = React.useState(String(values.BillingDay || 1))
  const [billingEndDay, setBillingEndDay] = React.useState(String(values.BillingEndDay || 31))

  return <>
    <input type="hidden" name="currency" value={currency === inheritCurrency ? "" : currency} />
    {/* Как и валюта: значение уходит скрытым полем, а не нативным селектом
        Radix, чтобы отправлялось ровно то, что видно на экране. */}
    <input type="hidden" name="billing_day" value={billingDay} />
    <input type="hidden" name="billing_end_day" value={billingEndDay} />
    <div className="space-y-2 sm:col-span-2">
      <Label htmlFor={`${id}-name`}>{t(lang, "clients.name")}</Label>
      <Input id={`${id}-name`} name="name" required minLength={1} defaultValue={values.Name} placeholder={t(lang, "clients.namePlaceholder")} autoFocus={autoFocus} />
    </div>
    <div className="space-y-2 sm:col-span-2">
      <Label htmlFor={`${id}-email`}>{t(lang, "clients.email")}</Label>
      <Input id={`${id}-email`} name="email" type="email" defaultValue={values.Email} placeholder={t(lang, "clients.emailPlaceholder")} />
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-details`}>{t(lang, "clients.details")}</Label>
      <Textarea id={`${id}-details`} name="details" defaultValue={values.Details} placeholder={t(lang, "clients.detailsPlaceholder")} />
    </div>
    {/* Договор печатается в счёте и акте: юрист заказчика ищет его в документе,
        и без него документ возвращают на доработку. */}
    <div className="space-y-2">
      <Label htmlFor={`${id}-contract`}>{t(lang, "clients.contract")}</Label>
      <Input id={`${id}-contract`} name="contract" maxLength={200} defaultValue={values.Contract} placeholder={t(lang, "clients.contractPlaceholder")} />
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-notes`}>{t(lang, "clients.notes")}</Label>
      <Textarea id={`${id}-notes`} name="notes" defaultValue={values.Notes} placeholder={t(lang, "clients.notesPlaceholder")} />
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-currency`}>{t(lang, "clients.currency")}</Label>
      <Select value={currency} onValueChange={setCurrency}>
        <SelectTrigger id={`${id}-currency`} className="w-full"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem value={inheritCurrency}>{t(lang, "clients.currencyInherit")}</SelectItem>
          {currencies.map(option => <SelectItem key={option.Code} value={option.Code}>{option.Label}</SelectItem>)}
        </SelectContent>
      </Select>
      {/* Валюта карточки не переписывает счёт: его валюта приходит с проекта.
          Подсказка снимает ожидание, из-за которого счёт возвращали. */}
      <p className="text-xs text-muted-foreground">{t(lang, "clients.currencyHint")}</p>
    </div>
    {/* Клиент считает период по своим книгам, а не по календарю студии: счёт
        с 25-го по 24-е иначе каждый месяц собирают руками, а кто платит дважды
        в месяц — тем более. */}
    <div className="space-y-2 sm:col-span-2">
      <Label htmlFor={`${id}-billing-day`}>{t(lang, "clients.billingDay")}</Label>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-muted-foreground">{t(lang, "clients.billingFrom")}</span>
        <Select value={billingDay} onValueChange={setBillingDay}>
          <SelectTrigger id={`${id}-billing-day`} className="w-40"><SelectValue /></SelectTrigger>
          <SelectContent>
            {billingStartDays.map(day => <SelectItem key={day} value={String(day)}>{t(lang, "clients.billingDayOption", day)}</SelectItem>)}
          </SelectContent>
        </Select>
        <span className="text-xs text-muted-foreground">{t(lang, "clients.billingTo")}</span>
        <Select value={billingEndDay} onValueChange={setBillingEndDay}>
          <SelectTrigger id={`${id}-billing-end-day`} aria-label={t(lang, "clients.billingEndDay")} className="w-56"><SelectValue /></SelectTrigger>
          <SelectContent>
            {billingEndDays.map(day => <SelectItem key={day} value={String(day)}>
              {day === 31 ? t(lang, "clients.billingToLastDay") : t(lang, "clients.billingEndDayOption", day)}
            </SelectItem>)}
          </SelectContent>
        </Select>
      </div>
      <p className="text-xs text-muted-foreground">{t(lang, "clients.billingDayHint")}</p>
    </div>
  </>
}

// The four numbers are table cells on a wide screen. A phone drops those cells
// and shows the same numbers under the name, so none of them is lost.
const numberCell = "hidden px-4 py-3 text-right font-mono tabular-nums xl:table-cell"

function ClientRows({ client, lang, csrf, currencies, canManage, editing, onToggle }: {
  client: ClientRow
  lang: string
  csrf: string
  currencies: CurrencyOption[]
  canManage: boolean
  editing: boolean
  onToggle: (open: boolean) => void
}) {
  // Архивный клиент остаётся видимым, но приглушён: спрятать его совсем —
  // значит потерять историю проектов, которые на него ссылаются.
  const archiveAction = client.Archived ? "restore" : "archive"
  // Money is for the people who bill (D-2); a member sees the name, projects and time.
  const numbers: Array<[string, string | number]> = [
    [t(lang, "clients.projects"), client.Projects],
    [t(lang, "clients.tracked"), client.TrackedLabel],
    ...(canManage ? [[t(lang, "clients.billed"), client.BilledLabel], [t(lang, "clients.unbilled"), client.UnbilledLabel]] as Array<[string, string]> : []),
  ]

  return <>
    <tr className={`border-t align-top ${client.Archived ? "opacity-60" : ""}`}>
      <th scope="row" className="px-4 py-3 text-left font-normal xl:min-w-56">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {/* The name is the way into the client's own page: its projects,
              its documents and the notes that only make sense there. */}
          <a href={`/clients/${client.ID}`} className="font-medium underline decoration-border underline-offset-4 hover:decoration-foreground [overflow-wrap:anywhere]">{client.Name}</a>
          {client.Archived && <Badge variant="secondary">{t(lang, "projects.archivedBadge")}</Badge>}
        </div>
        {client.Email && <p className="mt-1 text-sm text-muted-foreground [overflow-wrap:anywhere]">{client.Email}</p>}
        {client.Details && <p className="mt-1 whitespace-pre-line text-sm text-muted-foreground [overflow-wrap:anywhere]">{client.Details}</p>}
        {client.Notes && <p className="mt-1 whitespace-pre-line text-xs text-muted-foreground [overflow-wrap:anywhere]">{client.Notes}</p>}
        <dl className="mt-2 grid grid-cols-2 gap-x-4 gap-y-2 text-xs text-muted-foreground xl:hidden">
          {numbers.map(([label, value]) => <div key={label} className="grid min-w-0 gap-0.5"><dt>{label}</dt><dd className="break-words font-mono text-sm tabular-nums text-foreground">{value}</dd></div>)}
        </dl>
      </th>
      <td className={numberCell}>{client.Projects}</td>
      <td className={numberCell}>{client.TrackedLabel}</td>
      {canManage && <td className={numberCell}>{client.BilledLabel}</td>}
      {canManage && <td className={numberCell}>{client.UnbilledLabel}</td>}
      <td className="px-4 py-3 text-right whitespace-nowrap">
        {canManage && <div className="flex items-center justify-end gap-1">
          {/* On a phone the two actions are icons, so the name keeps the room
              it needs; the words come back from sm up and stay for screen readers. */}
          <Button type="button" variant="ghost" size="sm" className="whitespace-nowrap" aria-expanded={editing} onClick={() => onToggle(!editing)}>
            <Pencil aria-hidden="true" /><span className="sr-only sm:not-sr-only sm:whitespace-nowrap">{t(lang, "clients.edit")}</span>
          </Button>
          <form method="POST" action={`/clients/${client.ID}/${archiveAction}`} data-confirm={client.Archived ? undefined : t(lang, "clients.confirmArchive")}>
            <input type="hidden" name="csrf_token" value={csrf} />
            <Button type="submit" variant="ghost" size="sm" className="whitespace-nowrap">
              {client.Archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}
              {/* not-sr-only sets white-space: normal, so the label would wrap inside the pill. */}
              <span className="sr-only sm:not-sr-only sm:whitespace-nowrap">{t(lang, client.Archived ? "clients.restore" : "clients.archive")}</span>
            </Button>
          </form>
        </div>}
      </td>
    </tr>
    {canManage && editing && <tr className="border-t">
      <td colSpan={6} className="px-4 pb-4">
        <form method="POST" action={`/clients/${client.ID}`} className="grid gap-5 border-t pt-4 sm:grid-cols-2">
          <input type="hidden" name="csrf_token" value={csrf} />
          <ClientFields id={`client-${client.ID}`} lang={lang} currencies={currencies} values={client} />
          <div className="flex items-center justify-between gap-2 border-t pt-4 sm:col-span-2">
            <Button type="button" variant="ghost" size="sm" onClick={() => onToggle(false)}>{t(lang, "clients.cancel")}</Button>
            <Button type="submit" size="sm">{t(lang, "clients.save")}</Button>
          </div>
        </form>
      </td>
    </tr>}
  </>
}

export function ClientsPage({ data }: { data: ClientsPageData }) {
  const lang = data.Lang
  // Правка открывается строкой под клиентом: список остаётся на экране, и
  // видно, к кому относится правка.
  const [editing, setEditing] = React.useState<number | null>(null)
  // Creating a client used to be one fold among the rows and nothing else: no
  // button in the header, no way out of the form. It opens from the header now,
  // like the project list, and closes with Отмена.
  const clients = data.Clients ?? []
  const [creating, setCreating] = React.useState(!clients.length)
  const archivedURL = data.ShowArchived ? "/clients" : "/clients?archived=1"

  return <main className="mx-auto w-full max-w-6xl space-y-5">
    <header className="flex flex-wrap items-end justify-between gap-4">
      <h1 className="type-page">{t(lang, "clients.heading")}</h1>
      <div className="flex flex-wrap items-center gap-2">
        <Button asChild variant="outline" size="sm">
          <a href={archivedURL}>{t(lang, data.ShowArchived ? "clients.hideArchived" : "clients.showArchived")}</a>
        </Button>
        {data.CanManage && <Button type="button" size="sm" onClick={() => setCreating(true)}><Plus aria-hidden="true" />{t(lang, "clients.new")}</Button>}
      </div>
    </header>

    <Flash message={data.Flash} ok={data.FlashOK} />

    {data.CanManage && <DisclosureSection id="client-new" title={t(lang, "clients.new")} open={creating} onOpenChange={setCreating} className="text-card-foreground">
      <form method="POST" action="/clients" className="grid gap-5 sm:grid-cols-2">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <ClientFields id="new-client" lang={lang} currencies={data.Currencies} values={blankClient} autoFocus={!clients.length} />
        <div className="flex justify-end gap-2 border-t pt-4 sm:col-span-2">
          <Button type="button" variant="ghost" onClick={() => setCreating(false)}>{t(lang, "clients.cancel")}</Button>
          <Button type="submit"><Plus aria-hidden="true" />{t(lang, "clients.save")}</Button>
        </div>
      </form>
    </DisclosureSection>}

    {clients.length ? <Card><CardContent className="p-0">
      <div className="overflow-x-auto">
        <Table density="dense">
          <TableHeader>
            <TableRow className="text-left text-xs text-muted-foreground">
              <TableHead scope="col" className="px-4 py-3 font-medium">{t(lang, "clients.name")}</TableHead>
              <TableHead scope="col" className="hidden px-4 py-3 text-right font-medium xl:table-cell">{t(lang, "clients.projects")}</TableHead>
              <TableHead scope="col" className="hidden px-4 py-3 text-right font-medium xl:table-cell">{t(lang, "clients.tracked")}</TableHead>
              {data.CanManage && <TableHead scope="col" className="hidden px-4 py-3 text-right font-medium xl:table-cell">{t(lang, "clients.billed")}</TableHead>}
              {data.CanManage && <TableHead scope="col" className="hidden px-4 py-3 text-right font-medium xl:table-cell">{t(lang, "clients.unbilled")}</TableHead>}
              <TableHead scope="col" className="px-4 py-3"><span className="sr-only">{t(lang, "clients.actions")}</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {clients.map(client => <ClientRows key={client.ID}
              client={client}
              lang={lang}
              csrf={data.CSRFToken}
              currencies={data.Currencies}
              canManage={data.CanManage}
              editing={editing === client.ID}
              onToggle={open => setEditing(open ? client.ID : null)}
            />)}
          </TableBody>
        </Table>
      </div>
    </CardContent></Card> : <Card>
      <CardContent className="p-5">
        <EmptyState icon={Users} title={t(lang, "clients.empty")} text={t(lang, "clients.emptyHint")} />
      </CardContent>
    </Card>}
  </main>
}

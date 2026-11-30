import * as React from "react"
import { Plus, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { DateField } from "@/components/date-field"
import { formatMoney, parseMoneyCents } from "@/lib/money"
import { translate as t } from "@/i18n"
import type { InvoicesData } from "@/dashboard/types"

const selectClass = "h-12 w-full min-w-0 rounded-xl border border-input bg-background px-2.5 py-1 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 sm:h-9 sm:text-sm"

type AllocationRow = { invoiceID: string; amount: string }

export function PaymentBatches({ data }: { data: InvoicesData }) {
  const lang = data.Lang
  const currencies = React.useMemo(() => Array.from(new Set([
    ...data.PaymentInvoices.map(item => item.Currency),
    ...data.PaymentBatches.map(item => item.Currency),
  ])).filter(Boolean), [data.PaymentInvoices, data.PaymentBatches])
  const clients = React.useMemo(() => Array.from(new Set([
    ...data.PaymentInvoices.map(item => item.Client),
    ...data.PaymentBatches.map(item => item.Client),
  ])).filter(Boolean), [data.PaymentInvoices, data.PaymentBatches])
  const [currency, setCurrency] = React.useState(currencies[0] || "RUB")
  const [clientName, setClientName] = React.useState("")
  const [amount, setAmount] = React.useState("")
  const [rows, setRows] = React.useState<AllocationRow[]>([{ invoiceID: "", amount: "" }])
  const eligible = data.PaymentInvoices.filter(item => item.Currency === currency && (!clientName.trim() || item.Client === clientName.trim()))
  const total = parseMoneyCents(amount)
  const allocated = rows.reduce((sum, row) => sum + (parseMoneyCents(row.amount) || 0), 0)
  const remainder = total === null ? null : total - allocated

  function updateRow(index: number, patch: Partial<AllocationRow>) {
    setRows(previous => previous.map((row, i) => i === index ? { ...row, ...patch } : row))
  }

  if (!data.CanRecordPayment && data.PaymentBatches.length === 0) return null

  return <Card id="payments" className="scroll-mt-20">
    <CardHeader>
      <CardTitle className="text-base">{t(lang, "inv.paymentBatches")}</CardTitle>
      <CardDescription>{t(lang, "inv.paymentBatchesHint")}</CardDescription>
    </CardHeader>
    <CardContent className="space-y-5">
      {data.CanRecordPayment && <form method="POST" action="/invoices/payments" className="grid gap-3 rounded-xl border p-4 sm:grid-cols-2">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="space-y-2"><Label htmlFor="batch-client">{t(lang, "inv.client")}</Label><Input id="batch-client" name="client_name" list="payment-clients" required maxLength={200} value={clientName} onChange={event => setClientName(event.target.value)} style={{ fontSize: 16 }} /></div>
        <datalist id="payment-clients">{clients.map(client => <option key={client} value={client} />)}</datalist>
        <div className="space-y-2"><Label htmlFor="batch-currency">{t(lang, "inv.currency")}</Label><Input id="batch-currency" name="currency" value={currency} onChange={event => { setCurrency(event.target.value.toUpperCase()); setRows([{ invoiceID: "", amount: "" }]) }} required maxLength={3} style={{ fontSize: 16 }} /></div>
        <div className="space-y-2"><Label htmlFor="batch-amount">{t(lang, "inv.payAmount")}</Label><Input id="batch-amount" name="amount" inputMode="decimal" value={amount} onChange={event => setAmount(event.target.value)} required placeholder="0" style={{ fontSize: 16 }} /></div>
        <div className="space-y-2"><Label htmlFor="batch-date">{t(lang, "inv.payDate")}</Label><DateField id="batch-date" name="paid_on" required defaultValue={data.TodayISO} /></div>
        <div className="space-y-2 sm:col-span-2"><Label htmlFor="batch-note">{t(lang, "inv.payNote")}</Label><Input id="batch-note" name="note" maxLength={200} style={{ fontSize: 16 }} /></div>
        <div className="space-y-3 sm:col-span-2">
          <div className="flex items-center justify-between gap-3"><p className="text-sm font-medium">{t(lang, "inv.paymentAllocations")}</p><Button type="button" size="sm" variant="outline" onClick={() => setRows(previous => [...previous, { invoiceID: "", amount: "" }])}><Plus aria-hidden="true" />{t(lang, "inv.paymentAddAllocation")}</Button></div>
          {rows.map((row, index) => <div key={index} className="grid gap-2 sm:grid-cols-[1fr_10rem_auto] sm:items-end">
            <div className="space-y-1"><Label htmlFor={`batch-invoice-${index}`} className="text-xs">{t(lang, "inv.number")}</Label><select id={`batch-invoice-${index}`} name={`allocations[${index}][invoice_id]`} className={selectClass} value={row.invoiceID} onChange={event => { const invoice = eligible.find(item => String(item.ID) === event.target.value); if (invoice) setClientName(invoice.Client); updateRow(index, { invoiceID: event.target.value }) }}>
              <option value="">{t(lang, "inv.paymentNoAllocation")}</option>
              {eligible.map(item => <option key={item.ID} value={item.ID}>{item.Number} — {item.Client} — {item.Outstanding}</option>)}
            </select></div>
            <div className="space-y-1"><Label htmlFor={`batch-allocation-${index}`} className="text-xs">{t(lang, "inv.amount")}</Label><Input id={`batch-allocation-${index}`} name={`allocations[${index}][amount]`} inputMode="decimal" value={row.amount} onChange={event => updateRow(index, { amount: event.target.value })} placeholder="0" style={{ fontSize: 16 }} /></div>
            <Button type="button" size="icon" variant="ghost" aria-label={t(lang, "inv.paymentRemoveAllocation")} onClick={() => setRows(previous => previous.length > 1 ? previous.filter((_, i) => i !== index) : previous)}><Trash2 aria-hidden="true" /></Button>
          </div>)}
          {remainder !== null && <p className={`text-sm ${remainder < 0 ? "text-destructive" : "text-muted-foreground"}`}>{remainder < 0 ? t(lang, "inv.paymentOverAllocated") : t(lang, "inv.paymentWillRemain", formatMoney(remainder, currency, lang))}</p>}
        </div>
        <div className="sm:col-span-2"><Button type="submit" size="sm" disabled={remainder !== null && remainder < 0}><Plus aria-hidden="true" />{t(lang, "inv.recordPayment")}</Button></div>
      </form>}

      {data.PaymentBatches.length ? <div className="grid gap-3">{data.PaymentBatches.map((batch, index) => <article key={batch.ID || `legacy-${index}`} className="rounded-xl border p-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div><p className="font-medium">{batch.Client}</p><p className="flex flex-wrap gap-x-2 text-xs text-muted-foreground"><span>{batch.Date}</span><span>{batch.Source}</span>{batch.Reversed && <span>{t(lang, "inv.paymentReversed")}</span>}</p></div>
        </div>
        <dl className="mt-3 grid gap-2 text-sm sm:grid-cols-3">
          <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.paymentTotal")}</dt><dd className="font-mono tabular-nums">{batch.Total}</dd></div>
          <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.paymentAllocated")}</dt><dd className="font-mono tabular-nums">{batch.Allocated}</dd></div>
          <div><dt className="text-xs text-muted-foreground">{t(lang, "inv.paymentUnallocated")}</dt><dd className="font-mono tabular-nums">{batch.Unallocated}</dd></div>
        </dl>
        {batch.Note && <p className="mt-2 text-sm text-muted-foreground">{batch.Note}</p>}
        {batch.Allocations.length > 0 && <ul className="mt-3 divide-y border-t text-sm">{batch.Allocations.map((allocation, allocationIndex) => <li key={`${allocation.InvoiceNumber}-${allocationIndex}`} className="flex items-baseline justify-between gap-3 py-2"><span className="flex flex-wrap gap-x-2 font-mono"><a className="underline underline-offset-4" href={`/invoices/${allocation.InvoiceID}`}>{allocation.InvoiceNumber}</a>{allocation.Reversed && <span>{t(lang, "inv.paymentReversed")}</span>}</span><span className="font-mono tabular-nums">{allocation.Amount}</span></li>)}</ul>}
        {batch.CanAllocate && <AllocateRemainder data={data} batch={batch} />}
        {batch.CanReverse && <form method="POST" action={`/invoices/payments/${batch.ID}/reverse`} className="mt-3 flex flex-wrap items-center justify-end gap-2 border-t pt-3" data-confirm={t(lang, "inv.paymentReverseConfirm")}>
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <Input name="note" required maxLength={200} placeholder={t(lang, "inv.reverseReasonPh")} aria-label={t(lang, "inv.reverseReasonPh")} className="h-9 max-w-72 flex-1" />
          <Button type="submit" size="sm" variant="outline">{t(lang, "inv.reverse")}</Button>
        </form>}
      </article>)}</div> : <p className="text-sm text-muted-foreground">{t(lang, "inv.paymentBatchesEmpty")}</p>}
    </CardContent>
  </Card>
}

function AllocateRemainder({ data, batch }: { data: InvoicesData; batch: InvoicesData["PaymentBatches"][number] }) {
  const lang = data.Lang
  const invoices = data.PaymentInvoices.filter(item => item.Currency === batch.Currency && item.Client === batch.Client)
  return <form method="POST" action={`/invoices/payments/${batch.ID}/allocate`} className="mt-3 grid gap-2 border-t pt-3 sm:grid-cols-[1fr_10rem_minmax(8rem,1fr)_auto] sm:items-end">
    <input type="hidden" name="csrf_token" value={data.CSRFToken} />
    <div className="space-y-1"><Label htmlFor={`allocate-${batch.ID}`} className="text-xs">{t(lang, "inv.number")}</Label><select id={`allocate-${batch.ID}`} name="allocations[0][invoice_id]" className={selectClass} required defaultValue=""><option value="" disabled>{t(lang, "inv.paymentChooseInvoice")}</option>{invoices.map(item => <option key={item.ID} value={item.ID}>{item.Number} — {item.Client} — {item.Outstanding}</option>)}</select></div>
    <div className="space-y-1"><Label htmlFor={`allocate-amount-${batch.ID}`} className="text-xs">{t(lang, "inv.amount")}</Label><Input id={`allocate-amount-${batch.ID}`} name="allocations[0][amount]" inputMode="decimal" required placeholder="0" style={{ fontSize: 16 }} /></div>
    <div className="space-y-1"><Label htmlFor={`allocate-note-${batch.ID}`} className="text-xs">{t(lang, "inv.payNote")}</Label><Input id={`allocate-note-${batch.ID}`} name="note" maxLength={200} style={{ fontSize: 16 }} /></div>
    <Button type="submit" size="sm" variant="outline">{t(lang, "inv.paymentAllocate")}</Button>
  </form>
}

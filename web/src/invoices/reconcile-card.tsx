import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { DateField } from "@/components/date-field"
import { Label } from "@/components/ui/label"
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table"
import type { InvoicesData } from "@/dashboard/types"
import { translate as t } from "@/i18n"

type Reconcile = NonNullable<InvoicesData["Reconcile"]>

// The reconciliation (FIN-04): for a client and a window of days, the time worked against
// what the invoices bill and what no invoice holds yet. A row whose difference is not zero
// says so in words as well as colour. The form has no action, so it reloads this page.
export function ReconcileCard({ lang, reconcile }: { lang: string; reconcile?: Reconcile | null }) {
  return <Card>
    <CardHeader><CardTitle>{t(lang, "fin.reconcileTitle")}</CardTitle><CardDescription>{t(lang, "fin.reconcileBlurb")}</CardDescription></CardHeader>
    <CardContent className="grid gap-4">
      <form method="get" className="flex flex-wrap items-end gap-3">
        <div className="grid gap-1.5"><Label htmlFor="reconcile-from" className="text-xs">{t(lang, "fin.reconcileFrom")}</Label><DateField id="reconcile-from" name="reconcile_from" defaultValue={reconcile?.From} required buttonAriaLabel={t(lang, "fin.reconcileChooseFrom")} /></div>
        <div className="grid gap-1.5"><Label htmlFor="reconcile-to" className="text-xs">{t(lang, "fin.reconcileTo")}</Label><DateField id="reconcile-to" name="reconcile_to" defaultValue={reconcile?.To} required buttonAriaLabel={t(lang, "fin.reconcileChooseTo")} /></div>
        <Button type="submit" variant="outline" size="default">{t(lang, "fin.reconcileShow")}</Button>
      </form>
      {reconcile?.Note && <p role="alert" className="text-sm text-destructive">{reconcile.Note}</p>}
      {reconcile?.Notes?.map(note => <p key={note.InvoiceID} role="note" className="rounded-xl border bg-muted/40 p-3 text-sm text-muted-foreground">{note.Text} <a className="underline underline-offset-4" href={`/invoices/${note.InvoiceID}`}>{t(lang, "fin.reconcileOpen")}</a></p>)}
      {reconcile && !reconcile.Note && (reconcile.Rows.length === 0
        ? <p className="text-sm text-muted-foreground">{t(lang, "fin.reconcileEmpty")}</p>
        : <div className="overflow-x-auto">
          <Table density="dense" className="min-w-[36rem]" aria-label={t(lang, "fin.reconcileTitle")}>
            <TableHeader><TableRow className="border-b text-left text-muted-foreground">
              <TableHead scope="col" className="px-3 py-2 font-medium">{t(lang, "fin.reconcileClient")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "fin.reconcileWorked")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "fin.reconcileBilled")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "fin.reconcileNotBilled")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "fin.reconcileDiff")}</TableHead>
            </TableRow></TableHeader>
            <TableBody>{reconcile.Rows.map(row => <TableRow key={row.Client} className="border-b last:border-0">
              <TableHead scope="row" className="px-3 py-2 text-left font-medium">{row.Client}</TableHead>
              <TableCell className="px-3 py-2 text-right tabular-nums">{row.Worked}{row.WorkedMoney && <span className="block font-mono text-xs font-normal text-muted-foreground">{row.WorkedMoney}</span>}</TableCell>
              <TableCell className="px-3 py-2 text-right tabular-nums">{row.Billed}{row.BilledMoney && <span className="block font-mono text-xs font-normal text-muted-foreground">{row.BilledMoney}</span>}</TableCell>
              <TableCell className="px-3 py-2 text-right tabular-nums">{row.NotBilled}{row.NotBilledMoney && <span className="block font-mono text-xs font-normal text-muted-foreground">{row.NotBilledMoney}</span>}</TableCell>
              <TableCell data-mismatch={row.Mismatched || undefined} className={`px-3 py-2 text-right tabular-nums ${row.Mismatched ? "text-destructive" : ""}`}>
                {row.Difference}
                {row.Mismatched && <span className="block text-xs font-normal">{t(lang, "fin.reconcileMismatch")}</span>}
              </TableCell>
            </TableRow>)}</TableBody>
          </Table>
        </div>)}
    </CardContent>
  </Card>
}

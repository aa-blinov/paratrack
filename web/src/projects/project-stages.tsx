import { Archive, ArchiveRestore, Plus, Receipt, Trash2 } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { DateField } from "@/components/date-field"
import { translate as t } from "@/i18n"
import type { ProjectDetailData } from "@/dashboard/types"

// Смета по этапам (FIN-21): студия, которая продаёт результат, обещает этап в
// часах и деньгах, а факт считается по сессиям того же окна. Счёт за окно
// этапа — и есть акт этапа, поэтому кнопка ведёт сразу к документу.
export function ProjectStages({ data, slug }: { data: ProjectDetailData; slug: string }) {
  const lang = data.Lang
  const rows = data.Stages ?? []
  const canManage = data.CanManage
  // A phone cannot hold six columns; each stage then reads as a card.
  const facts = (row: (typeof rows)[number]) => [t(lang, "stages.actual", row.ActualLabel, row.EstimateLabel),
    t(lang, "stages.left", row.LeftLabel),
    canManage && row.AmountLabel ? t(lang, "stages.amount", row.AmountLabel) : "",
    canManage && row.ActualAmountLabel ? t(lang, "stages.actualAmount", row.ActualAmountLabel) : ""].filter(Boolean)
  return <Card>
    <CardHeader><CardTitle>{t(lang, "stages.title")} ({rows.length})</CardTitle></CardHeader>
    <CardContent className="grid gap-4">
      <p className="text-sm text-muted-foreground">{t(lang, "stages.hint")}</p>
      {rows.length > 0 && <>
        <div className="hidden overflow-x-auto md:block">
          <Table>
            <TableHeader><TableRow>
              <TableHead>{t(lang, "stages.name")}</TableHead>
              <TableHead>{t(lang, "stages.window")}</TableHead>
              <TableHead className="text-right">{t(lang, "stages.hours")}</TableHead>
              <TableHead className="text-right">{t(lang, "stages.actualHours")}</TableHead>
              <TableHead className="text-right">{t(lang, "stages.leftHours")}</TableHead>
              {canManage && <TableHead className="text-right">{t(lang, "stages.money")}</TableHead>}
              {canManage && <TableHead className="text-right">{t(lang, "stages.actualMoney")}</TableHead>}
              {canManage && <TableHead><span className="sr-only">{t(lang, "stages.actions")}</span></TableHead>}
            </TableRow></TableHeader>
            <TableBody>
              {rows.map(row => <TableRow key={row.ID}>
                <TableCell className="min-w-40 [overflow-wrap:anywhere]">
                  <span className={row.Archived ? "opacity-60" : ""}>{row.Name}</span>
                  <span className="ms-2 inline-flex gap-1">
                    {row.Archived && <Badge variant="secondary">{t(lang, "projects.archivedBadge")}</Badge>}
                    {row.Over && <Badge variant="destructive">{t(lang, "stages.over")}</Badge>}
                  </span>
                </TableCell>
                <TableCell className="whitespace-nowrap text-xs text-muted-foreground tabular-nums">{row.Window}</TableCell>
                <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{row.EstimateLabel}</TableCell>
                <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{row.ActualLabel}</TableCell>
                <TableCell className={`whitespace-nowrap text-right font-mono tabular-nums ${row.Over ? "font-medium text-warning-ink" : ""}`}>{row.LeftLabel}</TableCell>
                {canManage && <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{row.AmountLabel || "—"}</TableCell>}
                {canManage && <TableCell className="whitespace-nowrap text-right font-mono tabular-nums">{row.ActualAmountLabel || "—"}</TableCell>}
                {canManage && <TableCell className="text-right">
                  <div className="flex items-center justify-end gap-1">
                    <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages/${row.ID}/invoice`}>
                      <input type="hidden" name="csrf_token" value={data.CSRFToken} />
                      <Button type="submit" variant="outline" size="sm" title={t(lang, "stages.invoice")}><Receipt aria-hidden="true" /><span className="sr-only lg:not-sr-only lg:whitespace-nowrap">{t(lang, "stages.invoice")}</span></Button>
                    </form>
                    <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages/${row.ID}/${row.Archived ? "restore" : "archive"}`}>
                      <input type="hidden" name="csrf_token" value={data.CSRFToken} />
                      <Button type="submit" variant="ghost" size="sm" aria-label={t(lang, row.Archived ? "stages.reopen" : "stages.close")} title={t(lang, row.Archived ? "stages.reopen" : "stages.close")}>
                        {row.Archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}
                      </Button>
                    </form>
                    <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages/${row.ID}/delete`}>
                      <input type="hidden" name="csrf_token" value={data.CSRFToken} />
                      <Button type="submit" variant="ghost" size="sm" aria-label={t(lang, "stages.delete")} title={t(lang, "stages.delete")}><Trash2 aria-hidden="true" /></Button>
                    </form>
                  </div>
                </TableCell>}
              </TableRow>)}
            </TableBody>
          </Table>
        </div>
        <ul className="grid gap-4 md:hidden">
          {rows.map(row => <li key={row.ID} className="grid gap-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className={`font-medium [overflow-wrap:anywhere] ${row.Archived ? "opacity-60" : ""}`}>{row.Name}</span>
              {row.Archived && <Badge variant="secondary">{t(lang, "projects.archivedBadge")}</Badge>}
              {row.Over && <Badge variant="destructive">{t(lang, "stages.over")}</Badge>}
            </div>
            <span className="text-xs text-muted-foreground tabular-nums">{row.Window}</span>
            <span className="text-sm tabular-nums">{facts(row).join(", ")}</span>
            {canManage && <div className="flex flex-wrap items-center gap-1">
              <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages/${row.ID}/invoice`}>
                <input type="hidden" name="csrf_token" value={data.CSRFToken} />
                <Button type="submit" variant="outline" size="sm"><Receipt aria-hidden="true" /><span className="whitespace-nowrap">{t(lang, "stages.invoice")}</span></Button>
              </form>
              <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages/${row.ID}/${row.Archived ? "restore" : "archive"}`}>
                <input type="hidden" name="csrf_token" value={data.CSRFToken} />
                <Button type="submit" variant="ghost" size="sm" aria-label={t(lang, row.Archived ? "stages.reopen" : "stages.close")}>{row.Archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}</Button>
              </form>
              <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages/${row.ID}/delete`}>
                <input type="hidden" name="csrf_token" value={data.CSRFToken} />
                <Button type="submit" variant="ghost" size="sm" aria-label={t(lang, "stages.delete")}><Trash2 aria-hidden="true" /></Button>
              </form>
            </div>}
          </li>)}
        </ul>
      </>}
      {rows.length === 0 && <p className="text-sm text-muted-foreground">{t(lang, "stages.empty")}</p>}
      {canManage && <details className="rounded-xl border">
        <summary className="flex cursor-pointer list-none items-center gap-2 p-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <Plus aria-hidden="true" />{t(lang, "stages.add")}
        </summary>
        <form method="POST" action={`/projects/${encodeURIComponent(slug)}/stages`} className="grid gap-4 border-t p-3 sm:grid-cols-2 lg:grid-cols-5">
          <input type="hidden" name="csrf_token" value={data.CSRFToken} />
          <div className="grid gap-2 lg:col-span-3">
            <Label htmlFor="stage-name">{t(lang, "stages.name")}</Label>
            <Input id="stage-name" name="name" required maxLength={160} placeholder={t(lang, "stages.namePlaceholder")} />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="stage-hours">{t(lang, "stages.hours")}</Label>
            <Input id="stage-hours" name="hours" inputMode="decimal" placeholder="40" />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="stage-amount">{t(lang, "stages.money")}</Label>
            <Input id="stage-amount" name="amount" inputMode="decimal" placeholder="0" />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="stage-from">{t(lang, "inv.from")}</Label>
            <DateField id="stage-from" name="starts_on" required />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="stage-to">{t(lang, "inv.to")}</Label>
            <DateField id="stage-to" name="ends_on" required />
          </div>
          <div className="flex items-center justify-end lg:col-span-5">
            <Button type="submit" size="sm">{t(lang, "stages.add")}</Button>
          </div>
        </form>
      </details>}
    </CardContent>
  </Card>
}

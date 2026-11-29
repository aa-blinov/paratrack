import { Plus, Archive, ArchiveRestore, Trash2 } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { DateField } from "@/components/date-field"
import { translate as t } from "@/i18n"
import type { ClientPackageRow } from "@/dashboard/types"

// Пакет часов (FIN-20): клиент платит вперёд за пул часов, документы списывают
// их, и остаток переходит в следующий период. Студия на предоплате теряет
// именно этот остаток: без него не докажешь, что часы из аванса списаны.
export function ClientPackages({ lang, csrf, clientID, packages, canManage }: {
  lang: string
  csrf: string
  clientID: number
  packages?: ClientPackageRow[]
  canManage: boolean
}) {
  const rows = packages ?? []
  const open = rows.filter(row => !row.Archived)
  return <div className="grid gap-4">
    <div>
      <h2 className="type-section">{t(lang, "clients.packages")}</h2>
      <p className="mt-1 text-sm text-muted-foreground">{t(lang, "clients.packagesHint")}</p>
    </div>
    {rows.length > 0 && <ul className="grid gap-3 divide-y divide-border">
      {rows.map(row => <li key={row.ID} className="grid gap-2 pt-3 first:pt-0">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium tabular-nums">{row.Period}</span>
          {row.Archived && <Badge variant="secondary">{t(lang, "clients.packageClosed")}</Badge>}
          {row.Over && <Badge variant="destructive">{t(lang, "clients.packageOver")}</Badge>}
          <span className="ms-auto text-sm tabular-nums" title={t(lang, "clients.packageBalance")}>
            {t(lang, "clients.packageLeft", row.BalanceLabel)}
          </span>
        </div>
        <p className="text-sm text-muted-foreground tabular-nums">
          {[t(lang, "clients.packageBought", row.BoughtLabel),
            // A package that continues nothing has nothing carried over: the
            // zero would read as a fact worth knowing.
            row.CarriedLabel && row.CarriedLabel !== "0\u00a0мин" && row.CarriedLabel !== "0m" ? t(lang, "clients.packageCarried", row.CarriedLabel) : "",
            t(lang, "clients.packageDrawnLine", row.DrawnLabel)].filter(Boolean).join(", ")}
        </p>
        {row.AmountLabel && <p className="text-sm text-muted-foreground tabular-nums">{row.AmountLabel}</p>}
        {row.Note && <p className="text-sm text-muted-foreground [overflow-wrap:anywhere]">{row.Note}</p>}
        {canManage && <div className="flex items-center gap-1">
          <form method="POST" action={`/clients/${clientID}/packages/${row.ID}/${row.Archived ? "restore" : "archive"}`}>
            <input type="hidden" name="csrf_token" value={csrf} />
            <Button type="submit" variant="ghost" size="sm">
              {row.Archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}
              <span className="whitespace-nowrap">{t(lang, row.Archived ? "clients.packageReopen" : "clients.packageClose")}</span>
            </Button>
          </form>
          {!row.Archived && <form method="POST" action={`/clients/${clientID}/packages/${row.ID}/delete`}>
            <input type="hidden" name="csrf_token" value={csrf} />
            <Button type="submit" variant="ghost" size="sm"><Trash2 aria-hidden="true" /><span className="whitespace-nowrap">{t(lang, "clients.packageDelete")}</span></Button>
          </form>}
        </div>}
      </li>)}
    </ul>}
    {rows.length === 0 && <p className="text-sm text-muted-foreground">{t(lang, "clients.packagesEmpty")}</p>}
    {canManage && <details className="rounded-xl border">
      <summary className="flex cursor-pointer list-none items-center gap-2 p-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <Plus aria-hidden="true" />{t(lang, "clients.packageAdd")}
      </summary>
      <form method="POST" action={`/clients/${clientID}/packages`} className="grid gap-4 border-t p-3 sm:grid-cols-2">
        <input type="hidden" name="csrf_token" value={csrf} />
        <div className="grid gap-2">
          <Label htmlFor="package-hours">{t(lang, "clients.packageHours")}</Label>
          <Input id="package-hours" name="hours" required inputMode="decimal" placeholder="40" />
          <p className="text-xs text-muted-foreground">{t(lang, "clients.packageHoursHint")}</p>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="package-amount">{t(lang, "clients.packageAmount")}</Label>
          <Input id="package-amount" name="amount" inputMode="decimal" placeholder="0" />
          <p className="text-xs text-muted-foreground">{t(lang, "clients.packageAmountHint")}</p>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="package-from">{t(lang, "clients.packageFrom")}</Label>
          <DateField id="package-from" name="starts_on" required />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="package-to">{t(lang, "clients.packageTo")}</Label>
          <DateField id="package-to" name="ends_on" required />
        </div>
        {open.length > 0 && <div className="grid gap-2 sm:col-span-2">
          <Label htmlFor="package-carry">{t(lang, "clients.packageCarry")}</Label>
          <select id="package-carry" name="carry_from" defaultValue="" className="h-9 w-full rounded-xl border border-input bg-background px-2.5 text-sm">
            <option value="">{t(lang, "clients.packageCarryNone")}</option>
            {open.map(row => <option key={row.ID} value={String(row.ID)}>{row.Period} — {row.BalanceLabel}</option>)}
          </select>
          <p className="text-xs text-muted-foreground">{t(lang, "clients.packageCarryHint")}</p>
        </div>}
        <div className="grid gap-2 sm:col-span-2">
          <Label htmlFor="package-note">{t(lang, "clients.packageNote")}</Label>
          <Input id="package-note" name="note" maxLength={200} placeholder={t(lang, "clients.packageNotePlaceholder")} />
        </div>
        <div className="flex items-center justify-end border-t pt-3 sm:col-span-2">
          <Button type="submit" size="sm">{t(lang, "clients.packageAdd")}</Button>
        </div>
      </form>
    </details>}
  </div>
}

import * as React from "react"
import { Plus, Archive, ArchiveRestore, Pencil } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { Badge } from "@/components/ui/badge"
import { translate as t } from "@/i18n"
import type { ClientEntityRow } from "@/dashboard/types"

// Юрлица одного клиента (FIN-36). Группа подписывает один договор и платит
// через три компании, и каждая просит свой комплект реквизитов и свой номерной
// ряд: закупки сверяют номер счёта с компанией, которая платит.
const blankEntity = { Name: "", Details: "", Contract: "", NumberPrefix: "" }

function EntityFields({ lang, id, values, autoFocus }: { lang: string; id: string; values: typeof blankEntity; autoFocus?: boolean }) {
  return <>
    <div className="space-y-2 sm:col-span-2">
      <Label htmlFor={`${id}-name`}>{t(lang, "clients.entityName")}</Label>
      <Input id={`${id}-name`} name="name" required minLength={1} defaultValue={values.Name} maxLength={200} autoFocus={autoFocus} placeholder={t(lang, "clients.entityNamePlaceholder")} />
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-contract`}>{t(lang, "clients.contract")}</Label>
      <Input id={`${id}-contract`} name="contract" defaultValue={values.Contract} maxLength={200} placeholder={t(lang, "clients.contractPlaceholder")} />
    </div>
    <div className="space-y-2">
      <Label htmlFor={`${id}-prefix`}>{t(lang, "clients.entityPrefix")}</Label>
      <Input id={`${id}-prefix`} name="number_prefix" defaultValue={values.NumberPrefix} maxLength={8} placeholder={t(lang, "clients.entityPrefixPlaceholder")} />
      <p className="text-xs text-muted-foreground">{t(lang, "clients.entityPrefixHint")}</p>
    </div>
    <div className="space-y-2 sm:col-span-2">
      <Label htmlFor={`${id}-details`}>{t(lang, "clients.entityDetails")}</Label>
      <Textarea id={`${id}-details`} name="details" defaultValue={values.Details} placeholder={t(lang, "clients.detailsPlaceholder")} />
    </div>
  </>
}

export function ClientEntities({ lang, csrf, clientID, entities, canManage }: {
  lang: string
  csrf: string
  clientID: number
  entities?: ClientEntityRow[]
  canManage: boolean
}) {
  const [editing, setEditing] = React.useState<number | null>(null)
  const rows = entities ?? []
  return <div className="grid gap-4">
    <div>
      <h2 className="type-section">{t(lang, "clients.entities")}</h2>
      <p className="mt-1 text-sm text-muted-foreground">{t(lang, "clients.entitiesHint")}</p>
    </div>
    {rows.length > 0 && <ul className="grid gap-3 divide-y divide-border">
      {rows.map(entity => <li key={entity.ID} className="grid gap-2 pt-3 first:pt-0">
        <div className="flex flex-wrap items-center gap-2">
          <span className={`font-medium [overflow-wrap:anywhere] ${entity.Archived ? "opacity-60" : ""}`}>{entity.Name}</span>
          {entity.NumberPrefix && <Badge variant="secondary">{t(lang, "clients.entitySeries", entity.NumberPrefix)}</Badge>}
          {entity.Archived && <Badge variant="secondary">{t(lang, "projects.archivedBadge")}</Badge>}
          {canManage && <div className="ms-auto flex items-center gap-1">
            <Button type="button" variant="ghost" size="sm" aria-expanded={editing === entity.ID} onClick={() => setEditing(editing === entity.ID ? null : entity.ID)}>
              <Pencil aria-hidden="true" /><span className="sr-only sm:not-sr-only sm:whitespace-nowrap">{t(lang, "clients.edit")}</span>
            </Button>
            <form method="POST" action={`/clients/${clientID}/entities/${entity.ID}/${entity.Archived ? "restore" : "archive"}`}>
              <input type="hidden" name="csrf_token" value={csrf} />
              <Button type="submit" variant="ghost" size="sm">
                {entity.Archived ? <ArchiveRestore aria-hidden="true" /> : <Archive aria-hidden="true" />}
                <span className="sr-only sm:not-sr-only sm:whitespace-nowrap">{t(lang, entity.Archived ? "clients.restore" : "clients.archive")}</span>
              </Button>
            </form>
          </div>}
        </div>
        {entity.Contract && <p className="text-sm text-muted-foreground">{t(lang, "clients.contract")}: {entity.Contract}</p>}
        {entity.Details && <p className="whitespace-pre-line text-sm text-muted-foreground [overflow-wrap:anywhere]">{entity.Details}</p>}
        {canManage && editing === entity.ID && <form method="POST" action={`/clients/${clientID}/entities/${entity.ID}`} className="grid gap-4 border-t pt-3 sm:grid-cols-2">
          <input type="hidden" name="csrf_token" value={csrf} />
          <EntityFields lang={lang} id={`entity-${entity.ID}`} values={{ Name: entity.Name, Details: entity.Details, Contract: entity.Contract, NumberPrefix: entity.NumberPrefix }} />
          <div className="flex items-center justify-end gap-2 border-t pt-3 sm:col-span-2">
            <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(null)}>{t(lang, "clients.cancel")}</Button>
            <Button type="submit" size="sm">{t(lang, "clients.save")}</Button>
          </div>
        </form>}
      </li>)}
    </ul>}
    {canManage && <details className="rounded-xl border">
      <summary className="flex cursor-pointer list-none items-center gap-2 p-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <Plus aria-hidden="true" />{t(lang, "clients.entityAdd")}
      </summary>
      <form method="POST" action={`/clients/${clientID}/entities`} className="grid gap-4 border-t p-3 sm:grid-cols-2">
        <input type="hidden" name="csrf_token" value={csrf} />
        <EntityFields lang={lang} id="entity-new" values={blankEntity} />
        <div className="flex items-center justify-end border-t pt-3 sm:col-span-2">
          <Button type="submit" size="sm">{t(lang, "clients.entityAdd")}</Button>
        </div>
      </form>
    </details>}
  </div>
}

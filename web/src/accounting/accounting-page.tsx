import { ArrowRight } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { EmptyState } from "@/components/empty-state"
import { translate as t } from "@/i18n"
import type { AccountingData } from "@/dashboard/types"

// Место бухгалтера с окном во все обслуживаемые пространства (FIN-22): девять
// студий — это девять логинов и девять вкладок, поэтому долг собран на одном
// экране. Суммы не складываются между пространствами: у каждой студии своя
// валюта и свои книги.
export function AccountingPage({ data }: { data: AccountingData }) {
  const lang = data.Lang || "en"
  const rows = data.Rows ?? []
  return <main className="mx-auto grid w-full max-w-6xl gap-4">
    <header className="grid gap-1">
      <h1 className="type-page">{t(lang, "acct.title")}</h1>
      <p className="text-sm text-muted-foreground">{t(lang, "acct.hint")}</p>
    </header>
    {data.None
      ? <><EmptyState title={t(lang, "acct.none")} text={t(lang, "acct.noneHint")} />
        <div className="flex flex-wrap items-center gap-2">
          <Button asChild variant="outline" size="sm"><a href="/settings/members">{t(lang, "acct.inviteCta")}</a></Button>
          <Button asChild variant="ghost" size="sm"><a href="/help">{t(lang, "acct.howCta")}</a></Button>
        </div></>
      : <Card><CardHeader><CardTitle>{t(lang, "acct.workspaces", rows.length)}</CardTitle></CardHeader><CardContent className="grid gap-3">
        {rows.map(row => <article key={row.TeamID} className="grid gap-2 border-b pb-3 last:border-0 last:pb-0 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
          <div className="grid gap-1">
            <span className="font-medium [overflow-wrap:anywhere]">{row.Name}</span>
            <span className="text-xs text-muted-foreground tabular-nums">
              {row.Clean
                ? t(lang, "acct.clean")
                : [t(lang, "acct.unpaid", row.UnpaidLabel, row.UnpaidCount),
                   row.OverdueCount > 0 ? t(lang, "acct.overdue", row.OverdueLabel, row.OverdueCount) : ""]
                    .filter(Boolean).join(", ")}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {row.OverdueCount > 0 && <Badge variant="destructive">{t(lang, "acct.overdueBadge", row.OverdueCount)}</Badge>}
            {/* Переключение идёт формой: куки пространства меняет сервер, а не ссылка. */}
            <form method="POST" action="/api/team/switch">
              <input type="hidden" name="csrf_token" value={data.CSRFToken} />
              <input type="hidden" name="team_id" value={row.TeamID} />
              <input type="hidden" name="next" value="/invoices" />
              <Button type="submit" size="sm" variant="outline">{t(lang, "acct.open")}<ArrowRight aria-hidden="true" /></Button>
            </form>
          </div>
        </article>)}
      </CardContent></Card>}
  </main>
}

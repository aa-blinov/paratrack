import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { translate as t } from "@/i18n"

export function ExchangePackageCard({ lang, invoiceID, status }: { lang: string; invoiceID: number; status: string }) {
  if (status !== "sent" && status !== "paid") return null
  const download = (profile: string) => `/invoices/${invoiceID}/exchange.zip?profile=${profile}&accept_gates=1`
  return <Card>
    <CardHeader><CardTitle>{t(lang, "exchange.title")}</CardTitle><CardDescription>{t(lang, "exchange.hint")}</CardDescription></CardHeader>
    <CardContent className="flex flex-wrap gap-2">
      <Button asChild size="sm" variant="outline"><a href={download("1c")} download>{t(lang, "exchange.oneC")}</a></Button>
      <Button asChild size="sm" variant="outline"><a href={download("edo")} download>{t(lang, "exchange.edo")}</a></Button>
      <Button asChild size="sm"><a href={download("all")} download>{t(lang, "exchange.all")}</a></Button>
      <p className="w-full text-xs text-muted-foreground">{t(lang, "exchange.verify")}</p>
    </CardContent>
  </Card>
}

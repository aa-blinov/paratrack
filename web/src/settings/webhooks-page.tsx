import { Flash } from "@/components/flash"
import { FlaskConical, Plus, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Disclosure, DisclosureTrigger } from "@/components/ui/disclosure"
import { translate as t } from "@/i18n"
import { SettingsNav, settingsTitle } from "@/settings/settings-nav"
import type { WebhooksData } from "@/dashboard/types"
import { WebhookRotate } from "@/settings/webhook-rotate"

// "*" comes first so one box subscribes the endpoint to everything, including
// events added later. The rest are the published event names.
const events = ["*", "session.started", "session.stopped", "invoice.created", "invoice.paid", "invoice.payment_link_created", "import.completed", "task.created", "task.done"]

export function WebhooksPage({ data }: { data: WebhooksData }) {
  const lang = data.Lang || "en"
  const eventName = (event: string) => t(lang, `wh.ev.${event}`)
  return <main className="mx-auto grid w-full max-w-6xl gap-4">
    <h1 className="type-page">{settingsTitle(lang, data.Active)}</h1>
    <SettingsNav active={data.Active} lang={lang} canManage />
    <Flash message={data.Flash} ok={data.FlashOK} />
    <Card><CardHeader><CardTitle>{t(lang, "wh.addTitle")}</CardTitle><p className="text-sm text-muted-foreground">{t(lang, "wh.blurb")}</p></CardHeader><CardContent className="grid gap-4">
      <form method="post" action="/api/webhooks" className="grid gap-3 border-b pb-4 sm:grid-cols-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><div className="grid gap-1.5 sm:col-span-2"><Label htmlFor="webhook-url">{t(lang, "wh.urlLabel")}</Label><Input id="webhook-url" type="url" name="url" required placeholder="https://example.com/hook" /></div><div className="grid gap-1.5 sm:col-span-2"><Label htmlFor="webhook-secret">{t(lang, "wh.secretLabel")}</Label><Input id="webhook-secret" type="text" name="secret" required autoComplete="off" placeholder={t(lang, "wh.secret")} /><p className="text-xs text-muted-foreground">{t(lang, "wh.secretHint")}</p><p className="text-xs text-muted-foreground">{t(lang, "wh.localHint")}</p></div><fieldset className="grid gap-1 sm:col-span-2"><legend className="mb-1 text-sm font-medium">{t(lang, "wh.eventsLabel")}</legend><div className="grid gap-2 sm:grid-cols-2">{events.map(event => <label key={event} className="flex min-h-11 cursor-pointer items-center gap-2 text-sm"><Checkbox name="events" value={event} defaultChecked={event === "session.stopped" || event === "invoice.created"} />{eventName(event)}</label>)}</div></fieldset><Button type="submit" className="w-fit"><Plus aria-hidden="true" />{t(lang, "wh.add")}</Button></form>
      {data.Items.length ? <div className="grid gap-3">{data.Items.map(hook => <article key={hook.ID} className="grid gap-3 rounded-xl border p-3"><div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-start"><div className="grid min-w-0 gap-1"><p className="break-all font-mono text-xs">{hook.URL}</p><p className="text-xs text-muted-foreground">{hook.Events.split(",").map(value => value.trim()).filter(Boolean).map(eventName).join(", ")}</p></div><div className="flex items-center gap-1"><form method="post" action={`/api/webhooks/${hook.ID}/test`}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" variant="outline" size="sm"><FlaskConical aria-hidden="true" />{t(lang, "wh.test")}</Button></form><WebhookRotate id={hook.ID} csrfToken={data.CSRFToken} lang={lang} /><form method="post" action={`/api/webhooks/${hook.ID}/delete`} data-confirm={t(lang, "hook.confirmDelete")}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" size="icon" variant="ghost" title={t(lang, "wh.delete")} aria-label={t(lang, "wh.delete")}><Trash2 aria-hidden="true" /></Button></form></div></div><div><p className="mb-1 text-xs font-medium">{t(lang, "wh.deliveries")}</p>{hook.Deliveries.length ? <ul className="grid gap-2">{hook.Deliveries.map((delivery, index) => <li key={delivery.ID || `${delivery.When}-${index}`} className="grid gap-1"><div className="flex flex-wrap gap-x-2 text-xs"><span className={`font-mono ${delivery.OK ? "text-positive-ink" : delivery.Status ? "text-destructive" : "text-muted-foreground"}`}>{delivery.Status || "—"}</span><span className="text-muted-foreground">{delivery.When}: {eventName(delivery.Event)}</span>{delivery.Test && <span className="rounded border px-1 font-medium uppercase">{t(lang, "wh.testBadge")}</span>}{delivery.Error && <span className="break-words text-muted-foreground">{delivery.Error}</span>}</div>{(delivery.RequestBody || delivery.ResponseBody) && <Disclosure open={delivery.Test} className="grid gap-1 text-xs"><DisclosureTrigger className="cursor-pointer text-muted-foreground">{t(lang, "wh.deliveryDetails")}</DisclosureTrigger>{delivery.RequestBody && <div className="grid gap-1"><p className="font-medium">{t(lang, "wh.requestBody")}</p><pre className="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-muted p-2 font-mono">{delivery.RequestBody}</pre></div>}{delivery.ResponseBody && <div className="grid gap-1"><p className="font-medium">{t(lang, "wh.responseBody")}</p><pre className="max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-muted p-2 font-mono">{delivery.ResponseBody}</pre></div>}{delivery.BodyTruncated && <p className="text-muted-foreground">{t(lang, "wh.bodyTruncated")}</p>}</Disclosure>}</li>)}</ul> : <p className="text-xs text-muted-foreground">{t(lang, "wh.noDeliveries")}</p>}</div></article>)}</div> : <p className="text-sm text-muted-foreground">{t(lang, "wh.empty")}</p>}
      {data.Items.length > 0 && <p className="text-xs text-muted-foreground">{t(lang, "wh.sig")}</p>}
    </CardContent></Card>
  </main>
}

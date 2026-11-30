import { DateField } from "@/components/date-field"
import { Flash } from "@/components/flash"
import { Crown, Trash2, UserRound } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { translate as t } from "@/i18n"
import { SettingsNav, settingsTitle } from "@/settings/settings-nav"
import { canRemoveMember } from "@/settings/member-actions"
import { useState } from "react"
import type { TeamMembersData } from "@/dashboard/types"

// The pay kind (FIN-26) picks the money field the form carries: an hourly
// rate for tracked time, or a fixed salary per calendar month a run covers.
// The server keeps both amounts and prices by the kind.
function MemberPayForm({ data, member }: { data: TeamMembersData; member: { UserID: number } }) {
  const lang = data.Lang || "en"
  const initial = data.Pay[String(member.UserID)] || { Rate: "", Capacity: 0, Kind: "hourly", Monthly: "" }
  const [kind, setKind] = useState<"hourly" | "monthly">(initial.Kind === "monthly" ? "monthly" : "hourly")
  const salary = kind === "monthly"
  return <form method="post" action="/api/member/pay" className="grid min-w-0 grid-cols-2 items-end gap-2 sm:grid-cols-[minmax(7.5rem,1fr)_minmax(5rem,1fr)_minmax(5rem,1fr)_minmax(5rem,0.8fr)_auto]">
    <input type="hidden" name="csrf_token" value={data.CSRFToken} />
    <input type="hidden" name="user_id" value={member.UserID} />
    <div className="grid gap-1"><Label htmlFor={`kind-${member.UserID}`} className="text-xs">{t(lang, "pay.kindCol")}</Label>
      <Select name="pay_kind" value={kind} onValueChange={value => setKind(value === "monthly" ? "monthly" : "hourly")}>
        <SelectTrigger id={`kind-${member.UserID}`}><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem value="hourly">{t(lang, "pay.kindHourly")}</SelectItem>
          <SelectItem value="monthly">{t(lang, "pay.kindMonthly")}</SelectItem>
        </SelectContent>
      </Select>
    </div>
    <div className="grid gap-1"><Label htmlFor={`pay-${member.UserID}`} className="text-xs">{t(lang, "pay.payCol")}</Label>
      <Input id={`pay-${member.UserID}`} name="hourly_pay" inputMode="decimal" autoComplete="off" defaultValue={initial.Rate} placeholder="0" disabled={salary} />
    </div>
    <div className="grid gap-1"><Label htmlFor={`monthly-${member.UserID}`} className="text-xs">{t(lang, "pay.monthlyCol")}</Label>
      <Input id={`monthly-${member.UserID}`} name="monthly_pay" inputMode="decimal" autoComplete="off" defaultValue={initial.Monthly} placeholder="0" disabled={!salary} />
    </div>
    <div className="grid gap-1"><Label htmlFor={`capacity-${member.UserID}`} className="text-xs">{t(lang, "pay.capCol")}</Label>
      <Input id={`capacity-${member.UserID}`} type="number" name="capacity_minutes" min="0" step="30" defaultValue={initial.Capacity || ""} placeholder="480" />
    </div>
    <Button type="submit" className="col-span-2 justify-center sm:col-span-1 sm:justify-start">{t(lang, "projects.save")}</Button>
    {/* A part-timer's week: the norm, the schedule and the reminders expect
        them on these days only. */}
    {/* The hour of this person for the client when a project has no rate of
        its own: what an agency sells is a role's hour. */}
    <div className="col-span-2 grid gap-1 sm:col-span-2"><Label htmlFor={`bill-${member.UserID}`} className="text-xs">{t(lang, "pay.billRate")}</Label>
      <Input id={`bill-${member.UserID}`} name="bill_rate" inputMode="decimal" autoComplete="off" defaultValue={initial.BillRate} placeholder="0" />
    </div>
    {/* Joining the workspace is not hiring: a salary of the month someone
        starts in is the share from this day. */}
    <div className="col-span-2 grid min-w-0 gap-1 sm:col-span-2"><Label htmlFor={`employed-${member.UserID}`} className="text-xs">{t(lang, "pay.employedFrom")}</Label>
      <DateField id={`employed-${member.UserID}`} name="employed_from" defaultValue={initial.EmployedFrom || ""} />
    </div>
    <fieldset className="col-span-2 flex flex-wrap items-center gap-2 sm:col-span-full">
      <legend className="sr-only">{t(lang, "pay.workDays")}</legend>
      <span className="text-xs text-muted-foreground">{t(lang, "pay.workDays")}</span>
      <input type="hidden" name="work_days_sent" value="1" />
      {["1", "2", "3", "4", "5", "6", "7"].map(day => <label key={day} className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2 py-1 text-xs">
        <input type="checkbox" name="work_day" value={day} defaultChecked={(initial.WorkDays || "12345").includes(day)} className="accent-primary" />{t(lang, `wd.${day}`)}
      </label>)}
    </fieldset>
  </form>
}

export function TeamMembersPage({ data }: { data: TeamMembersData }) {
  const lang = data.Lang || "en"
  return <main className="mx-auto grid w-full max-w-6xl gap-4">
    <h1 className="type-page">{settingsTitle(lang, data.Active)}</h1>
    <SettingsNav active={data.Active} lang={lang} canManage={data.CanManage} />
    <Flash message={data.Flash} ok={data.FlashOK} />
    {/* What a hosted plan bills for: a seat with hours and a seat without are
        two different prices, so the page counts them instead of leaving the
        arithmetic to whoever invoices the workspace (ADM-18). */}
    {/* A page served by an older build has no Seats in it: the count is worth a
        line, not worth crashing the card for. */}
    {data.Seats && <>
      <p className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm">
        <span>{t(lang, "team.seatsWithHours")}: <span className="font-mono tabular-nums">{data.Seats.WithHours}</span></span>
        <span>{t(lang, "team.seatsWithoutHours")}: <span className="font-mono tabular-nums">{data.Seats.WithoutHours}</span></span>
      </p>
      <p className="text-xs text-muted-foreground">{t(lang, "team.seatsHint")}</p>
    </>}
    <Card><CardHeader><CardTitle>{t(lang, "team.members")} ({data.Members.length})</CardTitle></CardHeader><CardContent className="grid divide-y">
      {data.Members.length ? data.Members.map(member => {
        const pay = data.Pay[String(member.UserID)] || { Rate: "", Capacity: 0, Kind: "hourly", Monthly: "", WorkDays: "12345" }
        const ownerLocked = member.Role === "owner" && !data.IsOwner
        return <article key={member.UserID} className="grid min-w-0 gap-3 py-3">
          {/* The pay form has five controls of its own; sharing one row with the name,
              the role and the remove button squeezed it past the card and clipped the
              save button. Identity stays on top, the money gets the whole width. */}
          <div className="flex min-w-0 flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 flex-1"><p className="flex items-center gap-1.5 font-medium"><UserRound className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" /><span className="truncate">{member.Name}</span>{member.UserID === data.User.ID && <span className="shrink-0 text-xs font-normal text-muted-foreground">{t(lang, "team.you")}</span>}</p><p className="truncate text-sm text-muted-foreground" title={member.Email}>{member.Email}</p></div>
          <div>{member.Role === "owner" ? <span className="inline-flex items-center gap-1 rounded-md bg-muted px-2 py-1 text-xs"><Crown className="size-3" aria-hidden="true" />{t(lang, "team.roleOwner")}</span> : data.IsOwner ? <form method="post" action={`/api/team/members/${member.UserID}/role`} className="flex items-center gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Select name="role" defaultValue={member.Role}><SelectTrigger aria-label={t(lang, "team.roleCol")}><SelectValue /></SelectTrigger><SelectContent><SelectItem value="member">{t(lang, "team.roleMember")}</SelectItem><SelectItem value="accountant">{t(lang, "team.roleAccountant")}</SelectItem><SelectItem value="viewer">{t(lang, "team.roleViewer")}</SelectItem><SelectItem value="project_manager">{t(lang, "team.roleProjectManager")}</SelectItem><SelectItem value="admin">{t(lang, "team.roleAdmin")}</SelectItem></SelectContent></Select><Button type="submit" size="sm" variant="outline">{t(lang, "projects.save")}</Button></form> : <span className="text-sm text-muted-foreground">{member.Role === "admin" ? t(lang, "team.roleAdmin") : member.Role === "accountant" ? t(lang, "team.roleAccountant") : member.Role === "viewer" ? t(lang, "team.roleViewer") : member.Role === "project_manager" ? t(lang, "team.roleProjectManager") : t(lang, "team.roleMember")}</span>}</div>
          <div className="flex justify-end">{canRemoveMember(member, data.User, data.IsOwner) && <form method="post" action={`/api/team/members/${member.UserID}/remove`} data-confirm={t(lang, "team.confirmRemove")}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" size="sm" variant="ghost"><Trash2 aria-hidden="true" />{t(lang, "team.remove")}</Button></form>}</div>
          </div>
          {ownerLocked ? <div className="flex flex-wrap gap-x-4 gap-y-1 text-sm"><span>{(pay.Kind || "hourly") === "monthly" ? `${t(lang, "pay.monthlyCol")}: ${pay.Monthly || "0"}` : `${t(lang, "pay.payCol")}: ${pay.Rate || "–"}`}</span><span>{t(lang, "pay.capCol")}: {pay.Capacity || "–"}</span></div> : <MemberPayForm data={data} member={member} />}
        </article>
      }) : <p className="text-sm text-muted-foreground">{t(lang, "team.noMembers")}</p>}
    </CardContent></Card>
    {data.CanManage && data.Former.length > 0 && <Card><CardHeader><CardTitle>{t(lang, "team.formerTitle")} ({data.Former.length})</CardTitle><p className="text-sm text-muted-foreground">{t(lang, "team.formerBlurb")}</p></CardHeader><CardContent className="grid divide-y">
      {data.Former.map(member => <article key={member.UserID} className="flex min-w-0 flex-wrap items-center justify-between gap-3 py-3">
        <div className="min-w-0"><p className="truncate font-medium">{member.Name}</p><p className="truncate text-sm text-muted-foreground">{member.Email}</p><p className="text-xs text-muted-foreground">{t(lang, "team.formerLeft", member.LeftAt)}</p></div>
        <form method="post" action={`/api/team/members/${member.UserID}/return`}><input type="hidden" name="csrf_token" value={data.CSRFToken} /><Button type="submit" size="sm" variant="outline">{t(lang, "team.formerReturn")}</Button></form>
      </article>)}
    </CardContent></Card>}
    {data.IsOwner && data.Members.length > 1 && <Card><CardHeader><CardTitle>{t(lang, "team.transferTitle")}</CardTitle><p className="text-sm text-muted-foreground">{t(lang, "team.transferHint")}</p></CardHeader><CardContent><form method="post" action="/api/team/transfer" data-confirm={t(lang, "team.transferConfirm")} className="flex flex-wrap items-end gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><div className="grid min-w-[12rem] flex-1 gap-1.5"><Label htmlFor="transfer-member">{t(lang, "team.transferPick")}</Label><Select name="user_id" required><SelectTrigger id="transfer-member"><SelectValue placeholder="…" /></SelectTrigger><SelectContent>{data.Members.filter(member => member.UserID !== data.User.ID).map(member => <SelectItem key={member.UserID} value={String(member.UserID)}>{member.Name} ({member.Email})</SelectItem>)}</SelectContent></Select></div><Button type="submit" variant="outline">{t(lang, "team.transferBtn")}</Button></form></CardContent></Card>}
  </main>
}

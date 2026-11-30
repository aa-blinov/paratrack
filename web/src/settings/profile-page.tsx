import { Flash } from "@/components/flash"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Button } from "@/components/ui/button"
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table"
import { translate as t } from "@/i18n"
import { SettingsNav, settingsTitle } from "@/settings/settings-nav"
import type { ProfileData } from "@/dashboard/types"
import { TwoFactorCard } from "@/settings/two-factor-card"

export function ProfilePage({ data }: { data: ProfileData }) {
  const lang = data.Lang || "en"
  return <main className="mx-auto grid w-full max-w-6xl gap-4">
    <h1 className="type-page">{settingsTitle(lang, data.Active)}</h1>
    <SettingsNav active={data.Active} lang={lang} canManage={data.CanManage} />
    <Flash message={data.Flash} ok={data.FlashOK} />
    <Card><CardHeader><CardTitle>{t(lang, "profile.nameCard")}</CardTitle></CardHeader><CardContent>
      <form method="post" action="/api/profile" className="grid max-w-xl gap-3">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="grid gap-1.5"><Label htmlFor="name">{t(lang, "auth.displayName")}</Label><Input id="name" name="name" required minLength={1} defaultValue={data.User.Name} /></div>
        <Button type="submit" className="w-fit">{t(lang, "projects.save")}</Button>
      </form>
    </CardContent></Card>
    <Card><CardHeader><CardTitle>{t(lang, "profile.changeEmail")}</CardTitle><CardDescription>{t(lang, "profile.changeEmailHint")}</CardDescription></CardHeader><CardContent>
      <form method="post" action="/api/profile/email" className="grid max-w-xl gap-3">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="grid gap-1.5"><Label htmlFor="email">{t(lang, "auth.email")}</Label><Input id="email" name="email" type="email" autoComplete="email" required defaultValue={data.User.Email} /></div>
        <div className="grid gap-1.5"><Label htmlFor="email_current_password">{t(lang, "profile.currentPassword")}</Label><Input id="email_current_password" type="password" name="current_password" autoComplete="current-password" required /></div>
        <Button type="submit" className="w-fit">{t(lang, "profile.updateEmail")}</Button>
      </form>
    </CardContent></Card>
    <Card><CardHeader><CardTitle>{t(lang, "profile.changePassword")}</CardTitle></CardHeader><CardContent>
      <form method="post" action="/api/profile/password" className="grid max-w-xl gap-3">
        <input type="hidden" name="csrf_token" value={data.CSRFToken} />
        <div className="grid gap-1.5"><Label htmlFor="current_password">{t(lang, "profile.currentPassword")}</Label><Input id="current_password" type="password" name="current_password" autoComplete="current-password" required /></div>
        <div className="grid gap-1.5"><Label htmlFor="new_password">{t(lang, "auth.newPassword")}</Label><Input id="new_password" type="password" name="new_password" minLength={8} maxLength={72} autoComplete="new-password" required /></div>
        <Button type="submit" className="w-fit">{t(lang, "profile.updatePassword")}</Button>
      </form>
    </CardContent></Card>
    <TwoFactorCard data={data} />
    {/* Read-only: what the workspace has accrued to the viewer, and what has been paid out. */}
    {data.ShowPay !== false && data.Team && data.Team.ID > 0 && <Card><CardHeader><CardTitle>{t(lang, "profile.payTitle")}</CardTitle><CardDescription>{t(lang, "profile.payBlurb")}</CardDescription></CardHeader><CardContent className="grid gap-3">
      {data.Pay?.length ? <>
        <div className="flex flex-wrap gap-x-6 gap-y-1 text-sm">
          <p><span className="text-muted-foreground">{t(lang, "profile.payOpen")}: </span><span className="font-medium tabular-nums">{data.PayOpen}</span></p>
          <p><span className="text-muted-foreground">{t(lang, "profile.payDone")}: </span><span className="font-medium tabular-nums">{data.PayPaid}</span></p>
        </div>
        <div className="overflow-x-auto">
          <Table density="dense" className="min-w-[36rem]">
            <TableHeader><TableRow className="border-b text-left text-muted-foreground">
              <TableHead scope="col" className="px-3 py-2 font-medium">{t(lang, "profile.payRun")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 font-medium">{t(lang, "profile.payPeriod")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "profile.payHours")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "profile.payRate")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 text-right font-medium">{t(lang, "profile.paySum")}</TableHead>
              <TableHead scope="col" className="px-3 py-2 font-medium">{t(lang, "profile.payStatus")}</TableHead>
            </TableRow></TableHeader>
            <TableBody>{data.Pay.map((row, index) => <TableRow key={index} className="border-b last:border-0">
              <TableCell className="px-3 py-2 font-medium">{row.Run}</TableCell>
              <TableCell className="px-3 py-2 whitespace-nowrap">{row.Period}</TableCell>
              <TableCell className="px-3 py-2 text-right tabular-nums">{row.Hours}</TableCell>
              <TableCell className="px-3 py-2 text-right tabular-nums">{row.Rate}</TableCell>
              <TableCell className="px-3 py-2 text-right tabular-nums">{row.Amount}</TableCell>
              <TableCell className="px-3 py-2">{row.Paid ? t(lang, "profile.payStatusPaid") : t(lang, "profile.payStatusOpen")}</TableCell>
            </TableRow>)}</TableBody>
          </Table>
        </div>
      </> : <p className="text-sm text-muted-foreground">{t(lang, "profile.payEmpty")}</p>}
    </CardContent></Card>}
    {/* A member's only way out of a shared workspace; the owner transfers first. */}
    {data.Team && data.Team.ID > 0 && <Card><CardHeader><CardTitle>{t(lang, "profile.teamTitle")}</CardTitle><p className="text-sm text-muted-foreground">{data.Team.Name}</p></CardHeader><CardContent className="grid gap-3">
      <p className="text-sm"><span className="text-muted-foreground">{t(lang, "profile.role")}: </span>{t(lang, `role.${data.Role}`)}</p>
      {data.CanLeave ? <form method="post" action="/api/team/leave" data-confirm={t(lang, "profile.leaveConfirm")} className="grid gap-2"><input type="hidden" name="csrf_token" value={data.CSRFToken} /><p className="text-xs text-muted-foreground">{t(lang, "profile.leaveHint")}</p><Button type="submit" variant="outline" className="w-fit text-destructive">{t(lang, "profile.leave")}</Button></form> : <p className="text-xs text-muted-foreground">{t(lang, "profile.leaveHint")}</p>}
    </CardContent></Card>}
  </main>
}

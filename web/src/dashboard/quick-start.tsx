import { useMemo } from "react"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { ColorMark } from "@/components/color-mark"
import { translate as t } from "@/i18n"
import { quickStartItems, type QuickStartItem } from "./quick-start-model"
import type { Activity, OpenTask, Project, Session } from "./types"

export function QuickStart({ lang, activities, projects, tasks, active, busy, onStart }: {
  lang: string
  activities: Activity[]
  projects: Project[]
  tasks: OpenTask[]
  active: Session[]
  busy: boolean
  onStart: (activityID: number) => void
}) {
  const items = useMemo(() => quickStartItems(activities, projects, tasks, active), [activities, projects, tasks, active])
  if (!items.tasks.length && !items.activities.length) return null

  const row = (item: QuickStartItem) => <DropdownMenuItem
    key={item.key}
    disabled={busy || item.disabled}
    className="min-h-12 items-start"
    onSelect={() => { if (!item.disabled) onStart(item.activityID) }}
  >
    <ColorMark color={item.color || "transparent"} className="mt-2" />
    <span className="grid min-w-0 gap-0.5">
      <span className="truncate font-medium">{item.title}</span>
      <span className="truncate text-xs text-muted-foreground">
        {item.projectName}{item.state ? `, ${t(lang, item.state === "paused" ? "dash.timerPaused" : "dash.timerRunning")}` : ""}
      </span>
    </span>
  </DropdownMenuItem>

  return <DropdownMenu>
    <DropdownMenuTrigger asChild><Button type="button" variant="outline" size="sm" disabled={busy} data-quick-start>{t(lang, "dash.quickStart")}</Button></DropdownMenuTrigger>
    <DropdownMenuContent align="start" className="max-h-[min(70svh,32rem)] w-72 max-w-[calc(100vw-2rem)] overflow-y-auto">
      {!!items.tasks.length && <>
        <DropdownMenuLabel>{t(lang, "dash.quickTasks")}</DropdownMenuLabel>
        {items.tasks.map(row)}
      </>}
      {!!items.tasks.length && !!items.activities.length && <DropdownMenuSeparator />}
      {!!items.activities.length && <>
        <DropdownMenuLabel>{t(lang, "dash.quickActivities")}</DropdownMenuLabel>
        {items.activities.map(row)}
      </>}
    </DropdownMenuContent>
  </DropdownMenu>
}

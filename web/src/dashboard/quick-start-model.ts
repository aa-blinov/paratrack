import type { Activity, OpenTask, Project, Session } from "./types"

export type QuickStartItem = {
  key: string
  activityID: number
  title: string
  projectName: string
  color: string
  disabled: boolean
  state: "running" | "paused" | null
}

export type QuickStartItems = {
  tasks: QuickStartItem[]
  activities: QuickStartItem[]
}

export function quickStartItems(activities: Activity[], projects: Project[], tasks: OpenTask[], active: Session[]): QuickStartItems {
  const projectNames = new Map(projects.map(project => [project.ID, project.Name]))
  const projectColors = new Map(projects.map(project => [project.ID, project.Color]))
  const activityNames = new Map(activities.map(activity => [activity.ID, activity]))
  const activeStates = new Map(active.map(session => [session.ActivityID, session.Paused ? "paused" as const : "running" as const]))
  const byProjectThenTitle = (left: QuickStartItem, right: QuickStartItem) =>
    left.projectName.localeCompare(right.projectName, "ru") || left.title.localeCompare(right.title, "ru")

  const taskItems = tasks.flatMap(task => {
    if (!task.ActivityID) return []
    const state = activeStates.get(task.ActivityID) ?? null
    const activity = activityNames.get(task.ActivityID)
    return [{
      key: `task:${task.ID}`,
      activityID: task.ActivityID,
      title: task.Title,
      projectName: task.ProjectName || projectNames.get(task.ProjectID) || "",
      color: activity?.Color || projectColors.get(task.ProjectID) || "",
      disabled: Boolean(state),
      state,
    }]
  })

  const activityItems = activities.flatMap(activity => {
    if (activity.Archived || !activity.ProjectID) return []
    const state = activeStates.get(activity.ID) ?? null
    return [{
      key: `activity:${activity.ID}`,
      activityID: activity.ID,
      title: activity.Name,
      projectName: projectNames.get(activity.ProjectID) || "",
      color: activity.Color || projectColors.get(activity.ProjectID) || "",
      disabled: Boolean(state),
      state,
    }]
  })

  return {
    tasks: taskItems.sort(byProjectThenTitle),
    activities: activityItems.sort(byProjectThenTitle),
  }
}

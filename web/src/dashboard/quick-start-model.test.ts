import { describe, expect, it } from "vitest"
import { quickStartItems } from "./quick-start-model"
import type { Activity, OpenTask, Project, Session } from "./types"

const projects: Project[] = [
  { ID: 1, Slug: "client", Name: "Client", Color: "#111", Archived: false, Billable: true },
  { ID: 2, Slug: "personal", Name: "Personal", Color: "#222", Archived: false, Billable: false },
]
const activities: Activity[] = [
  { ID: 10, Name: "Design", Color: "#333", ProjectID: 1, Archived: false },
  { ID: 11, Name: "Reading", Color: "#444", ProjectID: 0, Archived: false },
  { ID: 12, Name: "Old", Color: "#555", ProjectID: 1, Archived: true },
]
const tasks: OpenTask[] = [
  { ID: 20, Title: "Task", ProjectID: 1, ProjectName: "Client", ActivityID: 10 },
  { ID: 21, Title: "No activity", ProjectID: 1, ProjectName: "Client", ActivityID: 0 },
]
const active: Session[] = [{
  ID: 1, ActivityID: 10, ActivityName: "Design", Color: "#333", ProjectID: 1,
  ProjectName: "Client", ProjectColor: "#111", ProjectSlug: "client", StartISO: "",
  ResumeISO: "", Clock: "", StartLocal: "", EndLocal: "", Duration: "", DurationSecs: 0,
  DurationInput: "", AccumulatedSeconds: 0, Paused: true, Note: "", Tags: [],
}]

describe("dashboard quick start", () => {
  it("offers project activities and task activities, not uncategorised or archived ones", () => {
    const items = quickStartItems(activities, projects, tasks, [])
    expect(items.tasks.map(item => item.activityID)).toEqual([10])
    expect(items.activities.map(item => item.activityID)).toEqual([10])
  })

  it("disables an activity that already has an open timer", () => {
    const items = quickStartItems(activities, projects, tasks, active)
    expect(items.tasks[0]).toMatchObject({ activityID: 10, disabled: true, state: "paused" })
    expect(items.activities[0]).toMatchObject({ activityID: 10, disabled: true, state: "paused" })
  })

  it("sorts by project and title", () => {
    const items = quickStartItems([
      ...activities,
      { ID: 13, Name: "Alpha", Color: "#666", ProjectID: 2, Archived: false },
    ], projects, [], [])
    expect(items.activities.map(item => item.title)).toEqual(["Design", "Alpha"])
  })
})

// The load note of a person's week. Overload comes first, so a person is never both
// overloaded and idle. Idle is strictly under half of a positive available time: exactly
// half is a normal week, and a zero norm has no load to judge.
//
// «Простой» used to look at the plan alone, so a person with 37 h 44 min of tracked time
// out of 40 h of capacity was labelled idle for having no plan lines. The note now reads
// the larger of the plan and the fact: a week that is worked is not a week that is idle.
export type LoadState = "overload" | "idle" | null

export function loadState(planned: number, available: number, tracked = 0): LoadState {
  if (planned > available) return "overload"
  const load = Math.max(planned, tracked)
  if (available > 0 && load * 2 < available) return "idle"
  return null
}

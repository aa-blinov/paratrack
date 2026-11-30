package reportstats

import (
	"github.com/aa-blinov/paratrack/internal/appmodel"
	"math"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

func TestSummarizeTotalsSharesAndStableOrdering(t *testing.T) {
	start := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	active := []appmodel.ActiveSession{
		sessionForStats("Alpha", 2, start, end, 3600),
		sessionForStats("Zulu", 2, start, end, 1800),
		sessionForStats("Alpha", 2, start, end, 1800),
		sessionForStats("Misc", 0, start, end, 1800),
	}
	projects := map[int64]model.Project{
		2: {ID: 2, Name: "Client work", Slug: "client-work", Color: "#123456"},
	}

	got, err := Summarize(active, projects, start, end, end, "Uncategorized")
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalSeconds != 9000 {
		t.Fatalf("TotalSeconds = %d, want 9000", got.TotalSeconds)
	}
	if len(got.Activities) != 3 {
		t.Fatalf("activity count = %d, want 3", len(got.Activities))
	}
	if got.Activities[0].Name != "Alpha" || got.Activities[0].Seconds != 5400 || got.Activities[0].Share != 60 {
		t.Fatalf("first activity = %#v, want Alpha at 5400 seconds and 60%%", got.Activities[0])
	}
	if got.Activities[1].Name != "Misc" || got.Activities[2].Name != "Zulu" {
		t.Fatalf("tied activities = %q, %q, want alphabetical order", got.Activities[1].Name, got.Activities[2].Name)
	}
	if len(got.Projects) != 2 || got.Projects[0].ID != 2 || got.Projects[1].ID != 0 {
		t.Fatalf("project order = %#v, want project 2 then uncategorized", got.Projects)
	}
	project := got.Projects[0]
	if project.Name != "Client work" || project.Slug != "client-work" || project.Color != "#123456" || project.Seconds != 7200 {
		t.Fatalf("project summary = %#v", project)
	}
	if math.Abs(project.Share-80) > 0.000001 {
		t.Fatalf("project share = %v, want 80%%", project.Share)
	}
	if got.Projects[1].Name != "Uncategorized" || got.Projects[1].Color != "#9ca3af" || math.Abs(got.Projects[1].Share-20) > 0.000001 {
		t.Fatalf("uncategorized summary = %#v", got.Projects[1])
	}
	if len(project.Activities) != 2 || project.Activities[0].Name != "Alpha" || project.Activities[1].Name != "Zulu" {
		t.Fatalf("project activities = %#v, want Alpha then Zulu", project.Activities)
	}
}

func TestSummarizeEmptyInputHasNoBreakdowns(t *testing.T) {
	got, err := Summarize(nil, nil, time.Time{}, time.Time{}, time.Time{}, "Uncategorized")
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalSeconds != 0 || len(got.Activities) != 0 || len(got.Projects) != 0 {
		t.Fatalf("empty summary = %#v", got)
	}
}

func TestHourlyGraphSplitsTrackedMinutesAcrossHourBuckets(t *testing.T) {
	location := time.FixedZone("user", 2*60*60)
	from := time.Date(2026, time.June, 1, 0, 0, 0, 0, location)
	start := time.Date(2026, time.June, 1, 10, 30, 0, 0, location)
	end := time.Date(2026, time.June, 1, 13, 45, 0, 0, location)
	tracked := int(end.Sub(start).Seconds())

	got, err := HourlyGraph([]appmodel.ActiveSession{
		sessionForStats("Focus", 0, start, end, tracked),
	}, from, from.AddDate(0, 0, 1), end)
	if err != nil {
		t.Fatalf("HourlyGraph() error = %v", err)
	}
	if got.TotalSeconds != tracked || len(got.Series) != 1 {
		t.Fatalf("HourlyGraph() total/series = %d/%d", got.TotalSeconds, len(got.Series))
	}
	series := got.Series[0]
	if series.Name != "Focus" || series.TotalMinutes != 195 {
		t.Fatalf("series summary = %#v", series)
	}
	for hour, want := range map[int]int{10: 30, 11: 60, 12: 60, 13: 45} {
		if series.HourMinutes[hour] != want {
			t.Errorf("hour %d = %d minutes, want %d", hour, series.HourMinutes[hour], want)
		}
	}
}

func TestHourlyGraphUsesLocalHourAndStableSeriesOrder(t *testing.T) {
	location := time.FixedZone("user", 3*60*60)
	from := time.Date(2026, time.June, 1, 0, 0, 0, 0, location)
	start := time.Date(2026, time.June, 1, 14, 0, 0, 0, location)
	end := start.Add(time.Hour)
	sessions := []appmodel.ActiveSession{
		sessionForStats("Zulu", 0, start, end, 3600),
		sessionForStats("Alpha", 0, start, end, 3600),
	}

	got, err := HourlyGraph(sessions, from, from.AddDate(0, 0, 1), end)
	if err != nil {
		t.Fatalf("HourlyGraph() error = %v", err)
	}
	if len(got.Series) != 2 || got.Series[0].Name != "Alpha" || got.Series[1].Name != "Zulu" {
		t.Fatalf("series ordering = %#v, want Alpha then Zulu", got.Series)
	}
	if got.Series[0].HourMinutes[14] != 60 {
		t.Fatalf("local hour bucket = %d, want 60 minutes at hour 14", got.Series[0].HourMinutes[14])
	}
}

func sessionForStats(activity string, projectID int64, start, end time.Time, seconds int) appmodel.ActiveSession {
	return appmodel.ActiveSession{
		Session:  model.Session{StartAt: start, EndAt: &end, AccumulatedSeconds: seconds},
		Activity: model.Activity{Name: activity, ProjectID: projectID},
	}
}

// A running timer used to be skipped, so «По часам» drew nothing for the
// hour on the clock. It counts up to now, like every other total.
func TestHourlyGraphCountsRunningTimer(t *testing.T) {
	now := time.Date(2026, 10, 15, 12, 30, 0, 0, time.UTC)
	from := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	resume := now.Add(-30 * time.Minute)
	running := appmodel.ActiveSession{
		Session:  model.Session{StartAt: resume, LastResumeAt: &resume},
		Activity: model.Activity{Name: "Вёрстка"},
	}
	graph, err := HourlyGraph([]appmodel.ActiveSession{running}, from, now, now)
	if err != nil {
		t.Fatal(err)
	}
	if graph.TotalSeconds != 1800 {
		t.Fatalf("running timer total = %d, want 1800", graph.TotalSeconds)
	}
}

func TestPriceProjectsUsesEachRateAndKeepsCurrenciesApart(t *testing.T) {
	rate := 350000 // 3 500,00 ₽ an hour
	dollars := 5000
	summary := StatsSummary{
		TotalSeconds: 10800,
		Projects: []ProjectStats{
			{ID: 1, Name: "Romashka", Seconds: 7200},
			{ID: 2, Name: "Overseas", Seconds: 3600},
			{ID: 3, Name: "No rate", Seconds: 3600},
			{ID: 0, Name: "Uncategorized", Seconds: 600},
		},
	}
	projects := map[int64]model.Project{
		1: {ID: 1, Billable: true, BillableRateCents: &rate},
		2: {ID: 2, Billable: true, BillableRateCents: &dollars},
		3: {ID: 3},
	}
	currencies := map[int64]string{2: "USD"}

	if err := PriceProjects(&summary, projects, currencies, "RUB", nil); err != nil {
		t.Fatal(err)
	}
	if got := summary.Projects[0]; !got.Priced || got.AmountCents != 700000 || got.Currency != "RUB" {
		t.Fatalf("first project = %#v, want 7000.00 RUB", got)
	}
	if got := summary.Projects[1]; !got.Priced || got.AmountCents != 5000 || got.Currency != "USD" {
		t.Fatalf("second project = %#v, want 50.00 USD", got)
	}
	// A project without a rate and uncategorized time are counted, not
	// priced: a zero there would read as work done for free.
	if summary.Projects[2].Priced || summary.Projects[3].Priced || summary.Unpriced != 2 {
		t.Fatalf("unpriced = %d, projects = %#v", summary.Unpriced, summary.Projects[2:])
	}
	if summary.Amounts["RUB"] != 700000 || summary.Amounts["USD"] != 5000 {
		t.Fatalf("amounts = %v, want 700000 RUB and 5000 USD", summary.Amounts)
	}
}

func TestPriceProjectsAppliesTheRoundingRule(t *testing.T) {
	rate := 60000 // 600,00 ₽ an hour
	summary := StatsSummary{Projects: []ProjectStats{{ID: 1, Name: "Romashka", Seconds: 30 * 60}}}
	projects := map[int64]model.Project{1: {ID: 1, Billable: true, BillableRateCents: &rate}}
	round := func(seconds int) int { return money.RoundBilledSeconds(seconds, 60, "up") }

	if err := PriceProjects(&summary, projects, nil, "RUB", round); err != nil {
		t.Fatal(err)
	}
	// Half an hour rounded up to the hour is one hour at 600,00 ₽.
	if got := summary.Projects[0].AmountCents; got != 60000 {
		t.Fatalf("amount = %d, want 60000", got)
	}
}

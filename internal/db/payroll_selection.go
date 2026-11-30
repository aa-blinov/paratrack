package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

type payrollWindow struct {
	start time.Time
	end   time.Time
}

type payrollComputation struct {
	lines       []PayrollLine
	overlaps    []PayrollRun
	paidRuns    []PayrollRun
	weeks       []appmodel.PayrollPreviewWeek
	weekly      map[int64]map[time.Time]int
	paidSeconds int
	paidAmount  int
	fingerprint string
	excluded    map[time.Time]bool
	included    []time.Time
	windows     []payrollWindow
}

// PreviewPayrollSelection and draft creation share this computation. A preview
// therefore cannot quietly price a paid member-week that creation would drop.
func (d *DB) PreviewPayrollSelection(ctx context.Context, request appmodel.PayrollPreviewRequest) (appmodel.PayrollPreview, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return appmodel.PayrollPreview{}, err
	}
	defer func() { _ = tx.Rollback() }()
	computed, err := computePayrollSelection(ctx, tx, request, false)
	if err != nil {
		return appmodel.PayrollPreview{}, err
	}
	return appmodel.PayrollPreview{
		Lines: computed.lines, Overlaps: computed.overlaps, PaidRuns: computed.paidRuns,
		Weeks: computed.weeks, PaidSeconds: computed.paidSeconds, PaidAmount: computed.paidAmount,
		Fingerprint: computed.fingerprint,
	}, nil
}

func computePayrollSelection(ctx context.Context, q payrollQueryer, request appmodel.PayrollPreviewRequest, lockSessions bool) (payrollComputation, error) {
	var out payrollComputation
	if request.TeamID <= 0 || request.Start.IsZero() || !request.End.After(request.Start) || request.Now.IsZero() {
		return out, ErrInvalidPayrollQuery
	}
	loc, weekStart, err := payrollWeekCalendar(ctx, q, request.TeamID)
	if err != nil {
		return out, err
	}
	out.excluded, err = normalizeExcludedPayrollWeeks(request.Start, request.End, request.ExcludedWeeks, loc, weekStart)
	if err != nil {
		return out, err
	}
	out.included, out.weeks = payrollWeeks(request.Start, request.End, out.excluded, loc, weekStart)
	windows := payrollWindows(request.Start, request.End, out.excluded, loc, weekStart)
	out.windows = windows
	userFilter := makeUserFilter(request.UserIDs)
	paid, paidRuns, err := loadPaidPayrollWeeks(ctx, q, request.TeamID, request.Start, request.End, userFilter, loc, weekStart)
	if err != nil {
		return out, err
	}
	out.paidRuns = paidRuns
	out.lines, out.weekly, err = buildPayrollLinesSelected(ctx, q, request.TeamID, request.Start, request.End, lockSessions, request.Now, payrollBuildOptions{
		windows: windows, excluded: out.excluded, paid: paid, approvedOnly: true,
		loc: loc, weekStart: weekStart,
	})
	if err != nil {
		return out, err
	}
	if len(userFilter) > 0 {
		kept := out.lines[:0]
		for _, line := range out.lines {
			if userFilter[line.UserID] {
				kept = append(kept, line)
			}
		}
		out.lines = kept
	}
	out.overlaps, err = selectedPayrollOverlaps(ctx, q, request.TeamID, request.Start, request.End, windows, userFilter)
	if err != nil {
		return out, err
	}
	out.paidSeconds, out.paidAmount, err = paidPayrollTotals(ctx, q, paidRuns, userFilter, request.Start, request.End)
	if err != nil {
		return out, err
	}
	for i := range out.weeks {
		for userID := range paid {
			if len(userFilter) == 0 || userFilter[userID] {
				if paid[userID][out.weeks[i].Start] {
					out.weeks[i].PaidUsers++
				}
			}
		}
	}
	out.fingerprint = payrollSelectionFingerprint(out)
	return out, nil
}

func payrollWeekCalendar(ctx context.Context, q payrollQueryer, teamID int64) (*time.Location, string, error) {
	loc, err := workspaceZone(ctx, q, teamID)
	if err != nil {
		return nil, "", err
	}
	var weekStart string
	if err := q.QueryRowContext(ctx, `SELECT week_start FROM teams WHERE id = ?`, teamID).Scan(&weekStart); err != nil {
		return nil, "", err
	}
	if weekStart == "" {
		weekStart = "mon"
	}
	return loc, weekStart, nil
}

func payrollWeekStart(at time.Time, loc *time.Location, weekStart string) time.Time {
	local := at.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	offset := (int(day.Weekday()) + 6) % 7
	if weekStart == "sun" {
		offset = (int(day.Weekday()) + 7) % 7
	}
	return day.AddDate(0, 0, -offset)
}

func normalizeExcludedPayrollWeeks(start, end time.Time, weeks []time.Time, loc *time.Location, weekStart string) (map[time.Time]bool, error) {
	out := map[time.Time]bool{}
	for _, week := range weeks {
		if week.IsZero() {
			return nil, appmodel.ErrInvalidPayrollWeek
		}
		normalized := payrollWeekStart(week, loc, weekStart)
		if !normalized.AddDate(0, 0, 7).After(start) || !normalized.Before(end) {
			return nil, appmodel.ErrInvalidPayrollWeek
		}
		out[normalized] = true
	}
	return out, nil
}

func payrollWeeks(start, end time.Time, excluded map[time.Time]bool, loc *time.Location, weekStart string) ([]time.Time, []appmodel.PayrollPreviewWeek) {
	first := payrollWeekStart(start, loc, weekStart)
	last := payrollWeekStart(end.Add(-time.Nanosecond), loc, weekStart)
	var included []time.Time
	var weeks []appmodel.PayrollPreviewWeek
	for week := first; !week.After(last); week = week.AddDate(0, 0, 7) {
		keep := !excluded[week]
		weeks = append(weeks, appmodel.PayrollPreviewWeek{Start: week, Included: keep})
		if keep {
			included = append(included, week)
		}
	}
	return included, weeks
}

func payrollWindows(start, end time.Time, excluded map[time.Time]bool, loc *time.Location, weekStart string) []payrollWindow {
	_, weeks := payrollWeeks(start, end, excluded, loc, weekStart)
	out := make([]payrollWindow, 0, len(weeks))
	for _, week := range weeks {
		if !week.Included {
			continue
		}
		from := week.Start
		if from.Before(start) {
			from = start
		}
		to := week.Start.AddDate(0, 0, 7)
		if to.After(end) {
			to = end
		}
		if to.After(from) {
			out = append(out, payrollWindow{start: from, end: to})
		}
	}
	return out
}

func loadPaidPayrollWeeks(ctx context.Context, q payrollQueryer, teamID int64, start, end time.Time, userFilter map[int64]bool, loc *time.Location, weekStart string) (map[int64]map[time.Time]bool, []PayrollRun, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, team_id, number, period_start, period_end, status, notes,
		        COALESCE(NULLIF(currency, ''), (SELECT t.currency FROM teams t WHERE t.id = payroll_runs.team_id), 'RUB'), created_at, paid_on
		 FROM payroll_runs WHERE team_id = ? AND status = 'paid' AND period_start < ? AND ? < period_end
		 ORDER BY period_start, id`, teamID, FormatTime(end), FormatTime(start))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var runs []PayrollRun
	for rows.Next() {
		run, err := scanPayrollRun(rows)
		if err != nil {
			return nil, nil, err
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	paid := map[int64]map[time.Time]bool{}
	var relevant []PayrollRun
	for _, run := range runs {
		users := map[int64]map[time.Time]bool{}
		hasWeekly, err := loadStoredPayrollWeeks(ctx, q, run.ID, start, end, userFilter, users)
		if err != nil {
			return nil, nil, err
		}
		if !hasWeekly {
			if err := loadLegacyPayrollWeeks(ctx, q, run, start, end, userFilter, loc, weekStart, users); err != nil {
				return nil, nil, err
			}
		}
		if len(users) == 0 {
			continue
		}
		relevant = append(relevant, run)
		for userID, weeks := range users {
			if paid[userID] == nil {
				paid[userID] = map[time.Time]bool{}
			}
			for week := range weeks {
				paid[userID][week] = true
			}
		}
	}
	return paid, relevant, nil
}

func loadStoredPayrollWeeks(ctx context.Context, q payrollQueryer, runID int64, start, end time.Time, userFilter map[int64]bool, out map[int64]map[time.Time]bool) (bool, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT week_start, user_id FROM payroll_run_weeks WHERE run_id = ? AND user_id > 0 AND seconds > 0 ORDER BY week_start, user_id`, runID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var raw string
		var userID int64
		if err := rows.Scan(&raw, &userID); err != nil {
			return false, err
		}
		found = true
		if len(userFilter) > 0 && !userFilter[userID] {
			continue
		}
		week, err := ParseTime(raw)
		if err != nil {
			return false, err
		}
		if !week.AddDate(0, 0, 7).After(start) || !week.Before(end) {
			continue
		}
		if out[userID] == nil {
			out[userID] = map[time.Time]bool{}
		}
		out[userID][week] = true
	}
	return found, rows.Err()
}

func loadLegacyPayrollWeeks(ctx context.Context, q payrollQueryer, run PayrollRun, start, end time.Time, userFilter map[int64]bool, loc *time.Location, weekStart string, out map[int64]map[time.Time]bool) error {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT user_id FROM payroll_lines WHERE run_id = ? AND seconds > 0 ORDER BY user_id`, run.ID)
	if err != nil {
		return err
	}
	var users []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			rows.Close()
			return err
		}
		if len(userFilter) == 0 || userFilter[userID] {
			users = append(users, userID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	from := run.PeriodStart.In(loc)
	if from.Before(start) {
		from = start
	}
	to := run.PeriodEnd.In(loc)
	if to.After(end) {
		to = end
	}
	for week := payrollWeekStart(from, loc, weekStart); week.Before(to); week = week.AddDate(0, 0, 7) {
		for _, userID := range users {
			if out[userID] == nil {
				out[userID] = map[time.Time]bool{}
			}
			out[userID][week] = true
		}
	}
	return nil
}

func selectedPayrollOverlaps(ctx context.Context, q payrollQueryer, teamID int64, start, end time.Time, windows []payrollWindow, userFilter map[int64]bool) ([]PayrollRun, error) {
	byID := map[int64]bool{}
	var out []PayrollRun
	for _, window := range windows {
		runs, err := payrollOverlapsFor(ctx, q, teamID, window.start, window.end, userFilter, false)
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			// Paid member-weeks are already removed from pricing. Keeping the
			// paid run here would ask for a confirmation to do what the store
			// deliberately refuses: pay those hours twice.
			if run.Status == "paid" || byID[run.ID] {
				continue
			}
			byID[run.ID] = true
			out = append(out, run)
		}
	}
	salaried, err := salaryOverlapsFor(ctx, q, teamID, start, end, userFilter, false)
	if err != nil {
		return nil, err
	}
	for _, run := range salaried {
		if !byID[run.ID] {
			byID[run.ID] = true
			out = append(out, run)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PeriodStart.Equal(out[j].PeriodStart) {
			return out[i].ID < out[j].ID
		}
		return out[i].PeriodStart.Before(out[j].PeriodStart)
	})
	return out, nil
}

func paidPayrollTotals(ctx context.Context, q payrollQueryer, runs []PayrollRun, userFilter map[int64]bool, start, end time.Time) (int, int, error) {
	seconds, amount := 0, 0
	for _, run := range runs {
		stored, runSeconds, runAmount, err := storedPayrollTotals(ctx, q, run.ID, userFilter, start, end)
		if err != nil {
			return 0, 0, err
		}
		if stored {
			seconds, err = addPayrollInt(seconds, runSeconds)
			if err != nil {
				return 0, 0, err
			}
			amount, err = addPayrollCents(amount, runAmount)
			if err != nil {
				return 0, 0, err
			}
			continue
		}
		if !run.PeriodStart.Before(start) && !run.PeriodEnd.After(end) {
			rows, err := q.QueryContext(ctx, `SELECT user_id, seconds, amount_cents FROM payroll_lines WHERE run_id = ? AND kind <> ?`, run.ID, model.PayrollLineAdjustment)
			if err != nil {
				return 0, 0, err
			}
			for rows.Next() {
				var userID, lineSeconds, lineAmount int
				if err := rows.Scan(&userID, &lineSeconds, &lineAmount); err != nil {
					rows.Close()
					return 0, 0, err
				}
				if len(userFilter) == 0 || userFilter[int64(userID)] {
					seconds, err = addPayrollInt(seconds, lineSeconds)
					if err != nil {
						rows.Close()
						return 0, 0, err
					}
					amount, err = addPayrollCents(amount, lineAmount)
					if err != nil {
						rows.Close()
						return 0, 0, err
					}
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return 0, 0, err
			}
			if err := rows.Close(); err != nil {
				return 0, 0, err
			}
			continue
		}
	}
	return seconds, amount, nil
}

func storedPayrollTotals(ctx context.Context, q payrollQueryer, runID int64, userFilter map[int64]bool, start, end time.Time) (bool, int, int, error) {
	rows, err := q.QueryContext(ctx, `SELECT user_id, seconds, amount_cents FROM payroll_run_weeks WHERE run_id = ? AND user_id > 0 AND week_start < ? AND ? < week_start::timestamp + interval '7 days' ORDER BY user_id, week_start`, runID, FormatTime(end), FormatTime(start))
	if err != nil {
		return false, 0, 0, err
	}
	defer rows.Close()
	found := false
	seconds, amount := 0, 0
	for rows.Next() {
		var userID, lineSeconds, lineAmount int
		if err := rows.Scan(&userID, &lineSeconds, &lineAmount); err != nil {
			return false, 0, 0, err
		}
		found = true
		if len(userFilter) > 0 && !userFilter[int64(userID)] {
			continue
		}
		var err error
		seconds, err = addPayrollInt(seconds, lineSeconds)
		if err != nil {
			return false, 0, 0, err
		}
		amount, err = addPayrollCents(amount, lineAmount)
		if err != nil {
			return false, 0, 0, err
		}
	}
	return found, seconds, amount, rows.Err()
}

func payrollSelectionFingerprint(value payrollComputation) string {
	fp := sha256.New()
	lines := append([]PayrollLine(nil), value.lines...)
	sort.Slice(lines, func(i, j int) bool {
		if lines[i].UserID == lines[j].UserID {
			return lines[i].Label < lines[j].Label
		}
		return lines[i].UserID < lines[j].UserID
	})
	for _, line := range lines {
		fmt.Fprintf(fp, "l:%d:%s:%d:%d:%d:%s;", line.UserID, line.Label, line.Seconds, line.RateCents, line.AmountCents, line.Kind)
	}
	for _, week := range value.weeks {
		fmt.Fprintf(fp, "w:%s:%t:%d;", week.Start.Format(time.RFC3339), week.Included, week.PaidUsers)
	}
	for _, run := range value.overlaps {
		fmt.Fprintf(fp, "o:%d:%s;", run.ID, run.Status)
	}
	for _, run := range value.paidRuns {
		fmt.Fprintf(fp, "p:%d:%d:%d;", run.ID, value.paidSeconds, value.paidAmount)
	}
	return hex.EncodeToString(fp.Sum(nil)[:12])
}

func storedPayrollIncludedWeeks(ctx context.Context, q payrollQueryer, runID int64, start, end time.Time) ([]time.Time, bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT week_start FROM payroll_run_weeks WHERE run_id = ? AND user_id = 0 ORDER BY week_start`, runID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, false, err
		}
		week, err := ParseTime(raw)
		if err != nil {
			return nil, false, err
		}
		if week.AddDate(0, 0, 7).After(start) && week.Before(end) {
			out = append(out, week)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return out, len(out) > 0, nil
}

func storePayrollWeeksTx(ctx context.Context, tx *Tx, runID int64, included []time.Time, lines []PayrollLine, weekly map[int64]map[time.Time]int) error {
	for _, week := range included {
		// A zero-user marker distinguishes a new run that deliberately paid
		// nobody in this week from a legacy run whose weeks were never kept.
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO payroll_run_weeks (run_id, week_start, user_id, seconds, amount_cents) VALUES (?, ?, 0, 0, 0)`, runID, FormatTime(week)); err != nil {
			return err
		}
	}
	for _, line := range lines {
		if line.Seconds <= 0 {
			continue
		}
		byWeek := weekly[line.UserID]
		weeks := make([]time.Time, 0, len(byWeek))
		for week := range byWeek {
			weeks = append(weeks, week)
		}
		sort.Slice(weeks, func(i, j int) bool { return weeks[i].Before(weeks[j]) })
		parts := make([]int, len(weeks))
		for i, week := range weeks {
			parts[i] = byWeek[week]
		}
		amounts, err := allocatePayrollCents(line.AmountCents, parts)
		if err != nil {
			return err
		}
		for i, week := range weeks {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO payroll_run_weeks (run_id, week_start, user_id, seconds, amount_cents) VALUES (?, ?, ?, ?, ?)`,
				runID, FormatTime(week), line.UserID, parts[i], amounts[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func addPayrollInt(a, b int) (int, error) {
	if a > int(^uint(0)>>1)-b {
		return 0, model.ErrSessionDurationOverflow
	}
	return a + b, nil
}

func addPayrollCents(a, b int) (int, error) {
	if a > int(^uint(0)>>1)-b {
		return 0, model.ErrInvoiceTotal
	}
	return a + b, nil
}

func allocatePayrollCents(total int, parts []int) ([]int, error) {
	out := make([]int, len(parts))
	sum := 0
	for _, part := range parts {
		var err error
		sum, err = addPayrollInt(sum, part)
		if err != nil {
			return nil, err
		}
	}
	if sum == 0 {
		if total != 0 {
			return nil, errors.New("payroll amount without seconds")
		}
		return out, nil
	}
	allocated := 0
	remainders := make([]struct{ index, remainder int }, 0, len(parts))
	for i, part := range parts {
		numerator := new(big.Int).Mul(big.NewInt(int64(total)), big.NewInt(int64(part)))
		quotient, remainder := new(big.Int), new(big.Int)
		quotient.QuoRem(numerator, big.NewInt(int64(sum)), remainder)
		if !quotient.IsInt64() || !remainder.IsInt64() {
			return nil, model.ErrInvoiceTotal
		}
		share := int(quotient.Int64())
		out[i] = share
		allocated += share
		remainders = append(remainders, struct{ index, remainder int }{i, int(remainder.Int64())})
	}
	sort.SliceStable(remainders, func(i, j int) bool { return remainders[i].remainder > remainders[j].remainder })
	for i := 0; i < total-allocated; i++ {
		out[remainders[i%len(remainders)].index]++
	}
	return out, nil
}

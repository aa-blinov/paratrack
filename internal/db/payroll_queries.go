package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// ListPayrollRuns returns the team's pay runs, newest first.
func (d *DB) ListPayrollRuns(ctx context.Context, query appmodel.PayrollRunListQuery) ([]PayrollRun, error) {
	if query.TeamID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT id, team_id, number, period_start, period_end, status, notes, COALESCE(NULLIF(currency, ''), (SELECT t.currency FROM teams t WHERE t.id = payroll_runs.team_id), 'RUB'), created_at, paid_on
		 FROM payroll_runs WHERE team_id = ? ORDER BY created_at DESC`, query.TeamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PayrollRun
	for rows.Next() {
		r, err := scanPayrollRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListPayrollRunDetails loads a team's runs and immutable lines in one query.
func (d *DB) ListPayrollRunDetails(ctx context.Context, query appmodel.PayrollRunListQuery) ([]appmodel.PayrollRunDetails, error) {
	if query.TeamID <= 0 {
		return nil, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT r.id, r.team_id, r.number, r.period_start, r.period_end, r.status, r.notes,
		        COALESCE(NULLIF(r.currency, ''), (SELECT t.currency FROM teams t WHERE t.id = r.team_id), 'RUB'), r.created_at,
		        l.id, l.run_id, l.user_id, l.label, l.seconds, l.rate_cents, l.amount_cents, l.kind
		 FROM payroll_runs r
		 LEFT JOIN payroll_lines l ON l.run_id = r.id
		 WHERE r.team_id = ?
		 ORDER BY r.created_at DESC, r.id DESC, COALESCE((SELECT MIN(x.label) FROM payroll_lines x WHERE x.run_id = l.run_id AND x.user_id = l.user_id AND x.kind <> 'adjustment'), (SELECT MIN(NULLIF(split_part(x.label, ' — ', 1), '')) FROM payroll_lines x WHERE x.run_id = l.run_id AND x.user_id = l.user_id), (SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = l.user_id)), l.user_id, (l.kind = 'adjustment'), l.id`, query.TeamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPayrollRunDetails(rows)
}

func scanPayrollRunDetails(rows *sql.Rows) ([]appmodel.PayrollRunDetails, error) {
	byID := make(map[int64]int)
	var out []appmodel.PayrollRunDetails
	for rows.Next() {
		var run model.PayrollRun
		var periodStart, periodEnd, createdAt string
		var lineID, lineRunID, userID, seconds, rate, amount sql.NullInt64
		var label, kind sql.NullString
		if err := rows.Scan(&run.ID, &run.TeamID, &run.Number, &periodStart, &periodEnd, &run.Status,
			&run.Notes, &run.Currency, &createdAt, &lineID, &lineRunID, &userID, &label,
			&seconds, &rate, &amount, &kind); err != nil {
			return nil, err
		}
		if _, ok := byID[run.ID]; !ok {
			var parseErr error
			if run.PeriodStart, parseErr = ScanTime(periodStart); parseErr != nil {
				return nil, fmt.Errorf("parse payroll start for run %d: %w", run.ID, parseErr)
			}
			if run.PeriodEnd, parseErr = ScanTime(periodEnd); parseErr != nil {
				return nil, fmt.Errorf("parse payroll end for run %d: %w", run.ID, parseErr)
			}
			if run.CreatedAt, parseErr = ScanTime(createdAt); parseErr != nil {
				return nil, fmt.Errorf("parse payroll creation time for run %d: %w", run.ID, parseErr)
			}
			byID[run.ID] = len(out)
			out = append(out, appmodel.PayrollRunDetails{Run: run})
		}
		if lineID.Valid {
			item := byID[run.ID]
			out[item].Lines = append(out[item].Lines, model.PayrollLine{
				ID: lineID.Int64, RunID: lineRunID.Int64, UserID: userID.Int64,
				Label: label.String, Seconds: int(seconds.Int64), RateCents: int(rate.Int64), AmountCents: int(amount.Int64),
				Kind: kind.String,
			})
		}
	}
	return out, rows.Err()
}

// GetPayrollRunDetails returns the run and lines from one statement snapshot.
func (d *DB) GetPayrollRunDetails(ctx context.Context, query appmodel.PayrollRunLookupQuery) (appmodel.PayrollRunDetails, error) {
	if query.TeamID <= 0 || query.RunID <= 0 {
		return appmodel.PayrollRunDetails{}, ErrNotFound
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT r.id, r.team_id, r.number, r.period_start, r.period_end, r.status, r.notes,
	        COALESCE(NULLIF(r.currency, ''), (SELECT t.currency FROM teams t WHERE t.id = r.team_id), 'RUB'), r.created_at,
	        l.id, l.run_id, l.user_id, l.label, l.seconds, l.rate_cents, l.amount_cents, l.kind
		 FROM payroll_runs r
		 LEFT JOIN payroll_lines l ON l.run_id = r.id
		 WHERE r.team_id = ? AND r.id = ?
		 ORDER BY COALESCE((SELECT MIN(x.label) FROM payroll_lines x WHERE x.run_id = l.run_id AND x.user_id = l.user_id AND x.kind <> 'adjustment'), (SELECT MIN(NULLIF(split_part(x.label, ' — ', 1), '')) FROM payroll_lines x WHERE x.run_id = l.run_id AND x.user_id = l.user_id), (SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = l.user_id)), l.user_id, (l.kind = 'adjustment'), l.id`, query.TeamID, query.RunID)
	if err != nil {
		return appmodel.PayrollRunDetails{}, err
	}
	defer rows.Close()
	details, err := scanPayrollRunDetails(rows)
	if err != nil {
		return appmodel.PayrollRunDetails{}, err
	}
	if len(details) == 0 {
		return appmodel.PayrollRunDetails{}, ErrNotFound
	}
	detail := details[0]
	loc, weekStart, err := payrollWeekCalendar(ctx, d.sql, query.TeamID)
	if err != nil {
		return appmodel.PayrollRunDetails{}, err
	}
	included, stored, err := storedPayrollIncludedWeeks(ctx, d.sql, detail.Run.ID, detail.Run.PeriodStart, detail.Run.PeriodEnd)
	if err != nil {
		return appmodel.PayrollRunDetails{}, err
	}
	if stored {
		detail.IncludedWeeks = included
	} else {
		_, weeks := payrollWeeks(detail.Run.PeriodStart, detail.Run.PeriodEnd, nil, loc, weekStart)
		for _, week := range weeks {
			detail.IncludedWeeks = append(detail.IncludedWeeks, week.Start)
		}
	}
	return detail, nil
}

// GetPayrollRun fetches one run.
func (d *DB) GetPayrollRun(ctx context.Context, query appmodel.PayrollRunLookupQuery) (PayrollRun, error) {
	if query.TeamID <= 0 || query.RunID <= 0 {
		return PayrollRun{}, ErrNotFound
	}
	return getPayrollRun(ctx, d.sql, query.TeamID, query.RunID, false)
}

func getPayrollRun(ctx context.Context, queryer queryRower, teamID, id int64, lock bool) (PayrollRun, error) {
	query := `SELECT id, team_id, number, period_start, period_end, status, notes, COALESCE(NULLIF(currency, ''), (SELECT t.currency FROM teams t WHERE t.id = payroll_runs.team_id), 'RUB'), created_at, paid_on
		 FROM payroll_runs WHERE id = ? AND team_id = ?`
	if lock {
		query += ` FOR UPDATE`
	}
	row := queryer.QueryRowContext(ctx, query, id, teamID)
	r, err := scanPayrollRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return PayrollRun{}, ErrNotFound
	}
	return r, err
}

func scanPayrollRun(r interface{ Scan(...any) error }) (PayrollRun, error) {
	var (
		run            PayrollRun
		start, end, ct string
	)
	if err := r.Scan(&run.ID, &run.TeamID, &run.Number, &start, &end, &run.Status, &run.Notes, &run.Currency, &ct, &run.PaidOn); err != nil {
		return PayrollRun{}, err
	}
	var err error
	if run.PeriodStart, err = ScanTime(start); err != nil {
		return PayrollRun{}, fmt.Errorf("parse payroll period start: %w", err)
	}
	if run.PeriodEnd, err = ScanTime(end); err != nil {
		return PayrollRun{}, fmt.Errorf("parse payroll period end: %w", err)
	}
	if run.CreatedAt, err = ScanTime(ct); err != nil {
		return PayrollRun{}, fmt.Errorf("parse payroll creation time: %w", err)
	}
	return run, nil
}

// ListMemberPayrollLines returns one person's lines on the pay runs of a workspace,
// newest period first. It reads that person's lines and nobody else's (FIN-11).
func (d *DB) ListMemberPayrollLines(ctx context.Context, query appmodel.MemberPayrollQuery) ([]appmodel.MemberPayrollLine, error) {
	if query.TeamID <= 0 || query.UserID <= 0 {
		return nil, ErrNotFound
	}
	role, err := readTeamRole(ctx, d.sql, query.TeamID, query.UserID)
	if err != nil {
		return nil, err
	}
	if !role.CanReadOwnPay() {
		return nil, model.ErrForbidden
	}
	rows, err := d.sql.QueryContext(ctx,
		`SELECT r.number, r.status, r.period_start, r.period_end,
		        COALESCE(NULLIF(r.currency, ''), (SELECT t.currency FROM teams t WHERE t.id = r.team_id), 'RUB'),
		        l.seconds, l.rate_cents, l.amount_cents
		   FROM payroll_lines l
		   JOIN payroll_runs r ON r.id = l.run_id
		  WHERE r.team_id = ? AND l.user_id = ?
		  ORDER BY r.period_start DESC, r.id DESC`, query.TeamID, query.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []appmodel.MemberPayrollLine
	for rows.Next() {
		var line appmodel.MemberPayrollLine
		var periodStart, periodEnd string
		if err := rows.Scan(&line.RunNumber, &line.RunStatus, &periodStart, &periodEnd, &line.Currency,
			&line.Seconds, &line.RateCents, &line.AmountCents); err != nil {
			return nil, err
		}
		if line.PeriodStart, err = ScanTime(periodStart); err != nil {
			return nil, err
		}
		if line.PeriodEnd, err = ScanTime(periodEnd); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

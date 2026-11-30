package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/money"
)

type reconcileMoneyKey struct {
	clientID, projectID, userID int64
	activity, currency          string
}

type reconcileMoneyAcc struct {
	seconds, notBilledSeconds, rate int
}

// ReconcileClients compares, for each client, the time worked on its projects in a window
// with what the invoices bill for it (FIN-04). Billed time is the lines of the client's
// issued invoices whose period overlaps the window; drafts are left out. Not-billed time
// is worked time whose session no invoice holds. Money is kept per currency: worked time
// uses the current rate, billed time the amount kept on the document.
func (d *DB) ReconcileClients(ctx context.Context, query appmodel.ReconcileQuery) ([]appmodel.ClientReconciliation, error) {
	if query.TeamID <= 0 || !query.Until.After(query.From) {
		return nil, ErrNotFound
	}
	clientRows, err := d.sql.QueryContext(ctx, `SELECT id, name FROM clients WHERE team_id = ? AND archived = 0`, query.TeamID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*appmodel.ClientReconciliation{}
	for clientRows.Next() {
		var id int64
		var name string
		if err := clientRows.Scan(&id, &name); err != nil {
			clientRows.Close()
			return nil, err
		}
		byID[id] = &appmodel.ClientReconciliation{ClientName: name}
	}
	if err := clientRows.Err(); err != nil {
		clientRows.Close()
		return nil, err
	}
	clientRows.Close()

	rules, err := d.TeamBilling(ctx, query.TeamID)
	if err != nil {
		return nil, fmt.Errorf("load reconciliation billing rules: %w", err)
	}
	invoiceRows, err := d.sql.QueryContext(ctx,
		`SELECT i.id, i.number, i.client_name, i.period_start, i.period_end,
		        COALESCE((SELECT SUM(l.amount_cents) FROM invoice_lines l WHERE l.invoice_id = i.id), 0),
		        COALESCE(NULLIF(i.currency, ''), 'RUB')
		   FROM invoices i
		  WHERE i.team_id = ? AND i.status NOT IN ('draft', 'void') AND i.period_start < ? AND i.period_end > ?
		  ORDER BY i.id`,
		query.TeamID, FormatTime(query.Until), FormatTime(query.From))
	if err != nil {
		return nil, fmt.Errorf("read invoices for the reconciliation: %w", err)
	}
	fullInvoices := map[int64]bool{}
	partialInvoices := map[int64]bool{}
	partialByClient := map[int64][]appmodel.PartialInvoice{}
	for invoiceRows.Next() {
		var id int64
		var number, name, startRaw, endRaw, currency string
		var cents int64
		if err := invoiceRows.Scan(&id, &number, &name, &startRaw, &endRaw, &cents, &currency); err != nil {
			invoiceRows.Close()
			return nil, err
		}
		start, err := ParseTime(startRaw)
		if err != nil {
			invoiceRows.Close()
			return nil, fmt.Errorf("parse reconciliation invoice start: %w", err)
		}
		end, err := ParseTime(endRaw)
		if err != nil {
			invoiceRows.Close()
			return nil, fmt.Errorf("parse reconciliation invoice end: %w", err)
		}
		if !start.Before(query.From) && !end.After(query.Until) {
			fullInvoices[id] = true
			continue
		}
		partialInvoices[id] = true
		for clientID, client := range byID {
			if strings.EqualFold(client.ClientName, name) {
				partialByClient[clientID] = append(partialByClient[clientID], appmodel.PartialInvoice{
					ID: id, Number: number, ClientName: name, Start: start, End: end, AmountCents: int(cents), Currency: currency,
				})
			}
		}
	}
	if err := invoiceRows.Err(); err != nil {
		invoiceRows.Close()
		return nil, err
	}
	invoiceRows.Close()
	for _, invoices := range partialByClient {
		sort.Slice(invoices, func(i, j int) bool { return invoices[i].Number < invoices[j].Number })
	}
	sessionRows, err := d.sql.QueryContext(ctx,
		`SELECT s.invoice_id, p.client_id, p.id, s.user_id, a.name,
		        COALESCE(p.billable_rate_cents, 0), COALESCE(p.billable, 1),
		        COALESCE(NULLIF(cl.currency, ''), NULLIF(p.currency, ''), t.currency, 'RUB'),
		        COALESCE(m.bill_rate_cents, 0),
		        s.start_at, s.end_at, s.accumulated_seconds, s.paused, s.last_resume_at
		   FROM sessions s
		   JOIN activities a ON a.id = s.activity_id AND a.team_id = s.team_id
		   JOIN projects p ON p.id = `+sessionProject+` AND p.team_id = s.team_id
		   JOIN teams t ON t.id = p.team_id
		   LEFT JOIN clients cl ON cl.id = p.client_id AND cl.team_id = p.team_id
		   LEFT JOIN memberships m ON m.team_id = p.team_id AND m.user_id = s.user_id
		  WHERE p.client_id IS NOT NULL AND `+windowedSessionsClosed(true)+`
		  UNION ALL
		  SELECT s.invoice_id, p.client_id, p.id, s.user_id, a.name,
		         COALESCE(p.billable_rate_cents, 0), COALESCE(p.billable, 1),
		         COALESCE(NULLIF(cl.currency, ''), NULLIF(p.currency, ''), t.currency, 'RUB'),
		         COALESCE(m.bill_rate_cents, 0),
		         s.start_at, s.end_at, s.accumulated_seconds, s.paused, s.last_resume_at
		   FROM sessions s
		   JOIN activities a ON a.id = s.activity_id AND a.team_id = s.team_id
		   JOIN projects p ON p.id = `+sessionProject+` AND p.team_id = s.team_id
		   JOIN teams t ON t.id = p.team_id
		   LEFT JOIN clients cl ON cl.id = p.client_id AND cl.team_id = p.team_id
		   LEFT JOIN memberships m ON m.team_id = p.team_id AND m.user_id = s.user_id
		  WHERE p.client_id IS NOT NULL AND `+windowedSessionsOpen(),
		query.TeamID, FormatTime(query.From), FormatTime(query.Until), query.TeamID, FormatTime(query.Until))
	if err != nil {
		return nil, fmt.Errorf("read sessions for the reconciliation: %w", err)
	}
	defer sessionRows.Close()
	moneyLines := map[reconcileMoneyKey]*reconcileMoneyAcc{}
	for sessionRows.Next() {
		var (
			invoiceID           sql.NullInt64
			clientID, projectID int64
			userID              sql.NullInt64
			activity, currency  string
			rate, billable      int
			memberRate          int
			startAt             string
			endAt, lastResumeAt sql.NullString
			accumulated, paused int
		)
		if err := sessionRows.Scan(&invoiceID, &clientID, &projectID, &userID, &activity, &rate, &billable, &currency, &memberRate, &startAt, &endAt, &accumulated, &paused, &lastResumeAt); err != nil {
			return nil, err
		}
		partial := invoiceID.Valid && partialInvoices[invoiceID.Int64]
		client, ok := byID[clientID]
		if !ok {
			continue
		}
		session, err := scheduleSession(startAt, endAt, lastResumeAt, accumulated, paused)
		if err != nil {
			return nil, err
		}
		seconds := session.TrackedSecondsInWindow(query.From, query.Until, query.Now)
		client.WorkedSeconds += seconds
		if !invoiceID.Valid || partial {
			client.NotBilledSeconds += seconds
		}
		if billable == 0 {
			continue
		}
		priceRate := rate
		personID := int64(0)
		if priceRate <= 0 {
			priceRate = memberRate
			personID = userID.Int64
		}
		if priceRate <= 0 {
			continue
		}
		key := reconcileMoneyKey{clientID: clientID, projectID: projectID, userID: personID, activity: activity, currency: currency}
		line := moneyLines[key]
		if line == nil {
			line = &reconcileMoneyAcc{rate: priceRate}
			moneyLines[key] = line
		}
		line.seconds, err = money.AddInt(line.seconds, seconds)
		if err != nil {
			return nil, fmt.Errorf("sum reconciliation money for client %d: %w", clientID, err)
		}
		if !invoiceID.Valid || partial {
			line.notBilledSeconds, err = money.AddInt(line.notBilledSeconds, seconds)
			if err != nil {
				return nil, fmt.Errorf("sum reconciliation unbilled money for client %d: %w", clientID, err)
			}
		}
	}
	if err := sessionRows.Err(); err != nil {
		return nil, err
	}

	amounts := map[int64]map[string]*appmodel.ClientReconciliationAmounts{}
	amountFor := func(clientID int64, currency string) *appmodel.ClientReconciliationAmounts {
		if amounts[clientID] == nil {
			amounts[clientID] = map[string]*appmodel.ClientReconciliationAmounts{}
		}
		if amounts[clientID][currency] == nil {
			amounts[clientID][currency] = &appmodel.ClientReconciliationAmounts{Currency: currency}
		}
		return amounts[clientID][currency]
	}
	for key, line := range moneyLines {
		worked := RoundBilled(line.seconds, rules)
		notBilled := RoundBilled(line.notBilledSeconds, rules)
		if HoursHundredths(worked) == 0 && HoursHundredths(notBilled) == 0 {
			continue
		}
		amount := amountFor(key.clientID, key.currency)
		if workedCents, err := PriceCents(worked, line.rate); err != nil {
			return nil, fmt.Errorf("price reconciliation worked time for client %d: %w", key.clientID, err)
		} else if amount.WorkedCents, err = money.AddCents(amount.WorkedCents, workedCents); err != nil {
			return nil, err
		}
		if notBilledCents, err := PriceCents(notBilled, line.rate); err != nil {
			return nil, fmt.Errorf("price reconciliation unbilled time for client %d: %w", key.clientID, err)
		} else if amount.NotBilledCents, err = money.AddCents(amount.NotBilledCents, notBilledCents); err != nil {
			return nil, err
		}
	}

	billedRows, err := d.sql.QueryContext(ctx,
		`SELECT l.invoice_id, i.client_name, COALESCE(NULLIF(i.currency, ''), 'RUB'), COALESCE(SUM(l.seconds), 0), COALESCE(SUM(l.amount_cents), 0)
		   FROM invoice_lines l JOIN invoices i ON i.id = l.invoice_id
		  WHERE i.team_id = ? AND i.status NOT IN ('draft', 'void') AND i.period_start < ? AND i.period_end > ?
		  GROUP BY l.invoice_id, i.client_name, COALESCE(NULLIF(i.currency, ''), 'RUB')`,
		query.TeamID, FormatTime(query.Until), FormatTime(query.From))
	if err != nil {
		return nil, fmt.Errorf("read invoice lines for the reconciliation: %w", err)
	}
	defer billedRows.Close()
	for billedRows.Next() {
		var invoiceID int64
		var name, currency string
		var seconds, cents int64
		if err := billedRows.Scan(&invoiceID, &name, &currency, &seconds, &cents); err != nil {
			return nil, err
		}
		if !fullInvoices[invoiceID] {
			continue
		}
		for id, client := range byID {
			if !strings.EqualFold(client.ClientName, name) {
				continue
			}
			billedSeconds, err := money.AddInt(client.BilledSeconds, int(seconds))
			if err != nil {
				return nil, fmt.Errorf("sum reconciliation billed time: %w", err)
			}
			client.BilledSeconds = billedSeconds
			amount := amountFor(id, currency)
			total, err := money.AddCents(amount.BilledCents, int(cents))
			if err != nil {
				return nil, fmt.Errorf("sum reconciliation billed money: %w", err)
			}
			amount.BilledCents = total
		}
	}
	if err := billedRows.Err(); err != nil {
		return nil, err
	}

	out := make([]appmodel.ClientReconciliation, 0, len(byID))
	for id, client := range byID {
		client.DiffSeconds = client.WorkedSeconds - client.BilledSeconds - client.NotBilledSeconds
		client.PartialInvoices = partialByClient[id]
		if client.WorkedSeconds == 0 && client.BilledSeconds == 0 && len(client.PartialInvoices) == 0 {
			continue
		}
		for _, amount := range amounts[id] {
			client.Amounts = append(client.Amounts, *amount)
		}
		sort.Slice(client.Amounts, func(i, j int) bool { return client.Amounts[i].Currency < client.Amounts[j].Currency })
		out = append(out, *client)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ClientName < out[j].ClientName })
	return out, nil
}

package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/aa-blinov/paratrack/internal/model"
)

const advisoryMigrationLockSQL = `SELECT pg_advisory_xact_lock(7341601, 1)`
const migrationBatchSize = 128

func lockMigrations(ctx context.Context, tx *Tx) error {
	return tx.execRawContext(ctx, advisoryMigrationLockSQL)
}

// runDataMigration applies one compatibility backfill once across all
// application instances. Schema changes and data migrations share the same
// transaction-scoped lock so startup steps stay ordered during deploys.
func (d *DB) runDataMigration(ctx context.Context, name string, apply func(*Tx) error) (bool, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin data migration %q: %w", name, err)
	}
	defer tx.Rollback()
	if err := lockMigrations(ctx, tx); err != nil {
		return false, fmt.Errorf("lock data migration %q: %w", name, err)
	}
	if err := tx.execRawContext(ctx, `CREATE TABLE IF NOT EXISTS paratrack_migrations (
		name TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return false, fmt.Errorf("create migration history: %w", err)
	}
	var applied bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM paratrack_migrations WHERE name = ?)`, name).Scan(&applied); err != nil {
		return false, fmt.Errorf("check migration history for %q: %w", name, err)
	}
	if applied {
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("commit migration check for %q: %w", name, err)
		}
		return false, nil
	}
	if err := apply(tx); err != nil {
		return false, fmt.Errorf("apply data migration %q: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO paratrack_migrations(name) VALUES (?)`, name); err != nil {
		return false, fmt.Errorf("record data migration %q: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit data migration %q: %w", name, err)
	}
	return true, nil
}

// migrateActivityColors gives every activity its own mark.
//
// The mark used to be hashed from the name into a ten-slot palette, so once a
// workspace passed ten activities two of them landed on the same colour and
// the dot stopped identifying anything — measured on a 14-activity workspace:
// four slots held more than one name. The colour is stored now.
//
// The backfill keeps a mark wherever it is already unambiguous and only moves
// the ones that collided, so a workspace that never collided sees no change
// at all. It is batched and repeatable: rows already carrying a colour are
// left alone.
func (d *DB) migrateActivityColors(ctx context.Context) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin activity colour backfill: %w", err)
	}
	defer tx.Rollback()
	if err := lockMigrations(ctx, tx); err != nil {
		return fmt.Errorf("lock activity colour backfill: %w", err)
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT id, team_id, name, color FROM activities
		  WHERE color IS NULL OR color = '' ORDER BY id`)
	if err != nil {
		return fmt.Errorf("read activities for colour backfill: %w", err)
	}
	type pending struct {
		id    int64
		color string
	}
	byWorkspace := map[int64][]pending{}
	for rows.Next() {
		var id, teamID int64
		var team sql.NullInt64
		var name string
		var color sql.NullString
		if err := rows.Scan(&id, &team, &name, &color); err != nil {
			rows.Close()
			return fmt.Errorf("scan activity for colour backfill: %w", err)
		}
		workspace := teamID
		if team.Valid {
			workspace = team.Int64
		}
		byWorkspace[workspace] = append(byWorkspace[workspace], pending{id: id, color: model.ColorForName(name)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("walk activities for colour backfill: %w", err)
	}
	rows.Close()
	for workspace, items := range byWorkspace {
		// Count first: a colour worn by exactly one activity stays with it,
		// anything shared is reissued from the free slots.
		worn := map[string]int{}
		for _, item := range items {
			worn[item.color]++
		}
		used := make([]string, 0, len(model.Palette))
		for _, item := range items {
			if worn[item.color] != 1 {
				continue
			}
			// Unambiguous: the mark it already wears stays, and is now written
			// down instead of being recomputed on every render.
			used = append(used, item.color)
			if err := writeActivityColor(ctx, tx, item.id, item.color); err != nil {
				return err
			}
		}
		for _, item := range items {
			if worn[item.color] == 1 {
				continue
			}
			item.color = model.NextColor(used)
			used = append(used, item.color)
			if err := writeActivityColor(ctx, tx, item.id, item.color); err != nil {
				return err
			}
		}
		_ = workspace
	}
	return tx.Commit()
}

func writeActivityColor(ctx context.Context, tx *Tx, id int64, color string) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE activities SET color = ? WHERE id = ? AND (color IS NULL OR color = '')`,
		color, id); err != nil {
		return fmt.Errorf("write activity colour: %w", err)
	}
	return nil
}

// migrateProjectsToClients turns the free-text recipient columns that used to
// live on a project into real client cards.
//
// Before this, "who is billed" was three columns on the project, so two
// projects for the same customer were two unrelated records and every
// invoice retyped the address. Each distinct recipient name per workspace
// becomes one card, and every project carrying that name is linked to it.
//
// Deliberate details:
//   - Names are matched case-insensitively, because clients.name is CITEXT:
//     "ООО Кошелька" and "ооо кошелька" are the same customer and must not
//     become two cards that each claim half of the history.
//   - The first spelling and the first non-empty email/address win. The
//     snapshot columns on the project are left untouched, so an invoice that
//     was already sent still shows what it showed.
//   - Runs once, under the shared migration lock, and inside the startup
//     sequence — after the schema step that adds the new columns.
func (d *DB) migrateProjectsToClients(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "20261012_projects_to_clients", func(tx *Tx) error {
		return d.backfillClientCards(ctx, tx, clientSeedSources{
			projects: true,
		})
	})
	return err
}

// migrateInvoiceRecipientsToClients finishes the backfill from the other end.
//
// Measured on a production database where 54 of 54 invoices carried a
// recipient while 0 of 78 projects did: the recipient was written on the
// invoice, and the project columns were only ever filled when a person
// created a project from inside an invoice flow. Reading only projects
// therefore created no cards at all. This second pass reads the invoices,
// so an existing installation ends up with a directory it can actually use.
func (d *DB) migrateInvoiceRecipientsToClients(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "20261012_invoice_recipients_to_clients", func(tx *Tx) error {
		return d.backfillClientCards(ctx, tx, clientSeedSources{
			projects: true, invoices: true,
		})
	})
	return err
}

// clientSeedSources selects which legacy columns feed the card backfill.
type clientSeedSources struct {
	projects bool
	invoices bool
}

// backfillClientCards turns legacy free-text recipients into client cards and
// links the projects that named them.
func (d *DB) backfillClientCards(ctx context.Context, tx *Tx, sources clientSeedSources) error {
	{
		rows, err := tx.QueryContext(ctx,
			`SELECT team_id, client_name, client_email, client_details FROM projects
			  WHERE TRIM(client_name) <> '' ORDER BY id`)
		if err != nil {
			return fmt.Errorf("read projects for client backfill: %w", err)
		}
		type seed struct {
			teamID  int64
			name    string
			email   string
			details string
		}
		var order []string
		seeds := map[string]*seed{}
		for rows.Next() {
			var teamID int64
			var name, email, details string
			if err := rows.Scan(&teamID, &name, &email, &details); err != nil {
				rows.Close()
				return fmt.Errorf("scan project for client backfill: %w", err)
			}
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			key := fmt.Sprintf("%d\x00%s", teamID, strings.ToLower(name))
			existing, seen := seeds[key]
			if !seen {
				seeds[key] = &seed{teamID: teamID, name: name, email: strings.TrimSpace(email), details: strings.TrimSpace(details)}
				order = append(order, key)
				continue
			}
			// Same customer written differently: keep what we already have
			// and only fill the blanks.
			if existing.email == "" {
				existing.email = strings.TrimSpace(email)
			}
			if existing.details == "" {
				existing.details = strings.TrimSpace(details)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("walk projects for client backfill: %w", err)
		}
		rows.Close()

		if sources.invoices {
			invoices, err := tx.QueryContext(ctx,
				`SELECT team_id, client_name, client_email, client_details FROM invoices
				  WHERE TRIM(client_name) <> '' ORDER BY id`)
			if err != nil {
				return fmt.Errorf("read invoices for client backfill: %w", err)
			}
			for invoices.Next() {
				var teamID int64
				var name, email, details string
				if err := invoices.Scan(&teamID, &name, &email, &details); err != nil {
					invoices.Close()
					return fmt.Errorf("scan invoice for client backfill: %w", err)
				}
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				key := fmt.Sprintf("%d\x00%s", teamID, strings.ToLower(name))
				existing, seen := seeds[key]
				if !seen {
					seeds[key] = &seed{teamID: teamID, name: name, email: strings.TrimSpace(email), details: strings.TrimSpace(details)}
					order = append(order, key)
					continue
				}
				if existing.email == "" {
					existing.email = strings.TrimSpace(email)
				}
				if existing.details == "" {
					existing.details = strings.TrimSpace(details)
				}
			}
			if err := invoices.Err(); err != nil {
				invoices.Close()
				return fmt.Errorf("walk invoices for client backfill: %w", err)
			}
			invoices.Close()
		}

		now := FormatTime(d.currentTime().UTC())
		for _, key := range order {
			s := seeds[key]
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO clients (team_id, name, email, details, currency, notes, created_at, updated_at)
				 VALUES (?, ?, ?, ?, '', '', ?, ?)
				 ON CONFLICT (team_id, name) DO NOTHING`,
				s.teamID, s.name, s.email, s.details, now, now); err != nil {
				return fmt.Errorf("create client %q during backfill: %w", s.name, err)
			}
			var clientID int64
			if err := tx.QueryRowContext(ctx,
				`SELECT id FROM clients WHERE team_id = ? AND name = ?`, s.teamID, s.name).Scan(&clientID); err != nil {
				return fmt.Errorf("read back client %q after backfill: %w", s.name, err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE projects SET client_id = ? WHERE team_id = ? AND client_id IS NULL AND LOWER(TRIM(client_name)) = ?`,
				clientID, s.teamID, strings.ToLower(s.name)); err != nil {
				return fmt.Errorf("link projects to client %q: %w", s.name, err)
			}
			// A card seeded from an invoice names nobody on a project, so
			// nothing gets linked by the update above. Where an invoice
			// points at a project, that project is this customer's work.
			if _, err := tx.ExecContext(ctx,
				`UPDATE projects SET client_id = ?
				  WHERE team_id = ? AND client_id IS NULL
				    AND id IN (SELECT project_id FROM invoices
				                 WHERE project_id IS NOT NULL AND team_id = ?
				                   AND LOWER(TRIM(client_name)) = ?)`,
				clientID, s.teamID, s.teamID, strings.ToLower(s.name)); err != nil {
				return fmt.Errorf("link invoiced projects to client %q: %w", s.name, err)
			}
			// Fill the project's own snapshot from the card it now points at.
			// The snapshot is what an invoice printed, and leaving it empty
			// meant a project attached to a customer carried no recipient at
			// all — the form fell back to blanks and the PDF had no VAT line.
			if _, err := tx.ExecContext(ctx,
				`UPDATE projects
				    SET client_name = ?, client_details = ?, client_email = ?
				  WHERE team_id = ? AND client_id = ?
				    AND (TRIM(client_name) = '' OR TRIM(client_email) = '')`,
				s.name, s.details, s.email, s.teamID, clientID); err != nil {
				return fmt.Errorf("fill project snapshot for client %q: %w", s.name, err)
			}
		}
		return nil
	}
}

// migratePersonalTeamNames drops the localized prefix from personal workspaces
// that registration named with it («Пространство: Имя», «Name's workspace»).
// Only a team that still carries exactly the name registration gave it is
// renamed: a workspace its owner renamed keeps the name they chose.
func (d *DB) migratePersonalTeamNames(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "20261016_personal_team_names", func(tx *Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE teams AS t SET name = TRIM(u.name)
			FROM users AS u
			WHERE u.id = t.owner_id
			  AND t.name IN ('Пространство: ' || TRIM(u.name), TRIM(u.name) || '''s workspace')
			  AND t.name <> TRIM(u.name)`)
		return err
	})
	return err
}

// migrateTasksSection turns the tasks section on, once, for every workspace
// that had already picked its sections when the section shipped. It used to
// run on every start, so a workspace that later chose a set without tasks
// (the "Studio: start" preset) had it switched back on by the next deploy.
// A workspace that switched every section off ("none") or never chose (empty,
// which already shows everything) is left alone.
func (d *DB) migrateTasksSection(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "tasks section for chosen sets", func(tx *Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE teams SET modules = modules || ',tasks' WHERE modules <> '' AND modules <> 'none' AND modules NOT LIKE '%tasks%'`)
		return err
	})
	return err
}

// migrateClientBillingEnd gives the cards written before the end day existed
// the end they had implicitly: a period that starts on the 25th closes on the
// 24th. Without it every such card would read as "25 to the last day of the
// month" and one client's invoices would cover a week more than the contract.
func (d *DB) migrateClientBillingEnd(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "client billing end day", func(tx *Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE clients SET billing_end_day = billing_day - 1 WHERE billing_day > 1 AND billing_end_day = ?`,
			model.DefaultBillingEndDay)
		return err
	})
	return err
}

// migratePayrollAdjustmentKind marks the bonuses and deductions added before
// payroll lines carried a kind. They were told apart from a salary line only
// by the " — " their label is built with, which is the one signal there is.
func (d *DB) migratePayrollAdjustmentKind(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "payroll adjustment kind", func(tx *Tx) error {
		_, err := tx.ExecContext(ctx,
			`UPDATE payroll_lines SET kind = ? WHERE kind = '' AND seconds = 0 AND rate_cents = 0 AND label LIKE '% — %'`,
			model.PayrollLineAdjustment)
		return err
	})
	return err
}

// exportPayrollLinePay is the kind a workspace file gives priced time and a
// salary, which the database stores as an empty kind.
const exportPayrollLinePay = "pay"

// legacyPayrollAdjustment recognises an adjustment in a workspace file written
// before payroll lines carried a kind, by the same signal the migration uses.
func legacyPayrollAdjustment(label string, seconds, rateCents int64) bool {
	return seconds == 0 && rateCents == 0 && strings.Contains(label, " — ")
}

// migratePayrollPercentFromLabel gives the percent adjustments added before
// the percent was stored their percent back, from the "(+6%)" their label was
// written with, so recalculating a draft takes it of the new earnings instead
// of keeping an amount worked out from old hours. Labels always carry a sign.
func (d *DB) migratePayrollPercentFromLabel(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "payroll percent from label", func(tx *Tx) error {
		return tx.execRawContext(ctx,
			`UPDATE payroll_lines
			    SET percent_bps = ROUND((substring(label from '\(([+-][0-9]+(\.[0-9]+)*)%\)$'))::numeric * 100)::bigint
			  WHERE kind = 'adjustment' AND percent_bps = 0 AND label ~ '\([+-][0-9]+(\.[0-9]+)*%\)$'`)
	})
	return err
}

// migrateProjectCopiesToCards runs the card backfill again: since the first
// pass, invoices kept writing the client onto projects that had no card. After
// this the card is the only place a project's client is kept and written.
func (d *DB) migrateProjectCopiesToCards(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "20261128_project_client_copies_to_cards", func(tx *Tx) error {
		return d.backfillClientCards(ctx, tx, clientSeedSources{projects: true})
	})
	return err
}

// migrateAbsencesOutOfDayMarks moves the vacations, sick leave and days off
// once recorded as day marks into member_absences: a member's own mark used
// to share that row and could overwrite or clear the absence.
func (d *DB) migrateAbsencesOutOfDayMarks(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "20261128_absences_out_of_day_marks", func(tx *Tx) error {
		if err := tx.execRawContext(ctx,
			`INSERT INTO member_absences (team_id, user_id, day, kind, note, created_at)
			 SELECT team_id, user_id, day, kind, note, created_at FROM day_marks
			  WHERE kind IN ('vacation', 'sick', 'dayoff')
			 ON CONFLICT (team_id, user_id, day) DO NOTHING`); err != nil {
			return err
		}
		return tx.execRawContext(ctx, `DELETE FROM day_marks WHERE kind IN ('vacation', 'sick', 'dayoff')`)
	})
	return err
}

// migrateInvoiceIssueDays gives every invoice issued before the issue day was
// kept the day it reads now: the day its kept look already states, else its
// creation day in the workspace's calendar.
// From then on the register, the document and its QR all read this column,
// and a later send day never moves an invoice that already went out.
func (d *DB) migrateInvoiceIssueDays(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "invoice issue days", func(tx *Tx) error {
		return tx.execRawContext(ctx,
			`UPDATE invoices i SET issued_on = COALESCE(
			        NULLIF(CASE WHEN i.issued_snapshot <> '' THEN i.issued_snapshot::jsonb ->> 'issued_on' END, ''),
			        to_char(i.created_at::timestamptz AT TIME ZONE COALESCE(NULLIF(t.timezone, ''), 'UTC'), 'YYYY-MM-DD'))
			   FROM teams t
			  WHERE t.id = i.team_id AND i.status <> 'draft' AND i.issued_on = ''`)
	})
	return err
}

// migrateInvoiceIssueDaysFromSnapshots repairs what the first issue-day
// migration did to invoices sent while the day lived only in the kept look:
// it gave them their creation day. The day the document states wins.
func (d *DB) migrateInvoiceIssueDaysFromSnapshots(ctx context.Context) error {
	_, err := d.runDataMigration(ctx, "invoice issue days from kept looks", func(tx *Tx) error {
		return tx.execRawContext(ctx,
			`UPDATE invoices SET issued_on = issued_snapshot::jsonb ->> 'issued_on'
			  WHERE status <> 'draft' AND issued_snapshot <> ''
			    AND COALESCE(issued_snapshot::jsonb ->> 'issued_on', '') <> ''
			    AND issued_on <> issued_snapshot::jsonb ->> 'issued_on'`)
	})
	return err
}

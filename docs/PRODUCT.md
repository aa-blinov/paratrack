# paratrack

Minimalist time tracker with parallel activities, team workspaces and billing.
Single Go binary, embedded web UI, Postgres. No Node at runtime, no CGO.

**Live:** https://paratrack.duckdns.org

---

## 1. What it does

| Area | Capability |
|---|---|
| **Timer** | Start / pause / resume / stop parallel activities, inline edit of start, end and duration |
| **Backfill** | Add a past session in natural language (`yesterday 09:00` → `11:30`) |
| **Timesheet** | Week grid (activity × days), cell is the source of truth |
| **Projects** | Colored projects, estimates vs actual, billable rate |
| **Tasks** | Board and table per project or workspace. A task has a status, an assignee, a due date and an estimate, and holds many activities: time logged to any of them counts on the task. Archiving takes it off the board, stops a timer running on its activities and keeps the time; no new time is logged until it is restored. A GitHub Projects v2 board imports once and then follows: each item keeps a link to its issue or pull request (`github_projects.go`) |
| **Stats / Graph** | Breakdown by project and activity, distribution, ECharts graph, CSV export |
| **Goals** | Daily / weekly / monthly minute targets per activity |
| **Tags** | Free-form labels on sessions, filterable |
| **Invoices** | `INV-YYYY-NNN`, draft → sent → paid, PDF, Stripe Checkout integration (live provider unverified) |
| **Payroll** | `PAY-YYYY-NNN` pay runs from tracked time × member rate |
| **Schedule** | Per person, a line per project in hours by day; load % against available time (capacity for five days less admin time); managers also see the time each person logged |
| **Integrations** | 8 providers (GitHub, GitLab, Jira, Trello, Asana, ClickUp, Todoist, Notion) + marketplace |
| **API** | `pt_` bearer tokens, `/api/v1/*`, webhooks with HMAC, audit log, OIDC SSO |
| **Clients** | MV3 browser extension, PWA (installable), offline queue + web push |
| **i18n** | Russian by default + English, switchable per user |
| **Import** | Toggl / Harvest / Clockify |

---

## 2. Business logic

### Tracked time

"Duration" is **non-paused** tracked time, never wall-clock span.

- Active session: `accumulated_seconds + live since last_resume_at`
- Closed session: `accumulated_seconds`
- Window clipping scales tracked time by the wall-overlap fraction of the window
- The dashboard's open-timer panel uses recorded pause gaps to reconstruct exact
  tracked intervals for the current local day. It shows their sum, their union,
  and the overlap. This panel is informational: reports, invoices, the timesheet
  and payroll keep summing sessions. A legacy timer whose pause history cannot
  be verified shows no union rather than an approximate number.

Any inline edit of `duration` or `end_at` also writes `accumulated_seconds` — the hand-edit
defines the tracked total and discards pause history by design.

### Timesheet write model

A grid cell sets the actor's total for that activity/day, and only raises it. Closed sessions
with a real start and end stay. `UpsertDayTotal` replaces the one synthetic `note="timesheet"`
session anchored at **09:00** with the difference between the cell and those intervals. A cell
above fifteen hours would push the 09:00 anchor past midnight, so a large surplus anchors back
from the end of the day instead and stays inside the day the cell belongs to. A cell below
the logged intervals is refused (`ErrCellBelowIntervals`), and so is a `0` over logged time: the
start and the end the person logged are never erased by the grid. Clearing a whole week row
(`ClearWeekRow`) is the separate action that does erase.

### Approved weeks

A planner (owner, admin or project manager) approves a finished Monday-to-Sunday week of the timesheet
(`POST /api/timesheet/approve`, `POST /api/timesheet/reopen`; the form sends `start` and `end`
as the week's first and last day in the viewer's location). The approved window is
`[start 00:00, end+1 00:00)` in that location, stored as UTC instants in
`timesheet_approvals(team_id, starts_at, ends_at, user_id, approved_by, approved_at)`, unique per
`(team_id, starts_at, user_id)`. A workspace-wide approval uses `user_id = 0`; an approval for one member stores that member's id. Approving the same window again changes nothing.

Refusals, each as its own error:

- `ErrWeekNotFinished`: the week has not ended.
- `ErrWeekHasRunningTimer`: a timer that started before the week's end is still running.
- `ErrWeekPaid` (reopen only): a pay run's period overlaps the week.
- Members, accountants and viewers get `403` on both routes.

While a window is approved, any write whose session **start** falls inside it returns
`SessionApprovalLockError`: session edit, delete, stop, reopen, a backfilled or added closed
session, a timer start or focus, a timesheet cell and a row clear. A row clear or a cell
write is refused when any approved window overlaps its span, so one approved day inside a
week still blocks the week's clear. The check runs in the same transaction as the
write. The start decides because the grid files a session under the day it starts on.
Planners reopen a week to change it; the owner is not exempt. The refusal names the week by its first and last day and says that the owner, an admin or a project manager can reopen it. The same sentence reaches the editor, the backfill, the timesheet cell and the `/api/v1` `409`.

### Closing past time by age

The owner or an admin sets `teams.autolock_days` in the calendar card: 0 (off, the default), 3, 7, 14 or 30. The cutoff is the start of the local day that many days ago in the workspace zone (`teams.timezone`, UTC when blank). It is computed on each write and never stored, so there is no job and no row per day.

A session that is recorded afterwards, by backfill or by the agent's `time_session_add`, cannot end after the present moment: it is refused as an invalid period with the field `end`. A manager changes and deletes the sessions of any member; a member changes only their own.

While the term is on, a write that starts before the cutoff returns `SessionAutoLockError`, which names the first open day. The check covers a manual add, an edit or delete of a closed session, a backfill, a timer started with an earlier start, a timesheet cell and a row clear (by the week's first day), and a reopen. It runs in the same transaction as the write, next to the approved-week check.

A running timer that started before the cutoff can be stopped, because a stop only writes the end. It cannot be edited or deleted until it is stopped.

Closing by age approves nothing. Pay still counts only approved weeks, and approval is still a planner's action. Nobody bypasses the cutoff, the manager included: an old day is corrected by changing the term, and the owner or an admin can set it back to 0.


### Money

All money is **integer cents**. `formatMoney(cents)` → `"123.45"`.

**Timers**

- While a timer runs, the dashboard collapses the start form into a compact row with `Новый таймер` and `Быстрый старт`. Quick start offers open tasks and project-bound activities and starts the selected activity in one action. A task always uses its own activity and project.
- Pause, Resume, `Только эта` and a single Stop are immediate. Stop keeps undo. Stop All is the only bulk action that asks for confirmation.
- A running timer past ten hours shows a notice on the dashboard while it runs (TIME-18). A single Stop is immediate, with undo; Stop All asks once for the bulk action. Nothing stops or edits the timer on its own.

**Invoices**

- Project carries `billable_rate_cents` (hourly) and a `billable` flag
- Non-billable projects **never** land on an invoice
- Unassigned (no-project) time is **not invoiceable**
- Lines group tracked time by (project, activity)
- `amount_cents = seconds × rate / 3600`, rounded half up to the cent by `money.PriceCents`, the single pricing point every document uses
- The rate is snapshotted onto the line at creation time
- Invoice period `start`/`end` are dates; `end` is exclusive (`2026-09-25`–`2026-09-25` = one day)
- A draft carries an optional payment due day (`invoices.due_date`, `YYYY-MM-DD`, empty = none). It is set with the draft details and frozen when the invoice is sent (FIN-07)
- A sent invoice still unpaid after its due day is overdue: the list and the invoice page mark it. The due day itself is not late, a draft is never overdue, and a paid invoice is never overdue
- A sent invoice takes payments into a journal (`invoice_payments`: date, amount, note, source). It is paid when the journal covers the total; marking it paid books what is still owed, so the journal always adds up to the total. A partial payment leaves it sent and shows how far it got. The journal is only ever added to, and it is exported with the workspace (FIN-08). The overview names both halves of the month's money: «Оплачено за месяц» is the journal, «Ждут оплаты» is what the issued and unpaid documents still owe (`OutstandingCents`), so the first screen cannot be read as revenue while the debt stays hidden. The automatic row a paid transition books carries the day in the process clock's own zone (`PARATRACK_TZ`), the calendar day the button was pressed, and the dashboard's earned month is cut in the zone the page reads the clock in, so the two agree for a self-hosted workspace
- The invoice list filters by status (overdue included), by the day it was issued, and by "not paid" (FIN-09). Without SMTP the invoice letter can still go out as an `.eml` file with the PDF inside (FIN-10)
- The invoice page downloads its sessions appendix (`GET /invoices/{id}/sessions.csv`, managers): one row per session billed on the invoice (`sessions.invoice_id`), oldest first, with the day, the start and end in the viewer's zone, the person, project, activity, hours and seconds. The invoice lines stay summed; the appendix is where the hours can be checked against the time they came from (FIN-06)
- A member marks the start and the end of their working day on the dashboard (`POST /api/workday`, `workday_marks`, TIME-06). Offline the mark waits in the queue and is dated by the click (TIME-28). The start is kept once; the end can be given again, and the last one counts. The day's start and end show beside today's total, which is set against the six-hour norm
- The global search (`GET /api/search?q=`, Ctrl+K or / outside a field) answers a text of two characters or more with groups of links: projects, clients, contacts, tasks and tags of the workspace, people (team readers only, by name or email) and the viewer's own sessions by activity name. A client matches by name and tags, and a manager also by its billing email and details; a contact matches by name, role, email and phone, and the contacts group is there only while the CRM section is on. Archived projects, clients and tasks are left out, and so are the contacts of an archived client. Client emails are shown to managers only, each group holds eight rows at most, and `tag` narrows the clients to those carrying it. The CRM search box asks for `limit=50`, up to 50 rows a group (UI-01, TASK-14, CRM-18)
- Above the team week a team reader sees the team on one screen (PLAN-05): each project's plan from the schedule against the time tracked on it, and each person's planned load against the time available. More planned than available is an overload; less than half of it planned, or nothing, is idle. When both a plan and tracked time exist, the load cell names both percentages instead of hiding the fact behind the larger plan
- The statistics page shows a team reader the team week (PLAN-04): a row per member, a column per day of the workspace's week, with the time each tracked that day, open timers included. A day that has passed or is today, under the six-hour norm, is marked; a weekend with no time is a day off and is not. Each member marks their own day as an overload or an idle day, with an optional note (TIME-13, `day_marks`); the team reader sees the mark in the team's cell. A member cannot mark another person's day
- A client without an account opens an invoice's PDF by a share link (`/share/invoices/{token}.pdf`). A manager makes the link on the invoice page (`POST /api/invoices/{id}/share`), and the address is shown once. The token is 256 random bits, only its SHA-256 hash is stored, and the link works for 30 days. An unknown or expired token answers 404; the PDF is served `no-store` and the route is rate limited (FIN-13). `DELETE /api/invoices/{id}/share` revokes every link of the invoice at once and answers `{revoked: n}`
- The workspace may set its own time zone and first day of the week (`teams.timezone`, `teams.week_start`; managers, ADM-07). While set they hold for every member: dates, weeks and the accountant's export follow them. A blank value leaves each member's own choice in force, as before
- A goal's day, week and month are cut in the workspace zone while it is set, so the whole team's progress shares one day for every member. A blank zone cuts them in the zone the viewer reads the clock in (UTC for a request without one). The period edges come as midnight in that zone, and the goals page names the days from them
- The invoices list's footer totals what the rows above it still owe: the filter narrows the table, so it narrows the total too. Unfiltered it is the workspace's whole outstanding figure.
- The invoices page's «Не выставлено» card counts finished sessions and running timers up to now, the same work the reconciliation counts. A running timer must be stopped before it can be invoiced; the draft form previews the hours and money its period will produce without writing a document.
- A document whose due day falls before the day it was issued is not late on that day (`invoiceCalledLate`): the term is still printed, but the red flag waits for a term that actually passed. A workspace with no VAT rate and no note of its own prints «НДС не облагается», because a Russian invoice without a VAT line comes back from the accountant as an omission.
- The invoices page reconciles time against invoices for a window of days (FIN-04): per client, the time worked on the client's projects (open timers up to now), the time the client's issued invoices bill (lines whose invoice period fits wholly inside the window; drafts and invoices crossing the window's edge are left out and named separately), the worked time no invoice holds, and the difference worked minus billed minus not billed. Sessions billed on an invoice that crosses the edge stay in worked time and count as not billed for this window, so the work remains visible and a boundary does not invent a discrepancy. Money sits under the hours per currency: worked time at the current rate, billed time at the amount kept on the document, and not-billed time at the current rate. A difference that is not zero means the invoice lines and the sessions disagree
- The invoice carries `unapproved_weeks`: how many weeks with unapproved time it was drafted over. It is NULL for an invoice made before the count was recorded, and the export leaves that cell empty rather than writing 0.
- One incoming payment may allocate money to several sent invoices of the same resolved client and currency, leave an unallocated remainder, and allocate that remainder later. `invoice_payments` stays the append-only allocation and storno journal; `invoice_payment_batches` holds the receipt once. A partial allocation leaves the invoice sent, full coverage marks it paid, and a reversal is a negative row rather than a deletion. Cash reports count the effective receipt once, including unallocated money; outstanding debt counts allocations only. Legacy single-invoice rows remain readable as one-invoice batches.
- The accountant's export takes `format=excel` as well: a byte order mark, `;` between columns and a decimal comma in numbers, which Russian Excel and 1С read as one column per field. The default stays RFC 4180 (comma, decimal point).
- The accountant's export (`GET /invoices/export.csv?export_from&export_to&export_client`, managers) lists one row per line of the issued invoices (drafts left out), by invoice date in the viewer's zone, with the client, the seller's name as executor, the line's label, hours, rate, amount, currency and status. `export_from` and `export_to` are days, both included; `export_client` is an exact name (FIN-05). The dates follow the workspace zone when it is set, and the viewer's zone otherwise
- An invoice whose period holds billable time in a week the timesheet has not approved is not created at once: the form names those weeks and the manager confirms, and only then is the draft written (D-3, FIN-12). The named weeks are cut in the workspace's own time zone and from its own first weekday (ADM-07), so the warning names a week the manager can actually approve. Payroll still counts approved weeks only
- The overlap warning names the invoices in the period that hold the same line label, and also those that bill sessions of the same activity, whatever their lines were called (FIN-23). A session is billed once: a session already stamped on an invoice cannot be billed again, so the warning is advisory
- While the issuer's requisites are blank, the invoices screen says so: an invoice issued then prints only the name (ADM-17)
- VAT: the workspace rate (requisites, percent, 0 for none) is fixed on each new invoice. Invoice prices already include VAT, so the invoice shows the VAT inside its total, `total × rate ÷ (100 + rate)` rounded half up to the cent, on a line "including VAT". Totals and payments do not change; an issued invoice keeps the rate it was drafted with (FIN-16)
- A client card carries the window its billing period runs between (`clients.billing_day`, 1 to 28 since every month has a 28th, and `clients.billing_end_day`, 1 to 31 where 31 is the month's last day). It is the customer's own books, not the workspace's: a company whose month closes on the 25th is billed from the 25th to the 24th, written as a start of 25 and an end of 24, an end before the start closing in the following month; a client billed twice a month runs from the 1st to the 15th. An end day a month does not have is clamped to its own last day, so 16 to 31 stays one period in February. The invoice form offers the window that period closed on — starting no earlier than the unbilled time it is meant to bill — so the dates do not have to be typed again, and the recurring schedule drafts the same window instead of the calendar month. The calendar month (1 to 31) keeps the form's own default, the running month up to today, so a workspace that never sets the rule sees no change. A card is the only holder of the rule: a project without a card bills the calendar month. A card written before the end existed keeps the end it had implicitly, the day before its start (FIN-34).
- A client card carries the agreement the documents are issued under (`clients.contract`, a number and a date as free text). The invoice prints it in the period block as «Договор: …» and the act in one line under the hours worked as «Основание: …»; a document whose card names no agreement prints neither line. The draft copies it when it is made and nothing rewrites it afterwards, so a draft edited over several days keeps the agreement it was started under. A card edited later changes the next draft, not the issued ones.
- The card's own currency (`clients.currency`) comes first when a document's currency is chosen: a line carries the client's currency, then the project's, then the workspace's (`invoice_lines.go`, `invoiceCurrency`), so a dollar customer whose project names no currency is still billed in dollars. The amounts on the client list are summed per invoice currency and never converted. The form names that order under the field, which matters for a card left at «как у команды»: the project, and then the workspace, decide.
- A session edit writes the audit log one row per changed field, as `field: before -> after` (`sessions.go` → `sessionEditAudit`), inside the edit's own transaction, so a rejected edit leaves no row. The journal page (`/settings/audit`) is a manager's, and the hint above the statistics editor says the edit is visible there. A timesheet cell write is not a session edit: it rewrites the day's sheet session and leaves the log alone.
- An overload goes by mail to the planners (owner, admins and project managers) and the project leads, once per person per team, for this week and the next: the week being lived, which is already late, and the week ahead, which can still be planned away (`internal/reminders/service.go`, `overloads`). The schedule says so in the hint under the grid, where the plan is read.
- The act prints the hours it signs as a breakdown of its own (`drawActBreakdown` in `internal/web/pdf.go`, and the same table on `/invoices/{id}/act`, which reads `invoiceVM.Sessions`): below the works, «Расшифровка работ» lists one row per session billed on the invoice, with the day, the executor, the project, the work and the hours, repeating the column titles at the top of every page and leaving the executor column out when the invoice hides the names (FIN-15). The screen also carries the basis (the agreement) and both signature blocks with «подпись» and «М.П.», so the printed page says what the PDF says. The rows are the ones the invoice billed, read from the kept look of a sent invoice and from the live sessions of a draft, so the appendix and the document never disagree. The CSV appendix (`/invoices/{id}/sessions.csv`) stays the file for a spreadsheet (FIN-37).
- A sent or paid invoice downloads a deterministic exchange ZIP (`GET /invoices/{id}/exchange.zip?profile=1c|edo|all&accept_gates=1`, finance role): invoice and act PDFs, a formula-safe session CSV, EnterpriseData 1.21 object XML and unsigned UPD 5.03 XML, plus `manifest.json`, `validation.json` and SHA-256 for every entry. `paratrack documents verify` checks layout, order, timestamps and hashes offline. The package is prepared for import; the external 1C import and EDO operator/signature gates are explicit and are not claimed as completed. See `docs/DOCUMENT_EXCHANGE.md`.
- A client link carries the history of its own hours (`GET /share/invoices/{token}/edits.pdf`): one row per `session.edit` audit entry of a session the invoice bills, with the day and the time of the change in the reader's zone, the day of the hour, the work, the person who changed it (left out under the names switch) and the change itself, written as a day and a time for `start_at`/`end_at` and as a length for `accumulated_seconds` rather than as the log stored them. The link is the invoice's, so another document's edits never show through, and an invoice whose hours were never edited says so in one line. Served `no-store` and `noindex` under the same rate limit as the PDF (FIN-38).
- A client card holds the companies its documents are addressed to (`client_entities`: name, details, contract, `number_prefix`, archived, unique per card). A draft made for one of them takes the company's name as the buyer, its requisites and its agreement, and the next number of its own series — `МС-2026-001`, the prefix up to eight letters or digits and a three-digit counter per workspace, prefix and year — so two companies of one client keep two registers, and a company with no series bills from the workspace's numbering. The company is refused when it belongs to another workspace or another card, and an archived one cannot be billed (FIN-36).
- A viewer seat (`memberships.role = 'viewer'`, ADM-18) reads the workspace and writes nothing to it: the authentication middleware refuses every request of its own that changes something, and only its own session and profile stay open (`readOnlySeatKeeps`, `internal/web/middleware.go`). It is not a manager, not an accountant and not a member with hours: it sees what a member sees, without its own time. A person whose timer is open cannot be made a viewer, because a read-only seat could never stop it — the rule sits in the transaction of `SetTeamMemberRole` and the refusal names the timer. An invitation carries the seat it was made for (`invites.role`, a member, an accountant, a viewer or a project manager). The members screen counts the seats the hosted plan bills: with hours, and viewers without. A by-person invoice names the member on each line by default. The requisites card's switch (`hide_executor_names`) controls new drafts. The choice is frozen on the invoice when it is sent (`invoices.hide_names`), so a later settings change does not rewrite an issued document. The screen, PDF, act and shared link all read that frozen choice. The name is the line's last segment and is dropped only when it names a member (FIN-15)

**Projects**

- An activity with no project takes one from the first session tagged with a project, and every session of that activity without a project of its own follows it, unless the activity is billed. The change confirmation names how many entries move (`GET /api/sessions/{id}/project-impact`, TIME-30). Once the activity has a project, a change moves only the entry it was made on.

- A project takes its hourly rate and its budget on the create form (PLAN-09), both optional and manager-only. A project manager may create a project without those fields and choose its client, lead, deadline and hour estimate. The budget is a money ceiling counted from tracked time, never from the estimate
- The budget, what is spent on it, what is left and what is unbilled are money (D-2): the project page computes and sends them to a manager only. A member or project manager opens the project with its name, client, team and time, and the page carries no budget figure; a project manager may edit the operational fields but the store refuses rate, budget, currency and billable changes from that role. The rule holds on the server, so a won deal's amount (CRM-13) does not reach a member through the project either

**Payroll**

- Member carries `hourly_pay_cents` (0 = not on payroll) and `capacity_minutes` (default 480)
- Runs skip members with pay 0
- A member sees their own pay lines on the profile page, read-only: the runs in this workspace that hold a line for them, newest period first, with hours, rate, amount and whether the run is paid. A project manager does not see this card, and `ListMemberPayrollLines` refuses that role before reading a line. The sums are the amount still to be paid and the amount paid, in the currency of the first line (FIN-11). It reads only that person's lines (`ListMemberPayrollLines`)
- Removing a member stops their timers and keeps their pay in `former_members` — the hourly rate, the pay kind and the salary amount; their sessions, tasks and history stay. A manager brings a former member back from `/settings/members` as a member, with that pay, and the departure row goes (`ReturnTeamMember`, ADM-04). Someone still in the workspace is refused
- A pay run downloads as CSV (`GET /payroll/{id}/export.csv`, managers): one row per person with hours, seconds, rate, amount and currency, the numbers the run page shows. `?by=day` gives one row per person per day with the Monday or Sunday that opens its week, so a sheet sums by week. Amounts stay on the person rows: a week rounded on its own does not add up to the person's total.
- The payroll page checks unapproved weeks over the last eight finished weeks. `unapproved_from` and `unapproved_to` (days, both included) check a period of up to 53 weeks instead; a period that does not parse, runs backwards or is longer falls back to the default. Each listed week names its session count, tracked hours and the amount those hours come to at the members' current hourly rates; monthly pay is not estimated there. The new-run form previews the hours and money for its chosen period, members and included weeks with the same calculation that creates the run, without writing a draft. Unchecking a week excludes it for every selected member; a member's already paid member-week is excluded even when the week stays included. Time in unapproved weeks is shown separately and excluded from the preview total, because the run cannot be created until those weeks are approved. The preview names and links draft overlaps and paid runs separately. The form submits the preview fingerprint; a changed rate, time selection or overlap makes creation refuse with `ErrPayrollChanged` instead of writing different money. At a month boundary with no finished week in the new month, the default period is the last completed week, never the current unapproved one.
- A payroll line opens to the hours its person logged on each day of the run. Days with no time are left out, and a run longer than 370 days shows its totals only (FIN-18)
- Sessions attribute via `sessions.user_id` (stamped on timer start)
- Legacy rows without a user fall on the team's first paid member
- A member asks for a change to one of their timesheet cells: the activity, the day, the minutes and a reason (TIME-19). Only a planner (owner, admin or project manager) decides. An approval writes the cell as the member, so an approved week refuses it until the week is reopened; a refusal writes nothing, and a decided request is not decided twice. An approval cannot make the day smaller than the time already logged on it with a start and an end: that approval is refused (422 on the screen, the `minutes` field over MCP) and the request stays pending
- A run counts **only time inside approved weeks**. A closed session in the period that starts
  outside every approved window refuses the run with `PayrollNotApprovedError`, which carries the
  count and the first and last start; the message names them. The current week can be paid only
  after it has ended and been approved. `/payroll` lists the finished, unapproved weeks with tracked
  time from the last eight, each linking to its timesheet, with a button that approves that week
  from here (the same approval the timesheet makes; the form sends the Monday and the Sunday).
- A draft run over hours that another draft already prices (the overlap warning) is created only with a written reason. An empty reason sends the manager back to the form with a message, and the reason goes to the audit log as `payroll.overlap` (FIN-22). A paid member-week is not an overlap to confirm: it is removed from pricing, so a paid week cannot be paid twice. New runs keep their included weeks and per-member priced seconds in `payroll_run_weeks`; legacy paid runs conservatively cover every week their period touches. Recalculation keeps the same week selection and refreshes those rows.
- A salary prices a calendar month, and two runs can price one month without their periods ever meeting. Runs that already paid a salary line to a member who is still salaried count in the same overlap warning whatever their period, so paying a month twice is a written choice, not a silent second salary
- A former member keeps their pay kind: a run prices the months they were present for at least in part, a month entirely after the departure pays nothing, and the return restores the kind with the amount

**Reports**

- The day-by-person report (`by-day-person`) splits each day's time by member, in calendar order, with the member's name after the day (PLAN-07)
- The activity grouping keys each row by activity id (D-7). Activities that share a name stay apart: the repeated name carries the id after it, such as `созвон (#12)`, and each row names its project and the task the activity holds (TIME-15, TIME-16). The API's `by_activity` map uses the same labels

**Integrations**

- A GitHub token is checked when the connection is saved: GitHub refusing it (401) stops the save with a message, not at the first sync (ADM-10). A network failure does not block the save, and only GitHub is checked here

**Task watchers**

- A member follows a task themselves; a manager adds anyone and may name a co-assignee (TASK-12). Anyone following a task gets a push when someone else comments on it or changes its status, on the topic `task.watch` that a person can switch off. A member stops only their own watch. Every member could already track time on any activity, so a co-assignee gets no new right: the role marks the task and adds the notices

**Task files**

- A task holds files: pictures, PDF and plain text, up to 5 MB each (TASK-13). The kind is decided from the bytes, not the name, so HTML is refused whatever it is called. A file downloads as an attachment with `nosniff` and is never rendered in the page. Its author or a manager removes it. Files are stored in the database with the task and go with it

**Task dependencies**

- A task can wait for another task of its project (TASK-11). A wait that would loop back, or a task waiting for itself, is refused. The page shows what the task waits for, what it blocks, and marks the task blocked while anything it waits for is not done. The block is information only: a status change is not refused

**Task subtasks**

- A subtask is a task under a top-level task of the same project; the tree is one level deep (TASK-09). The parent's page lists its live subtasks with the time each logged, and a rollup: how many are done and the time on the task with its subtasks. The board still shows a subtask as a task of its own

**Task webhook events**

- Creating a task (`task.created`) and moving it to done (`task.done`) are webhook events, recorded in the same transaction as the change (ADM-14). The endpoint form lists every event the product publishes; the defaults stay `session.stopped` and `invoice.created`. There is no deal entity in the product, so no deal event exists

**Task checklist**

- A task keeps a checklist of steps, in the order they were added (TASK-10). Any member adds, marks done or not again, and removes a step. The task page hides the edits for an archived task; the server accepts them, as it does for the feed

**API v1**

- `/api/v1/me` names the caller, the workspace the token reads and the caller's role. `/api/v1/members` lists the members with their roles for anyone who reads the team's work (owner, admin or project manager), without compensation fields (ADM-12)
- A session names its author's email (a team reader sees everyone's; anyone else, only their own), its project id and its task id. A project carries its `client_id` (0 when not linked), and a task its description

**Roles**

- The owner changes the currency, the invoice rules (rounding and number prefix), the Stripe keys and the webhooks: listing, creating, testing, rotating the secret and deleting. An admin is refused these at the route and again inside the transaction, so a route that is missed still cannot write (`lockTeamOwner`, ADM-15). An admin keeps the journal, the sections, invitations, members, invoices and payroll
- An accountant (`memberships.role = 'accountant'`, given by the owner) tracks their own time as a member does and, besides, opens the invoices, the payouts and the reports with their PDFs and exports, records a payment that came in and closes a month. They never create, change, send or delete an invoice or a pay run, approve a week, or touch rates, projects or settings: the routes use the `finance` guard and the store checks the role again in the transaction (`lockTeamFinance` for a payment, `CanReadFinance` for closing). The owner reopens any closed month and whoever closed a month may reopen it; an admin reopens the rest, but not a month an accountant closed. An API token or MCP agent of an accountant has a member's reach.
- A project manager (`memberships.role = 'project_manager'`) reads the team's time, people and load and performs non-money planning: operational project fields, schedules, timesheet approval and reopening, time-edit decisions, tasks, watchers, attachments, goals, tags and hours-only reports. `CanReadTeam` widens the request scope; `CanPlan` widens operational writes. Neither implies `CanManage` or `CanReadFinance`. The database repeats the role check in the same transaction as each privileged write. Rates, budgets, billing flags, invoices, payroll, payments, the manager's own pay lines and CRM amounts are refused or omitted, and report builders skip pricing reads rather than pricing and stripping the answer. Another member's session can still be edited or deleted only by its author or a manager; project-manager status does not widen that rule. Client directory and card reads for a project manager use the hours-only path and do not call budget or invoice readers. Deadline and overload reminders include project managers, while budget reminders remain manager-only.

**Invitations and restore**

- An invitation answer names the address it was meant for and says whether a letter went out. When none goes out (no server mail, a failed send, an address that does not parse), the screen says so and the link is the way in (ADM-18)
- A workspace restore answers its counts (members, projects, invoices) and the number of connections the file held. Connections are never carried over: the owner connects them again on `/integrations` (ADM-11)

**Schedule**

- `schedule_entries` per (team, user, project, day), cell minutes, 0 clears
- `Available = capacity × 5 − admin`: the week's time for clients. `Load% = planned / available`, and `Tracked%` is the same ratio over the time the week's sessions logged, open timers included. A row says `overloaded` when planned time is over available time, and `idle` when it is strictly under half of a positive available time; overload takes precedence, and with no available time neither word appears. Admin time is set per member by a planner (owner, admin or project manager) and never below zero available.
- Copying a week (`POST /api/schedule/copy`) is allowed only into an empty week from a week with a plan; otherwise it is refused, never merged. With `weeks=N` (1 to 12) the week on screen is repeated in the N weeks after it: the empty ones are filled, one that already has a plan is skipped and named in the notice, and the request is refused only when every one of them has a plan.
- A project has an optional deadline (`projects.deadline`, YYYY-MM-DD) and an optional lead (`projects.lead_user_id`, a current member). The lead writes plan cells on that project only (`UpsertScheduleEntry` checks the lead, and membership, in the same transaction) and sees tracked time by person on the project page. Only planners (owner, admin or project manager) change the deadline and the lead.
- A task's activity has the task's name. A team holds one activity per name, so a task named like a free activity of its own project takes that activity over; a name whose activity belongs to another task, another project or the archive is refused with a reason (TASK-15)
- A task has a feed of comments (`task_comments`, `POST /api/tasks/{id}/comments`); an archived task takes none. Stopping a timer on a task's activity answers with the task id (`X-Toast-Task`), and the stop card offers one line of result, saved to that feed (TASK-02). Stopping all timers at once offers no line
- Reassigning a task with `move_plan=1` moves the previous assignee's plan on the task's project, from today on, to the new assignee, day by day, in one transaction (TASK-03). The plan is per person, project and day, so a task has no plan of its own. Planners and the project lead may move it; for anyone else the reassignment stands and the move is refused with a reason
- The task report (`/tasks?view=report`, planners only) lists one line per task with time inside a period of days, both ends included, in the viewer's zone. A session counts for the part inside the period, an open timer up to now, and an archived task keeps its line. A task with no time in the period has no line; `GET /api/tasks/report.csv` carries the same rows (TASK-04)
- Weekly norm (PLAN-02): a project may carry a norm in hours a week (`project_weekly_norms`). The project page lists six weeks around today with the plan and, where the viewer may see it, the tracked time. A week more than a tenth off the norm is marked. A past week is judged by its tracked time where the viewer may see it, and by the plan otherwise
- Reminders (`internal/reminders`, once an hour): a deadline within three days goes to the planners and the lead, once per deadline (`projects.deadline_reminded`); a person planned past their available time this week goes to the planners, once per person and week (`schedule_overload_reminders`). A weekday evening, 18:00 to 22:00 in the workspace zone (UTC when blank), sends each member who started no session that day one nudge on topic `day.fill`, once per person per day (`day_fill_reminders`). Topics `project.deadline`, `schedule.overload`, `task.due`, `crm_next_step` and `day.fill` can be muted. The CRM next-step reminders are described in the CRM section. When SMTP is configured, the overload reminder also goes by email to the same planners, with the same mute rule (TIME-14). A task's assignee gets a nudge when its due date is today or tomorrow, and another when it is overdue: once per due date, by push and, with SMTP, by email (TASK-05).
- Managers see tracked time; a member sees only the plan.
- The project page shows the plan once, in the total row under "By person" (labelled "Total, all time"). That total is the sum of the person rows, and its tracked cell is the sum of the tracked column, so it appears only where that column does. A project nobody has planned shows no table and no total row. The remaining-estimate figure counts the plan from today onward and says so.
- The team utilization report (`/reports`, `utilization`) puts each member's planned minutes over the period beside their tracked time. A member with a plan and no tracked time gets a row with zero time. Without an explicit period it covers the current week, so the days still to come count toward the plan. Its load column is tracked time over planned time for the same days, empty when there is no plan. That is not the Schedule's Load%, which is planned over available.

**Packages of prepaid hours (FIN-39)**

- A client card carries packages (`client_hour_packages`): hours bought in advance, the period
  they cover (`starts_on`..`ends_on`, both included), what the client paid, and the package this one
  continues (`source_package_id`). A package starts with the previous one's remainder, frozen into
  `carried_seconds` at that moment, so a later correction of the old package cannot move hours
  between two periods that were already reported
- Issuing an invoice draws its billable hours from the client's package (`client_package_draws`),
  inside the same transaction as the issue, so a client never holds a document whose hours still
  show as unspent. The package is the one whose period contains the **first day of the billed
  period**: a retainer is a period of work, not the day the letter was sent
- The hours are drawn in full even past the package. A negative remainder is shown as an overrun
  (a «перерасход» badge and a minus in the balance), because the work that ran past the pool is what
  the next document bills separately
- The balance is `seconds + carried_seconds − drawn`, and the three numbers are kept apart: bought,
  carried, drawn. The invoice page states what the document drew and what is left
- A package a document has already drawn from is closed (`archived`), never deleted: its hours are
  on a document the client holds. A package that was continued by another is history too. Deleting
  is for a package nobody drew from
- The write is the manager's, checked inside the transaction (`lockTeamManager`). Finance readers
  (owner, admin and accountant) read the packages; a project manager gets the hours-only client
  path without package money, because the remainder is financial data

**An estimate by stages (FIN-40)**

- A project carries stages (`project_stages`): a name, a window, an estimate in hours and a price.
  The fact is measured from the sessions whose start day falls inside the window, priced at the
  project's own rate by `money.PriceCents` — the same rule the invoice for that window will use
- The left figure is `seconds − actual`, and a stage the work ran past is marked as over
- `POST /projects/{slug}/stages/{stage}/invoice` drafts the document for the stage's window with
  the project's client card as the buyer: the act of that invoice is the act of the stage. A stage
  with no client card is refused with a reason
- The write is the project lead's or a manager's, checked inside the transaction
  (`lockProjectWrite`); every member reads the estimate

**The export 1С loads, the journal as a file, and the accountant's desk (FIN-41, ADM-24, FIN-43)**

- `GET /invoices/export.csv` carries, besides the line, both sides' ИНН and КПП (read from the
  details the document was issued with, not from the card as it is today), the contract, the billed
  period, the VAT rate and the VAT inside the line. The VAT of the lines is the document's VAT split
  by amount with the cents spread by largest remainder, so the rows add up to the figure printed on
  the document to the kopeck
- `GET /settings/audit.csv` is the journal under the same filters as the screen: time, actor, the
  action in the reader's words (a code whose label is missing keeps the code), the subject, the
  change and the address. It is bounded by the store's own limit of five hundred rows, and the
  button says so: a file nobody can load is not an audit trail
- `GET /accounting` is the desk of a user who holds the accountant seat in several workspaces: each
  served workspace with what is still owed there — issued documents less payments, the overdue part
  of it, and the count of documents. Amounts stay in each workspace's own currency: two studios'
  books are never added together. The entry appears in the panel only for a user who is an
  accountant somewhere

### Sections and onboarding

A workspace picks its sections (`teams.modules`). An **empty** setting means every section, which
is what workspaces made before sections existed keep.

A workspace made new (registration, «Создать пространство», restoring a personal workspace after
the last one was deleted) starts with `teams.sections_chosen = 0`. While it is 0, every screen
redirects to `/welcome`. Open while unchosen: `/welcome`, `/help`, `/settings/*`, `/invites/*`
(so an account can always reach the way out). The owner chooses on `/welcome`: a preset (`solo`,
`freelance`, `studio`), «Пропустить» (which saves `solo`), or a custom list («Сохранить свой набор»,
posted with `from=welcome`). Saving any choice sets `sections_chosen = 1`. The column defaults to 1,
so existing workspaces keep their menu.

The `tasks` section is first in the catalogue and in every preset. A workspace with an explicit set
gets `tasks` appended once at start-up (`schema_compat.go`); one that never chose (empty) or chose
`none` is left alone.

The settings page shows, under each preset, the sections it leaves off. The `solo` preset adds a hint that a team should pick `studio` (ADM-16).

### Numbers

| Format | Shape |
|---|---|
| Invoice | `INV-YYYY-NNN` |
| Payroll run | `PAY-YYYY-NNN` |
| API token | `pt_` + 32 random bytes (hex), stored as SHA-256 |
| Money | integer cents, rendered `123.45` |

### CRM

A client stays the directory that invoices use, and it gets contacts, deals and activities. The section is `crm`
(`/crm`), and it can be switched off like the others.

- A **contact** belongs to one client and has a name, a role, an email and a phone. Any member adds one. A manager, or the member who created the contact, changes it (`POST /api/crm/contacts/{id}`, with the fields that change) and deletes it (`POST /api/crm/contacts/{id}/delete`); the deals that named it keep the deal and lose the link. The contact list says per contact whether the caller may delete it.
- **Client tags** (CRM-18). A client carries up to 10 tags. A tag is trimmed and lower-cased, 1 to 40 characters, with no comma, and a repeated tag counts once. A manager replaces the whole set with `POST /api/clients/{id}/tags` (`{"tags": [...]}`, the list is required) or with the `client_tags_set` tool. The rule is checked in the transaction that stores the tags, so a member is refused with the forbidden text. Tags live in `client_tags`, apart from the session tags, and every member reads them on the client card.
- **Search** (CRM-18). The search box on the CRM page lists clients and contacts for a text of two characters or more, with the rules of the global search above. A phone matches as typed, and also with spaces, dashes and brackets left out of the text and of the number. Members see the clients, their tags and the contacts with their email and phone. A client's billing email and details are matched and shown to managers only, the same as in the client list.
- A **deal** has a title, a client and a contact (both optional), an owner, an amount in cents of the deal's
  currency (empty means the workspace currency), a probability from 0 to 100, a close date and a next-step date.
- A **won** deal makes its project once. The project takes the deal's title as its name, the deal's client, the
  deal's amount as its budget and the deal's currency, and it has no billable rate: a manager sets the rate in the
  project. The deal keeps the project's id in `project_id`. The owner or a manager asks, and the projects rule
  decides: only a manager creates a project, so a member who owns the deal is refused with the reason. The deal
  needs a client and must not have a project yet, and a name another project already has is refused. The link is
  checked again in its transaction, and a project whose link is refused is removed. Deleting the project clears
  the link on the deal.
- Stages belong to the workspace. A new workspace starts with five: `new`, `working`, `proposal`, `won`, `lost`.
  A manager adds, renames, moves and removes them. A stage has a key that deals store, a name that people read, a
  position and a kind. The kind sets the rules: a deal is overdue only in an open stage, a deal in a lost stage
  needs a reason, and leaving a lost stage clears it. A stage with deals cannot be removed, and the workspace keeps
  one open, one won and one lost stage. Until a workspace changes its stages, it reads the five defaults.
- A deal is **overdue** when it is open and its next-step date is before today in the workspace time zone.
- Any member sees every deal in the workspace and creates deals of their own. An owner is a member of the workspace, and a deal's contact belongs to the deal's client; both are checked in the transaction. The owner or a manager changes a deal
  and moves its stage; only a manager assigns another owner. The rule holds in the transaction, not in the route.
- **Deal amounts are shown and set by managers only.** A member sees every deal's title, client, contact, stage,
  owner, probability and dates, but not its amount or currency: the deal answers leave both out and set
  `amount_visible` to false, and the deal form and the deal list show no amount. A member's create or update that
  names a non-zero amount or a currency is refused on the field `amount`. A member's zero is no amount given, so it
  leaves the stored amount alone. The funnel's amounts follow the same rule.
- An **activity** is a call, a meeting or a note on a client, on a deal or on a lead, with a date, an author and a
  result. An activity never creates a time session, so a call no longer shows up as unpaid time on an invoice.
- Nothing deletes a client or a deal through the agent endpoint.
- A **lead** is an enquiry before it is a client: a company, a contact name, a phone, an email, a source, a message,
  an owner, a status and a next-step date. It needs at least one of company, contact name, phone or email. The
  status is `new`, `contacted`, `qualified`, `lost` or `converted`; a lost lead needs a reason, and leaving lost
  clears it. Any member records and edits leads and logs activities on them. The owner or a manager moves the status
  and converts; only a manager assigns another owner.
- **Converting** a lead makes, in one transaction, a client (named by the company, else the contact name, else the
  email or the phone; the lead's email is the client's billing email), a contact when the lead names one, and a deal in the
  first open stage. The deal takes the lead's next-step date, and the lead's message becomes its first note. The
  lead keeps the ids of the client and the deal and is closed: it does not convert again and its status does not
  change. A client name the workspace already has refuses the conversion and writes nothing. A member who owns a
  lead can convert it, which creates a client card; the client directory is otherwise a manager's action.
- **Website intake.** A manager makes the workspace's intake key on the CRM page, in the section "Приём заявок с
  сайта". The key is `lk_` and 64 hex characters. It is shown once, with the request that sends an enquiry, and only
  its SHA-256 is stored, so the key cannot be read back later. A new key replaces the old one at once, and revoking
  stops the key. The site sends:

  ```
  curl -X POST https://crm.example.com/api/leads/intake \
    -H "Content-Type: application/json" \
    -H "X-Intake-Key: lk_..." \
    -d '{"company":"Ромашка","contact_name":"Анна","email":"anna@example.test","source":"website","message":"Нужен сайт"}'
  ```

  The answer is `201` with `{"id": 12}` and nothing else. A missing or wrong key is `401`; a session cookie or a Bearer
  token is not accepted there. Bad input is `400` with the `field` that is wrong, and the rule that needs a contact
  names `contact`. The route is limited to 60 requests a minute per address and 30 a minute per key, then `429`. It
  answers any origin for a `POST` with the `Content-Type` and `X-Intake-Key` headers and sends no credentials. An
  enquiry has no owner and starts as `new`. The intake key is not an agent tool.
- **First response** (CRM-16). A lead's first response is the time of its first activity, by anyone, counted from the
  lead's creation. It is stored once in `crm_leads.first_response_at`, in the transaction that records the first
  activity; a later activity does not move it. An activity dated before the lead existed answers at once. The target
  is two hours (`model.LeadResponseTargetMinutes`, set by the owner on 2026-10-25): an answer within 120 minutes is in
  time, a later one is late, and a lead with no activity is waiting for the age it has reached. The leads list shows
  the state on each lead. The measure for a period is `GET /api/crm/leads/response-stats?from=YYYY-MM-DD&to=YYYY-MM-DD`,
  also the `lead_response_stats` tool: the leads created on each day of the period in the workspace time zone (or the
  reader's own, when the workspace has none), how many were created, how many have an activity, how many were answered
  within the target, and the median minutes to the first activity, null while none has one. Any member reads it. A lead
  that already had an activity when this rule shipped took its first logged activity as its response, once.
- **Funnel report** (CRM-17). `GET /api/crm/report/funnel?from=YYYY-MM-DD&to=YYYY-MM-DD`, also the `funnel_report` tool.
  Both days are included and are read in the workspace time zone, as the response stats are (the reader's own zone when
  the workspace has none). The report has four parts:
  - the **pipeline now**: each stage of the workspace in its order, with the number of deals in it;
  - the deals **won and lost in the period**, by the time each entered its current stage (`crm_deals.stage_changed_at`),
    and the win rate `won / (won + lost)`, which is null when nothing was closed in the period;
  - the **overdue** open deals now: an open deal whose next step is before today. Won and lost deals are never overdue;
  - the **leads**: how many are in each status now, the leads created in the period by source (an empty source is shown
    as «не указано»), how many of those became deals (converted over created, null when none), and the first-response
    figures of the same period, which are the response stats, not a second count.

  Who sees what: every member sees every count. Amounts are returned only to a manager, one line per currency, and never
  added across currencies. A member's answer has no `amounts` and `amounts_visible` is false. The role is read in the same
  transaction as the figures, so the workflow decides it, not the route.

  The stage times are stored. `crm_deals.stage_changed_at` is set when a deal is created and when it moves to another
  stage; a move to the stage it is already in keeps the time. `crm_leads.status_changed_at` is set when a lead is created,
  moves status and converts. A row that predates these columns takes its `updated_at` once (migration
  `20261025_crm_stage_times`), so an old deal edited later may show a later time than the one it entered its stage.
- **Next-step reminders** (`internal/reminders`, the hourly pass). An open deal, or a lead in `new`, `contacted` or
  `qualified`, is due when its next-step date is today or earlier in the workspace time zone. Its owner gets one push
  per item on the topic `crm_next_step`, which the person can switch off, and, with SMTP, one email a day listing every
  item due for them. The email is in the language the person last used in a browser session (Russian until then), has
  no secret in it, and links to `/crm`. It is queued in the mail queue like an invoice letter. A won or lost deal, a
  converted or lost lead, an item with no owner and a date after today are not reminded. A person who has left the
  workspace is not reminded either. Each item goes out once a day per channel: a second pass the same day sends
  nothing. A person who muted the topic gets neither the push nor the email, and the day's reminder is not spent on them.

### Team calendar

The section is `calendar` (`/calendar`). An event has a title, a start, an end after the start, a place, notes, an
optional project and client, a list of participants and a flag for shared.

- A **shared** event is visible to the whole workspace. A personal event is visible to its author, its participants and
  the managers.
- The author or a manager edits and deletes an event. Participants are members of the workspace; there are no outside
  guests.
- The agenda is read for a window in the workspace time zone, at most one year long per request.
- An event may be **all-day** (`all_day`): it covers whole days from its first day through its last, both included. The API and the agent send the two days as `YYYY-MM-DD`; the event stores midnight of the first day and midnight after the last. An all-day event is never pushed to a provider calendar (`sync_push` is refused with the field `sync_push`), and a provider's all-day event is not imported.
- The calendar screen shows a week as an agenda, or a month as a grid of six weeks. A day picked in the grid lists its events below it. An all-day event is listed on each day it covers; a timed one on the day it starts.

### Calendar sync with Google and Outlook

A member can connect their own Google Calendar or Outlook (Microsoft Graph) calendar at `/settings/calendar-sync`.
The connection belongs to one member in one workspace. Consent is OAuth 2.0 with PKCE. The state and the verifier are
bound to that member and to the browser session that started the consent, and a state works once. Tokens are sealed with
`PARATRACK_SECRET_KEY`, the same way as the integration secrets, and the raw token is never stored. Without an OAuth
client for a provider (`PARATRACK_GOOGLE_CALENDAR_*` or `PARATRACK_MICROSOFT_CALENDAR_*`, both values or neither) the
sync is off for it, and the page says so.

What goes where:

- **Pull.** The provider's timed events from 30 days back to 90 days ahead become the member's personal events in the
  team calendar. They are not shared, the member is their author, and each is linked to the provider's event ID
  (`calendar_external_links`, origin `provider`). Cancelled events and all-day events are not imported. A recurring
  event arrives as its own instances.
- **Push.** An event the member created carries the switch «Send to my calendar» (`calendar_events.sync_push`). The
  switch is the author's alone, it needs a connection in this workspace, and an imported event never carries it. A
  pushed event is created at the provider and linked (origin `team`).

Conflict rule. The provider wins for a pulled event: when its values change there, the local copy takes them at the
next sync, so a local edit to an imported event lasts only until then. The team wins for a pushed event: when the
provider's copy changes or goes missing, the team's values are written again at the next sync.

Deletions follow the owner of the event:

- A pulled event is removed in the team only when the provider no longer lists it inside the window. A listing that
  fails part way deletes nothing.
- A pushed event that is deleted in the team, or switched off for push, is deleted at the provider.
- A pulled event that the member deletes locally is not imported again while the provider keeps it.

Disconnect rule. Disconnecting deletes that member's tokens, links and pending deletions for that provider. The
imported events stay in the team calendar as ordinary personal events with no link. Events that were pushed stay at the
provider and are no longer synced.

Schedule and failures. Each connection syncs every 15 minutes (the scheduler checks each minute), and a member can
sync now through `POST /api/calendar/sync`, which answers 409 when the member has no connection. A failed attempt keeps
the stored events and records `last_error`: the provider and its HTTP status, or the plain codes `token_rejected`,
`unreachable` and `internal`. A sync of one connection never changes another member's events.

The adapters are checked against local stub servers only. Calls to the real providers, the consent screens and token
refresh against the live service are not verified.

### Agent endpoint (MCP)

`POST /mcp` speaks JSON-RPC 2.0 over HTTP in MCP protocol revisions `2025-06-18` (through `initialize`) and `2026-07-28`
(the version in each request, and the method and tool name repeated in headers), with no sessions. Details and the tool
list are in [MCP.md](MCP.md).

- The only way in is a bearer `pt_` token. A browser cookie is refused, so a page on another site cannot drive the
  endpoint with the person's session.
- The agent gets the rights of the token's owner in the token's workspace, and each tool calls the same workflow as the
  form or the JSON route for that entity.
- A read-only token reads, and every write tool answers with an error that says nothing was written.
- Every write through the endpoint is recorded in the audit log with the action `mcp.write` and the note «агентом через MCP».
- Four actions are requested and never run by the agent: deleting a draft invoice, deleting a draft pay run, reopening an
  approved week, and deleting the workspace. Each request waits in the confirmation queue (Settings, Confirmations) until a
  person confirms or rejects it. Only the owner confirms a workspace deletion, and a request by an admin for it is refused. A project manager may request and confirm only a week reopen; invoice and pay-run deletions stay manager-only and are not shown to a project manager's queue.
- A confirmation runs the same service the page runs for that action, as the person who confirmed it, and records the
  outcome. A refused action stays in the log as failed with its reason, and the Confirmations page lists the settled requests under the waiting ones: done, not done with the reason, or rejected, newest first, 30 at most. A rejection runs nothing. A bearer token cannot
  confirm or reject a request, so the agent cannot approve its own request.

---

## 3. Security

| Control | Detail |
|---|---|
| CSRF | Double-submit cookie + `X-CSRF-Token` / `csrf_token` on every mutation. On TLS the cookie is `__Host-paratrack_csrf`, a name a browser refuses to accept from another site, so a page on a shared parent domain cannot inject a known pair; plain HTTP keeps the legacy name |
| Auth rate limit | login 10/min per IP and email, with a 200/min IP ceiling and a 20/min ceiling per mailbox across all addresses; register 30/min per IP and 10/min per mailbox; forgot 5/min, reset 10/min per IP; the Sentry tunnel 60/min per IP; 429 + `Retry-After`. A full limiter table no longer refuses unseen keys: the per-key budget still holds for every tracked key |
| Headers | `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy`, `Permissions-Policy`, CSP, HSTS on TLS |
| Passwords | bcrypt, cost 12 for new hashes; an existing hash verifies at its own recorded cost |
| Sessions | The cookie is HttpOnly + `Secure` on TLS and lives 30 days. The database stores the token's SHA-256 digest, never the token, with a startup pass that hashes rows written by older binaries. A password change keeps the browser that asked for it and revokes every other session, like the reset link does; a change with no browser session revokes all of them |
| API tokens | high-entropy `pt_`, SHA-256 at rest, raw shown exactly once. A password change or reset deletes the account's API tokens |
| Password reset | 30 min single-use token, always answers `?sent=1` (no user enumeration) |
| Signup confirmation (SEC-01) | A new account starts unverified. Its link (`/verify-email?token=`, 48 h, single use, only the SHA-256 kept) goes by mail, and a password sign-in before it is refused with a fresh link at most once a minute. A completed password reset confirms the address too. Accounts from before the check are unaffected. `PARATRACK_REQUIRE_EMAIL_VERIFICATION=0` turns the check off; the test suites and the QA stand do |
| Two-factor sign-in (SEC-02) | Optional per account. TOTP as an authenticator app reads it (SHA-1, six digits, 30 s, one step accepted either side); the secret is sealed with `PARATRACK_SECRET_KEY`. Set-up is on the profile page and ends with ten one-time recovery codes, shown once and stored as hashes. A code counts once per step. The open step lives five minutes in an HttpOnly cookie and ends after five wrong codes. Turning it off asks the password and a current code. An API token cannot change it. Single sign-on does not ask it: the identity provider decides |
| Single sign-in (SSO) | A sign-in through the provider never enters an account whose address nobody has proven: an unconfirmed registration, or any password-born account while the signup check is off. It is refused to the password-reset flow (`/forgot-password`, error `sso_unconfirmed`), which confirms the address and clears the credentials whoever set them. An account a provider vouched for (created or entered by single sign-in, `users.sso_subject`) passes as before, and a confirmed account passes with the check on |
| Webhooks | `X-Paratrack-Signature: hex(hmac-sha256(secret, body))`, plus the timestamped V2 `X-Paratrack-Signature-V2: hex(hmac-sha256(secret, ts + "." + body))` — verify V2 to refuse a captured delivery replayed later. A manager replaces the secret with `POST /api/webhooks/{id}/secret`: the new one is 32 random bytes in hex, answered once with `Cache-Control: no-store`, and deliveries sent after the rotation sign with it (ADM-13). Localhost and private addresses are refused; the webhooks page explains how to receive a delivery through a tunnel (ADM-20) |
| CSV exports | Names, notes and labels that start like a spreadsheet formula (=, +, -, @, tab) are written with a leading apostrophe, so opening an export in Excel or 1С cannot execute them |
| Client contacts and money | A member sees a client's name, its projects and the time on them. Email, requisites, internal notes, money and invoices reach managers only, on the pages and in `/api/v1/clients` (D-2, ADM-08) |
| Client tags | Every member reads a client's tags. Only a manager sets them, on the client card or with `client_tags_set` (CRM-18) |

---

## 4. HTTP surface

### Public

```
GET  /login /login/2fa /register /forgot-password /reset-password /verify-email
GET  /lang/{code}
GET  /sso/login /sso/callback          (OIDC, env-gated)
GET  /sw.js  /static/  /static/manifest.webmanifest
POST /api/login /api/login/2fa /api/register /api/logout
POST /api/password/forgot /api/password/reset
POST /api/stripe/webhook               (public, HMAC-verified)
POST /api/leads/intake                 (public, X-Intake-Key header; OPTIONS answers the CORS preflight)
```

### Authenticated pages

```
/ /stats /graph /goals /crm /calendar /tags /timesheet /schedule
/payroll /payroll/{id}
/reports /reports/run
/invoices /invoices/{id} /invoices/{id}/pdf /invoices/{id}/exchange.zip
/projects /projects/new /projects/{slug}
/tasks /tasks/{id}
/integrations /integrations/marketplace /integrations/{id}
/settings/team|members|invites|profile|tokens|webhooks|audit|notifications
POST /api/profile/2fa/setup /api/profile/2fa/enable /api/profile/2fa/disable   (a person only: a bearer token gets 403)
/welcome /help
/invites/{token}
```

### Authenticated API

```
/api/sessions  (start, stop, pause, resume, PATCH, DELETE)
/api/sessions/backfill
/api/focus/{name}
/api/timesheet/cell
/api/timesheet/approve  /api/timesheet/reopen   (owner, admin or project manager)
/api/team/modules   (sections choice)
/api/schedule/cell
/api/member/pay
/api/team/stripe
/api/projects /api/projects/{id}
/api/tasks  (list; `?archived=1` for the archive; create)  /api/tasks/{id}  (update)
/api/tasks/{id}/status  /api/tasks/{id}/archive  /api/tasks/{id}/restore
/api/workspace/restore  (raw JSON body of an export, creates a workspace for the caller)
/api/tasks/{id}/activities  /api/tasks/{id}/linkable  /api/tasks/{id}/comments  /api/tasks/{id}/plan-move  /api/tasks/report.csv
/api/goals /api/tags
/api/reports.csv  /api/reports/save  /api/reports/{id}/delete
/api/tokens  /api/tokens/{id}/delete
/api/webhooks  /api/webhooks/{id}/delete  /api/webhooks/{id}/secret
/api/integrations  /api/integrations/{id}/sync|delete  /api/integrations/start
/api/me  /api/external-tasks
/api/push/key  /api/push/subscribe  /api/push/unsubscribe
/invoices  /invoices/{id}/status|delete|pay|paid|payments|letter.eml
/invoices/payments  /invoices/payments/{batch}/allocate|reverse  (finance)
/invoices/{id}/exchange.zip?profile=1c|edo|all&accept_gates=1  (finance)
/projects/{slug}/norm (weekly norm, manager or project manager)
/payroll  /payroll/preview  /payroll/{id}/paid|delete
```

### API v1 (Bearer `pt_…` or session cookie)

```
GET|POST   /api/v1/sessions
PATCH|DELETE /api/v1/sessions/{id}
GET        /api/v1/me
GET        /api/v1/members
GET        /api/v1/projects
GET        /api/v1/clients
GET        /api/v1/tags
GET        /api/v1/tasks
GET        /api/v1/reports/summary
```

`GET /api/v1/sessions` returns **both** closed and still-running sessions. Paged newest first: `?limit=` (default 100, max 500), and `next_cursor` from the response goes back as `?cursor=` for the next page.

---

### Agent endpoint

```
POST /mcp      JSON-RPC 2.0, Authorization: Bearer pt_…, no session cookie
```

## 5. Data model (Postgres)

Core tables: `users`, `teams`, `memberships`, `activities`, `sessions`, `projects`,
`tags`, `session_tags`, `goals`, `saved_reports`, `password_reset_tokens`, `tasks` (a task belongs to a project; `activities.task_id`
holds at most one task per activity).

Wave tables: `api_tokens`, `integrations`, `external_tasks`, `invoices`, `invoice_lines`,
`audit_log`, `webhooks`, `webhook_deliveries`, `payroll_runs`, `payroll_lines`, `payroll_run_weeks`,
`invoice_payments`, `invoice_payment_batches`, `session_pauses`, `timesheet_approvals`,
`schedule_entries`, `push_subscriptions`, `settings` (VAPID keys).

CRM and calendar tables: `client_tags` (one row per client and tag, the name checked to 1 to 40 characters with no comma), `crm_contacts`, `crm_deals` (stage is a key of its workspace's stages, probability 0 to 100,
`project_id` is the project a won deal made, `stage_changed_at` is when it entered its current stage),
`crm_stages` (a workspace's pipeline, unique key per workspace; rows appear on the first write to the stages),
`crm_activities` (kind checked; `lead_id` for an activity on a lead), `crm_leads` (status checked, `converted_deal_id`
and `converted_client_id` set once, `first_response_at` set by the first activity, `status_changed_at` set by every status change), `crm_intake_keys` (one row per workspace, keyed by the SHA-256 of the key),
`calendar_events` (`shared`, `sync_push` and `all_day` as 0 or 1), `calendar_event_participants`, `crm_reminders` (one row per item, channel and
workspace day; its primary key is the once-a-day claim of a next-step reminder). Calendar sync: `calendar_connections` (one row per member,
provider and workspace; the two tokens sealed, `last_synced_at` and `last_error`), `calendar_oauth_states` (the SHA-256 of the state and of
the session, the verifier sealed, removed when used), `calendar_external_links` (one row per event that exists on both sides, origin
`provider` or `team`, unique per member, provider and external ID) and `calendar_external_tombstones` (`delete` for a pushed copy to remove,
`ignore` for a pulled event that must not come back).
Times are text in the usual format and money is integer cents.

Rules worth knowing:

- All domain data is `team_id`-scoped
- `teams.owner_id` is `NOT NULL` → fixtures must insert users before teams
- Nullable TEXT/INTEGER scans need `sql.NullString` / `sql.NullInt64`
- Queries use `?` placeholders; `db.Conn` rebinds them to `$1, $2, …`
- `columnMigrations` runs before `uniqueMigrations`

---

## 6. Offline mode & push

**Offline** (`web/src/offline/`)

- Service worker at `/sw.js` (root scope `/`) caches the app shell; pages are network-first
- Offline banner: `Offline — changes will sync when you reconnect`
- Serializable same-origin `fetch` mutations are queued in `localStorage` with their body encoding
- Each queued item carries a random `key`, sent on every replay as `Idempotency-Key`. The server
  stores the status of a finished write under `(user, key)`, so a replay whose first response was
  lost returns that status and does not write again. A refused write releases its key. A claim
  that never finished is taken over after 2 minutes.
- On reconnect or page load the queue drains; only **2xx** dequeues. A failed item stays first in line and offers retry or explicit removal. Unsupported bodies and cross-origin URLs are not queued or replayed.

**Push** (`Settings → Notifications`)

- VAPID keys generated and stored in the DB
- `GET /api/push/key` → `{ publicKey }`
- `POST /api/push/subscribe` (`endpoint`, `p256dh`, `auth`) / `POST /api/push/unsubscribe`
- Events: session stopped, invoice paid, payroll paid, goal threshold

---

## 7. Client extension

`extension/` — MV3 **popup-only** (no content scripts, no `scripting`).
Popup timer + task picker. Config (base URL + `pt_` token) in `chrome.storage.local`.
`host_permissions` must list every origin reached.

---

## 8. Run

```bash
# dev
go run ./cmd/paratrack web --addr 127.0.0.1:8888

# production build (static, no CGO)
CGO_ENABLED=0 go build -ldflags='-s -w' -o paratrack ./cmd/paratrack

# UI assets
make ui
```

Env knobs: `PARATRACK_SMTP_*`, `PARATRACK_JIRA_SITE`, `PARATRACK_GITLAB_SITE`,
`PARATRACK_STRIPE_KEY`, `PARATRACK_STRIPE_WEBHOOK_SECRET`,
`PARATRACK_OIDC_ISSUER`, `PARATRACK_OIDC_CLIENT_ID`, `PARATRACK_OIDC_CLIENT_SECRET`,
`PARATRACK_GOOGLE_CALENDAR_CLIENT_ID`, `PARATRACK_GOOGLE_CALENDAR_CLIENT_SECRET`, `PARATRACK_MICROSOFT_CALENDAR_CLIENT_ID`,
`PARATRACK_MICROSOFT_CALENDAR_CLIENT_SECRET` (calendar sync; the redirect URI is `<PARATRACK_PUBLIC_URL>/settings/calendar-sync/<provider>/callback`),
`PARATRACK_PUBLIC_URL` (required HTTPS origin in production),
`PARATRACK_REQUIRE_EMAIL_VERIFICATION` (on unless `0`: a new account confirms its address before its first sign-in),
`PARATRACK_SMTP_ALLOW_PLAINTEXT` (`1` only for a relay without STARTTLS beside the binary),
`PARATRACK_TRUSTED_PROXIES` (comma-separated CIDR ranges for reverse proxies;
forwarded host/proto/IP headers are ignored from all other peers). The public
HTTPS origin marks cookies and HSTS secure behind a TLS terminator; trusted
proxy ranges remain necessary before forwarded headers affect request data;
`PARATRACK_INTEGRATION_ALLOW_PRIVATE` (explicitly allow private Jira/GitLab
addresses; default is to allow public destinations only).

---

## 9. QA

CI runs static, architecture, dependency, race-enabled Go and browser E2E gates
for pushes and pull requests targeting `main` or `master`. The expanded product,
business-logic and offline acceptance suites are manual; their last recorded
results are in [QA.md](./QA.md) and are not a claim about the current working
tree.

```bash
go test ./...                                   # unit + integration
. .venv/bin/activate
python e2e/qa_full.py                           # UI / visual (Playwright + screenshots)
python e2e/qa_logic.py                          # business-logic math (HTTP)
python e2e/qa_offline_push.py                   # offline + push
```

---

## 10. Known limitations

- Stripe Checkout is wired but untested against a real provider; OIDC is tested against a live Dex (full SSO cycle, November 2026)
- Live provider import needs real PATs (no sandbox credentials in-repo)
- `NextInvoiceNumber` returns an advisory display value; concurrent reads may return the same value, while invoice draft creation allocates under a workspace lock. Payroll numbers are allocated inside atomic payroll draft creation.
- Rate limiting is per-process (single-binary target), with at most 10,000 tracked keys per limiter; when full, unseen keys fail closed until cleanup frees capacity
- Two-factor sign-in is per account: nothing requires it for owners or admins, and the email change in the profile does not ask for a fresh confirmation of the new address
- Approval is per workspace week or per member within a week. A workspace-wide approval covers every member; a per-member approval covers only that person's time.
- A pay run cannot cover the current week, because the week must end and be approved first.
- Pay runs are hourly or a fixed monthly salary per calendar month the run touches; there is no per-piece scheme.
- The team calendar has no recurring events. Google and Outlook sync is verified against stub servers only; the real providers, their consent screens and token refresh against the live service have not been tested. Sync reads the whole window on each run instead of an incremental sync token, and all-day events are not imported.
- The agent endpoint answers with plain JSON. It has no streaming and no OAuth; it accepts one message per request, not batches.

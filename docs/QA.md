# QA

## Automated CI gates

GitHub Actions is the source of truth for pushes and pull requests targeting
`main` or `master`. It runs these gates:

| Job | Commands / coverage |
|---|---|
| UI build | `npm ci`, `npm run build`, `npm run typecheck`, `npm run test:unit` |
| Architecture | `make verify` (tidy -diff, vet, staticcheck v0.8.2, govulncheck, build, architecture rules, UI typecheck and unit tests) |
| Go tests | `go test -race -count=1 -timeout 30m -p 8` over `scripts/go-packages.sh`, plus coverage for `internal/db`, `internal/web` and `internal/timeparse` |
| Browser E2E | `test_dashboard`, `test_timer_dashboard`, `test_clients`, `test_client_billing_period`, `test_tasks`, `test_revoke`, `test_invite_link_actions`, `test_workspace_move`, `qa_full`, `test_invoice_form_submits`, `test_invoice_unapproved_weeks`, `test_invoice_payment_batch`, `test_mobile_navigation`, `test_screen_regressions`, `test_react_navigation`, `a11y_check`, `test_click_budget`, `test_reflow`, `test_keyboard_focus`, `test_a11y_tree` |

`make e2e` and `.github/workflows/ci.yml` run the same browser checks, with only
the accessibility checks in a different local order. The fast-timer and
payment-batch suites are part of both lists.

## Focused automated gates

The full Go gate includes the new database, workflow, HTTP, CLI and document
format tests. For a shorter loop:

```bash
RACE=0 scripts/test.sh -run 'ProjectManager|PayrollPreview|PayrollSelection|PayrollFilter|PayrollRecalculate|InvoicePaymentBatch|SessionPause|TrackedIntervals|ActiveTimer|Exchange' \
  ./internal/model ./internal/db ./internal/dashboard ./internal/payroll ./internal/web ./internal/cli ./internal/documentformat
npm --prefix web run typecheck
npm --prefix web run test:unit
```

Coverage by area:

- **Project manager:** role capabilities, transaction-level authorization,
  operational project/schedule writes, approvals and invitations, team reads,
  money endpoint refusals, raw React/JSON money stripping, payroll self-read
  refusal, planner reminders, and a report-builder test that fails if an
  hours-only report calls a rate, currency or billing-rule reader.
- **Payroll selection:** preview/create parity, excluded weeks, already paid
  member-weeks, unapproved windows, overlap identities, stale fingerprints,
  member filters, per-person recalculation fingerprints and preserved week
  selection.
- **Payment batches:** one receipt across invoices, remainder allocation,
  full and partial reversal, invoice state recomputation, legacy journal views,
  cash counted once and debt counted from allocations.
- **Fast timers and pause history:** quick-start model filtering, start by
  activity ID, transactional pause rows, interval reconstruction, exact
  sum/union/overlap and the legacy fallback that omits an unverifiable union.
- **Exchange package:** deterministic archive layout, manifest and whole-file
  hashes, unsigned status, CSV formula neutralization, XML/XSD validation,
  limits and the offline CLI verifier.

## Project manager role

Here and below, **manager** means owner or admin (`CanManage`). The separate
`project_manager` role is `CanPlan` and `CanReadTeam`, not `CanManage` or
`CanReadFinance`. The role has a focused automated gate:

```bash
RACE=0 scripts/test.sh -run 'ProjectManager|BuildHoursOnlyNeverReadsMoney|ExistingRoleCapabilities' \
  ./internal/model ./internal/db ./internal/reports ./internal/reminders ./internal/web
npm --prefix web run typecheck
```

It covers role capabilities, database authorization, operational project and
schedule writes, timesheet approval, invitation assignment, team reads, money
endpoint refusals, raw React/JSON money stripping, payroll self-read refusal,
planner reminders and a report builder that fails the test if it calls a rate,
currency or billing-rule read.

Manual acceptance for the role:

1. Assign `project_manager` to a member and open Stats, Schedule, Timesheet,
   Projects, Tasks, Goals, Tags and Reports: team plan, fact, load and people are
   present; rates, budgets, invoices, payroll, payments and own pay are not.
2. Create a project and edit its name, colour, client, lead, deadline and hour
   estimate. The form has no rate, budget, currency or billable control, and a
   forged money field is refused without changing the project.
3. Approve and reopen a finished week, decide a time-edit request, plan another
   member and set a goal or tag. Direct edits of another member's session remain
   refused.
4. Run a billable report with `money=1`: HTML and CSV stay hours-only. API v1
   members and MCP member/project answers carry no compensation or rate fields.
   The report builder must not call the pricing readers at all.
5. Open `/invoices`, `/payroll`, `/accounting`, `/settings/money`,
   `/settings/members`, `/settings/audit` and `/export/workspace.json`: each is
   refused. The profile has no pay card, and CRM answers set
   `amount_visible:false` without `amount_cents`.
6. Through MCP, create or update a project without money fields, plan a cell,
   set a goal and approve a finished week. Calls carrying a rate, budget,
   currency or billing flag are refused; invoice and payroll tools are refused.
7. Open `/settings/agent-actions` directly: a project manager can request and
   confirm a week reopen, while invoice and pay-run deletion requests are not
   available to that role.

Payment and exchange acceptance:

1. Record one receipt and allocate it to two sent invoices of the same client and
   currency. The invoice statuses change only when allocations cover their totals.
   A different client or currency, a duplicate allocation, an over-allocation or
   a non-sent invoice is refused without writing a partial batch.
2. Leave a remainder, then allocate it later. The receipt total stays unchanged,
   the remainder reaches zero, and the payment ledger contains one cash row.
   Outstanding debt counts allocations, not the unallocated receipt.
3. Reverse one allocation and then the whole batch. The journal keeps negative
   rows, invoice statuses return to sent, and effective cash nets to zero. A
   second whole-batch reversal is refused; no history is deleted.
4. Download `/invoices/{id}/exchange.zip?profile=all&accept_gates=1` from a sent invoice. Verify
   every manifest hash offline with `paratrack documents verify`, then confirm
   the package is marked unsigned. Compare the optional `--sha256` with
   `X-Content-SHA256`. A draft, missing gate or missing INN is refused.
5. Before production use, import the 1C XML into a real 1C configuration and pass
   the UPD XML through an EDO operator test contour with a test certificate.
   These are external gates: the automated verifier does not perform the import,
   operator validation, signing or receipt.

The expanded QA suites below are manual acceptance runs. Their counts are the
last recorded snapshot and do not prove the current working tree or a specific
commit; use the CI run for commit-specific status.

## Last recorded manual QA snapshot

| Suite | Command | Result |
|---|---|---|
| Unit + integration | `go test ./...` | 60 packages; the full gate runs in CI, see above |
| UI / visual | `python e2e/test_dashboard.py` | **182/182** |
| Business logic | `python e2e/qa_logic.py` | **66/66** |
| Offline + push | `python e2e/qa_offline_push.py` | **13/13** |
| React navigation | `python e2e/test_react_navigation.py` | **pass at 1440/820/390 px + member roles** |
| Screen regressions | `python e2e/test_screen_regressions.py` | **pass (late reply, search focus, graph error, goals zone, payroll exports)** |
| Accessibility | `python e2e/a11y_check.py` | **0 below AA, 0 control edges under 3:1, 0 label-in-name misses** |
| Reflow and text spacing | `python e2e/test_reflow.py` | **45/45** — 320px (400% zoom), 640px (200% zoom) and WCAG 1.4.12 spacing, 15 routes |
| Keyboard | `python e2e/test_keyboard_focus.py` | **13/13** — every Tab stop changes the control's look, first stop is the skip link, forty Tabs stay in the page |
| Accessibility tree | `python e2e/test_a11y_tree.py` | **96/96** — a name for every control (Chrome's own tree), one `h1` first, no skipped level, every aria reference resolves, `alt` and `lang` |

Recorded 2026-11-19 against a throwaway Postgres. The business-logic and
offline suites compute their dates from the run day (they used to pin absolute
September dates that aged out of the API's default window), choose the
workspace sections the way the welcome screen does, resolve ids from the React
bootstrap JSON, and read the raw API token out of the creation response —
so they no longer depend on server-side markup that the React screens
replaced.

Screenshots: `e2e/screenshots/qa/`, `e2e/screenshots/qa-logic/`, `e2e/screenshots/offline-push/`.

Mutating QA scripts default to the local server at `http://127.0.0.1:8888`.
Start the local service with `make e2e-up` before running them. Set
`PARATRACK_BASE` explicitly when intentionally targeting another deployment.

---

## UI / visual matrix (`e2e/qa_full.py`)

| Block | Checks |
|---|---|
| A. Auth | register, login, logout, forgot-password reachable, lang switch on public pages |
| B. Timer | start, pause, resume, focus, stop, backfill, dashboard refresh, collapsed form and swipe focus |
| C. Dashboard | active sessions, focus button, duration readout |
| C2. React projects | project list cards/archive filter; create form submits through the existing handler; detail history and edit form submit through existing handlers |
| C3. React goals | create and delete through existing API; progress refreshes from the progress endpoint |
| C4. React tags | create/delete controls; tag list returns session usage counts |
| C5. React graph | ECharts canvas, scoped period links, responsive legend toggle and theme redraw |
| C6. React timesheet | week navigation, responsive grid and cell updates refresh row/day/week totals |
| C7. React payroll | pay-run form, unapproved-time refusal, run creation/number and the month-close refusal; payroll exports are also checked by the screen-regression suite |
| C8. React schedule | week navigation and project selection; role-aware editable cells autosave and refresh row totals; no-project and member empty states |
| C9. React invoices | unbilled and unassigned activity; project selection prefills client details; invoice generation; detail status, PDF, act, print, email and receipt actions |
| C10. React stats | period/person/project/tag filters preserve scope; saved reports; project/activity totals; inline session edits, tag changes and delete refresh the filtered view |
| C11. React reports | report template gallery; date range form; result totals and billable columns; CSV export and print actions |
| C12. React export | session CSV date-range validation; summary report navigation respects permissions and workspace modules |
| C13. React integrations | provider-specific credential hints; connect and delete forms; marketplace availability/connected states; task sync and timer start actions |
| C14. React API tokens | expiry and read-only creation options; raw token shown once with copy action; existing-token metadata and delete actions |
| C15. React profile settings | profile name and password forms retain their existing endpoints and validation; disabled email; success and error flashes |
| C16. React personal preferences | duration, week start, time zone, default project, dashboard blocks, section visibility and four-tab limit save through the existing preferences endpoint |
| C17. React notifications | browser subscription state; subscribe/unsubscribe via existing push APIs; permission, unavailable browser and request failure messages; device count and event list |
| C18. React workspace settings | rename, currency, invoice requisites, billing rounding and logo, Stripe credentials, workspace creation and deletion forms preserve the existing routes |
| C19. React members | role, pay, capacity, remove-member and owner-transfer forms remain role-aware; the six-role matrix is covered by the focused Go and manual role gates |
| C20. React invites | create with optional email delivery; live links, used/expired state, and revoke actions |
| C21. React sections and welcome | presets, custom module selection, manager-only section behavior and onboarding skip/persist paths |
| C22. React webhooks | endpoint creation with URL, secret and event checkboxes |
| C23. React audit | latest 100 workspace events, translated action names and empty state |
| C24. React import | provider-specific fields/hints, preview list, timezone capture and confirmation run retain existing import handlers |
| C25. React help | all translated feature guides, keyboard shortcuts and settings links |
| C26. React invite acceptance | invalid, expired, used, anonymous and signed-in states; accept and logout actions retain existing routes |
| C27. React authentication | login/register and password recovery/reset forms keep CSRF, redirect target, SSO link, validation and error/info states |
| C28. React completion act | issuer/client details, item totals, VAT/receipt, PDF download and print preserve the invoice document values |
| C29. React application shell | desktop navigation and More menu; permission/module filtering; workspace switch forms; account/logout links; responsive phone tabs and More sheet; language/theme/install controls; skip link and main landmark |
| D. Stats | period tabs, project/tag filters, saved reports, session cards |
| E. Graph | ECharts canvas, series, themed tooltip |
| F. Tags | create, attach, delete (confirm dialog) |
| G. Projects | create, estimate card, billable rate |
| H. Timesheet | week grid renders, cell edit |
| I. Schedule | people×week grid, cell edit |
| J. Invoices | generate, number, PDF download, manual payment link, Mark paid |
| K. Payroll | create run, number |
| L. Reports | 4 templates run |
| M. Integrations | providers list, connect form |
| N. Tokens | create, raw shown once, delete |
| O. Webhooks / audit | create webhook, audit rows |
| P. i18n / theme | RU + EN dashboard, toast position bottom-right |
| Q. PWA | manifest + service worker registered |
| R. API v1 / Bearer | summary + sessions with `pt_` token |
| S. Mobile | no horizontal overflow on `/`, `/stats`, `/invoices` |

### New focused browser suites

| Suite | What it proves |
|---|---|
| `e2e/test_timer_dashboard.py` | Compact/collapsible start form, `n`, exact sum/union for overlapping timers, immediate pause/focus/stop, stop-all cleanup, one-request task quick start and a 320 px dashboard |
| `e2e/test_invoice_payment_batch.py` | One receipt across two sent invoices, a later remainder allocation, invoice-specific exchange download, both XML formats, unsigned manifest and every entry hash |

`e2e/test_webhook_test_run.py` also exists for the webhook test button, but it is
not yet invoked by `make e2e` or CI. The detailed payroll selection/fingerprint
and paid-member-week rules are covered by Go tests rather than by `qa_full.py`;
the browser matrix above does not claim them.

## Business-logic matrix (`e2e/qa_logic.py`)

| Block | Proven math |
|---|---|
| A. Timer | backfill `09:00→11:30` = **9000 s** in `/api/v1/sessions` |
| B. Invoices | 2 h 30 m × 40.00/h = **100.00**, `INV-…`, PDF `%PDF` |
| C. Timesheet | cell 120 m → **2h**; cell 0 clears a day that has only the synthetic grid session |
| D. Estimates | 600 m = **10h** / 2h tracked |
| E. Payroll | `PAY-YYYY-NNN` from tracked time × 100.00/h |
| F. Reports | 5 of the 7 catalog templates render in this script; CSV `key,hours,seconds,rate,amount,currency,share` |
| G. Marketplace | 11 cards |
| H. API | `pt_` bearer works on `/api/v1/*`; bad token → 401 |
| I. Webhooks / audit | webhook created, audit rows present |
| J. Security | `DENY` / `nosniff` / CSP / HSTS; bad CSRF → 403; login → **429** after 10 |
| K. i18n | RU + EN switch |
| L. CSV | `text/csv` export with data rows |

## Offline + push (`e2e/qa_offline_push.py`)

| Check | Proof |
|---|---|
| Service worker | registered, scope `/`, active |
| Offline banner | appears on `offline` |
| Mutation queue | `POST /api/start` queued **with body** |
| Flush | queue drains on reconnect, session actually created |
| Sensitive mutations | login, password, integration, push and payment bodies are not queued |
| VAPID | `GET /api/push/key` returns `publicKey` |
| Push page | controls and status are present; behavior stays module-scoped; translated messages are bound |
| Enable push | status updates (no silent click) |
| Subscribe / unsubscribe | 200 |
| PWA manifest | `display: standalone`, 2 icons |
| Page errors | none |

---

## Bugs found and fixed in this pass

1. **`/projects` returned 500** — `{{.T}}` inside a `{{range}}` on `projectListRow`
   (`can't evaluate field T`). Switched to `{{$.T}}`.
   *Class: template range + missing `T()` on the row type.*

2. **Same-day invoices and pay runs were rejected** (`bad period`) — the check was
   `end.After(start)`, so `start == end` failed. Now only `end.Before(start)` is an error;
   the exclusive-end expansion below already turns a single day into `[start, start+1d)`.

3. **Unassigned (no-project) time landed on invoices at rate 0** — `COALESCE(p.billable, 1)`
   made a NULL project look billable. Now rows without a project are skipped.

4. **`/api/v1/sessions` omitted still-running sessions** — it only queried
   `ListClosedSessionsInRange`, so a client could `POST` a session and never `GET` it back.
   Active sessions in the window are now appended.

5. **Offline queue dropped request bodies and treated HTTP 400 as success** — a replayed
   `POST /api/start` sent only `csrf_token` and was dequeued anyway. The queue now stores
   the body and only dequeues on 2xx.

6. **Push settings silently did nothing** — `html/template` double-escapes `{{printf "%q"}}`
   inside `<script>`, which is a JS syntax error. Messages moved to `data-msg-*`
   attributes and behavior now lives in an ES module without a `window` global.

7. **Service worker had scope `/static/`** — a script at `/static/sw.js` cannot control `/`.
   Now served at `/sw.js` with `Service-Worker-Allowed: /`.

---

## Contract notes for test authors

These are real field names — wrong ones silently fail with 303 + flash:

| Endpoint | Fields |
|---|---|
| `POST /api/start` | `activity` (**not** `name`) |
| `POST /api/sessions/backfill` | `activity`, `start`, `end`, `note` |
| `POST /api/timesheet/cell` | `activity_id`, `date`, `minutes` |
| `POST /projects/new` | `name`, `slug`, `color`, `rate`, `budget`, `currency`, `deadline`, `client_id`, `lead_user_id` |
| `POST /projects/{slug}` | `name`, `color`, `estimate_minutes`, `rate`, `budget`, `currency`, `billable`, `archived`, `deadline`, `client_id`, `lead_user_id` |
| `POST /invoices` | `client`, `start`, `end`, `notes`, `project_id`; the current form also sends `contract`, `client_entity_id`, `client_email`, `client_details`, `due`, `by_person`, `update_client_card`, `confirm_unapproved` |
| `POST /payroll` | `start`, `end`, `notes`, optional repeated `user_id` / `excluded_week`, `expect`, `confirm`, `overlap_reason` |
| `GET /payroll/preview` | `start`, `end`, optional repeated `user_id` / `excluded_week`; returns the selection and `fingerprint` |
| `POST /invoices/payments` | `client_name`, `currency`, `amount`, `paid_on`, `note`, repeated `allocations[N][invoice_id]` / `allocations[N][amount]` |
| `POST /invoices/payments/{batch}/allocate` | repeated allocation fields and optional `note` |
| `POST /invoices/payments/{batch}/reverse` | `note` (required) |
| `POST /api/member/pay` | **`user_id`**, `hourly_pay`, `capacity_minutes`; the current form also sends `pay_kind`, `monthly_pay`, `bill_rate`, `employed_from`, `work_days_sent` and `work_day` |
| `POST /api/activities/{id}/project` | **numeric** `project_id` (slug → 400) |

Other traps:

- Money and multi-digit numbers are split across HTML tags — assert on stripped text
- `html/template` + `{{printf "%q"}}` inside `<script>` is double-escaped — use data attributes
- Only closed sessions are invoiced; a running timer is not priced until it is stopped
- `locator("form").first` on paratrack pages is the hidden workspace-switcher
- Playwright `page.request.*` does not send `X-CSRF-Token`

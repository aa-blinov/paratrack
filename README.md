# paratrack

Time tracking that turns into an invoice. Several timers run at once, the week lands in a timesheet, and the same minutes become a client invoice or a team payout. It works in the browser and on a phone, and one `docker compose` puts it on your own server.

[Site](https://aa-blinov.github.io/paratrack/) | [Documentation](https://aa-blinov.github.io/paratrack/docs/) | [Open the service](https://paratrack.duckdns.org/register)

![The dashboard: three timers run at once, and the block of unbilled work sits below](site/assets/shots/dashboard.webp)

[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE) [![Commercial license](https://img.shields.io/badge/license-commercial-green)](COMMERCIAL_LICENSE.md)
[![CI](https://github.com/aa-blinov/paratrack/actions/workflows/ci.yml/badge.svg)](https://github.com/aa-blinov/paratrack/actions/workflows/ci.yml)

---

## Quick start

Docker and docker compose are all the machine needs. The image builds the CSS, runs the Go test suite against a temporary Postgres of its own, and compiles the binary; a Postgres container sits beside it and holds the data.

```bash
git clone https://github.com/aa-blinov/paratrack
cd paratrack
cp .env.example .env   # set POSTGRES_PASSWORD and PARATRACK_SECRET_KEY
docker compose up -d --build
# -> http://127.0.0.1:8000/register
```

The data lives in Postgres and nowhere else, in the `pgdata` volume. The schema is created and migrated at startup. Mail, single sign-on, Stripe, a domain with HTTPS, backups to S3 and updates are described in the documentation: [Your own server](https://aa-blinov.github.io/paratrack/docs/self-host/).

Without Docker, Go 1.27 and any Postgres 17 will do:

```bash
export PARATRACK_DATABASE_URL='postgres://postgres:dev@127.0.0.1:5432/postgres?sslmode=disable'
export PARATRACK_ENV=development PARATRACK_PUBLIC_URL=http://127.0.0.1:8000
make build    # builds the CSS and the React bundle (npm ci + Tailwind + Vite)
./paratrack web --addr 127.0.0.1:8000
```

The CLI works against the same database and resolves the workspace with the lowest id:

```bash
paratrack start layout      # start a timer
paratrack stop              # stop it
paratrack stats             # the numbers for today
paratrack help              # every command
```

## What it does

- Several timers at once, with immediate daily controls. While a timer runs, the start form collapses to `New timer` and `Quick start`; open tasks and project activities start in one action. Pause, resume, `Only this` and a single stop are immediate, stop keeps an undo, and stop-all asks once. Pause gaps are stored with the session, so the dashboard can show both the sum of open timers and their exact union; a legacy timer with unverifiable pause history shows no invented union. Backdated entries take free text: "yesterday 14:00", "2 hours ago". A running timer is visible on every page and on the phone.
- Time broken down. Statistics by project, activity, person and tag, with a session editable in the table itself. The weekly timesheet, minutes by hour of the day, goals for the day, the week and the month, saved reports.
- Invoices from tracked time. A client invoice built from tracked time: PDF, a completion act, an email with the files attached, a Stripe Checkout integration when configured, and a "My tax" receipt. Stripe is wired but has not been verified against a live provider account. Each line's time is rounded to 0.01 h (36 s) and priced from the rounded hours, so hours × rate = amount holds to the cent. Workspace rules cover rounding to 6, 15, 30 or 60 minutes, the invoice number prefix, the logo and VAT. One incoming payment can cover several sent invoices of the same client and currency, leave an unallocated remainder and allocate it later; reversals append negative rows instead of deleting history. A sent invoice with nothing paid is voided with a reason: the number stays used and the hours can be billed again.
- 1C and EDO document packages. A sent or paid invoice downloads a deterministic ZIP with the invoice and act PDFs, a formula-safe session CSV, EnterpriseData 1.21 object XML and an unsigned UPD 5.03 XML. `paratrack documents verify` checks the package layout and SHA-256 hashes offline. The package is prepared for import; real 1C import and EDO operator validation, signing and receipt remain external gates, not completed product claims. See [docs/DOCUMENT_EXCHANGE.md](docs/DOCUMENT_EXCHANGE.md).
- Budget alerts and payouts. A ceiling in money per project, counted from what was tracked, with a forecast that adds the plan from tomorrow. At 80% and at the crossing the people timing that project hear about it, by push and by mail. Payouts to members at their own rates or as a monthly salary counted by the month's working days, with bonuses and deductions, seven ready reports in HTML, Excel and CSV, and a schedule with the load of the next four weeks. A pay-run preview selects members and whole weeks, excludes already paid member-weeks, separates unapproved time and submits a fingerprint; changed time, rates or overlaps refuse creation instead of writing different money. Draft recalculation opens as a per-person preview and uses the same confirmation rule.
- Clients, deals and tasks. A client card holds the requisites, the billing email, the currency and the rates a sent invoice keeps as it went out. A CRM funnel of deals and leads with a next step, contacts, the history of calls and meetings, and leads taken from a site. A task board and table whose activities collect the time, with dependencies, files and a GitHub Projects import. A team calendar with Google and Outlook sync.
- Teams and roles. Workspaces, the roles owner, admin, project manager, accountant, viewer and member, invitations by link, transfer of ownership. A member sees only their own time, and client rates stay with the managers. A project manager plans team work and reads team time without money; a manager approves a timesheet week and a payout refuses time from an unapproved one. An accountant reads money and records payments without editing documents, rates or time; a viewer reads the workspace and writes nothing. A closed month locks its time, invoices and pay runs, and remembers who closed it.
- Workspace setup. At registration you pick a set of sections: "For myself", "Freelancer", "Studio: start", "Studio or team". The duration format, the first day of the week, the time zone, the dashboard blocks, the menu sections and the bottom bar on the phone are yours to change.
- Other tools. Tasks from GitHub, GitLab, Jira, Trello, Asana, ClickUp, Todoist and Notion, each with a one-click timer start. History imported from Toggl, Harvest and Clockify. A REST API with tokens and pagination, an MCP endpoint an agent can drive, signed webhooks, an audit log, OIDC single sign-on, a Chrome extension and a CLI.
- Phone and offline. It installs on the home screen as an app. Without a network the actions queue up and go out later, stamped with the moment you pressed the button. Push notifications about your own events.

The interface is in Russian by default, with English also available. Light and dark themes.

## Screenshots

| The timesheet | An invoice |
| :---: | :---: |
| ![The timesheet: activities in rows, days in columns, minutes in a cell](site/assets/shots/timesheet.webp) | ![An invoice: the requisites, the lines of work, the total](site/assets/shots/invoice.webp) |

| Statistics for a week | The dark theme |
| :---: | :---: |
| ![Statistics for a week: the breakdown, the filters, editing in place](site/assets/shots/stats.webp) | ![The dashboard in the dark theme](site/assets/shots/dashboard-dark.webp) |

The screenshots are taken on demo data.

## How it works

```
browser -> internal/web --+
                          +-> feature workflows -> internal/db -> PostgreSQL 17
CLI ----> internal/cli ---+
```

One Go binary, no CGO. The screens and the shared navigation shell are React 19 on shadcn/ui and Tailwind v4, and both transports talk to the same workflows: the pages load their data as typed JSON from the Go shell, and the actions under `/api` answer JSON. The React bundle and the stylesheets are embedded in the binary with `go:embed`, and no asset is fetched from a CDN.

| Path | What it holds |
| --- | --- |
| `cmd/paratrack/` | The process root: configuration, the service graph, the lifecycle. |
| `internal/web/` | The HTTP adapter: routes, view models, the JSON API and the MCP endpoint. |
| `internal/cli/` | The CLI adapter: command parsing and terminal output. |
| `internal/appmodel/` | Application commands and results that both transports share. |
| `internal/<feature>/` | The feature workflows: auth, teams, tracking, invoicing, payroll, scheduling, reporting, webhooks, push. |
| `internal/documentformat/` | Deterministic exchange ZIPs, XML, manifests, validation and offline verification. It has no authorization or persistence policy. |
| `internal/db/` | Postgres: the schema, the migrations, the queries and the transaction-level authorization rules. |
| `internal/model/` | Domain types that know nothing about a transport. |
| `web/` | The React and Tailwind sources, built by `make ui`. |
| `site/` | The landing page and the user documentation, published on GitHub Pages. |
| `extension/` | The Chrome extension (MV3). |
| `e2e/` | The Playwright checks. |
| `docs/` | ARCHITECTURE, PRODUCT, QA, JOURNEY and the screen notes. |

Every page and every `/api/*` call goes through `requireAuth`: a session cookie or an `Authorization: Bearer pt_…` token. Every read is scoped to the workspace, and for a member it is scoped to their own sessions as well.

Money is integer cents. A line's time is rounded to hundredths of an hour and priced from the rounded value, so the total on the screen, in the PDF and in the payout agree.

The dependency map, the resource ownership and the rules between the layers are in [docs/architecture.md](docs/architecture.md). The SQL lives in `internal/db/schema.sql`, and the startup migrations and the compatibility with older databases belong to `internal/db`.

## Configuration

The compose app reads a `.env` file. [.env.example](.env.example) holds what the compose file needs, and [Your own server](https://aa-blinov.github.io/paratrack/docs/self-host/) lists every variable with its default.

| Variable | Default | What it does |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | none | The password of the Postgres container. Required. |
| `PARATRACK_DATABASE_URL` | none | The Postgres connection string. Required. |
| `PARATRACK_DB_MAX_CONNS` | `20` | Maximum open Postgres connections; an unset or invalid value keeps the default. |
| `PARATRACK_ENV` | `production` | `development` and `test` relax the secret-key and the HTTPS rules. |
| `PARATRACK_PUBLIC_URL` | none | The canonical origin for reset, invite, SSO and payment links. Required outside development and test, and it has to be `https` there. |
| `PARATRACK_SECRET_KEY` | none | Encrypts integration tokens, Stripe keys and webhook secrets at rest (AES-256-GCM). Required outside development and test, and losing it means re-entering those secrets. |
| `PARATRACK_TZ` | `Europe/Moscow` | The time zone for a visitor whose browser has not reported one. |
| `PARATRACK_TRUSTED_PROXIES` | none | Comma-separated CIDR ranges allowed to set forwarded headers. |
| `PARATRACK_PORT` | `8000` | The host port the compose app answers on. |
| `PARATRACK_SENTRY_DSN` | none | Sentry error reporting. Empty means off, and nothing leaves the server. |
| `PARATRACK_SENTRY_TRACES` | `1.0` | The trace sample rate, from 0 to 1. |
| `PARATRACK_SMTP_HOST` | none | The SMTP server for invoices, invites and password resets. Empty means the letter goes to the server log. |
| `PARATRACK_SMTP_USER` / `PARATRACK_SMTP_PASS` | none | The SMTP credentials. |
| `PARATRACK_SMTP_ALLOW_PLAINTEXT` | unset | `1` permits a local SMTP relay without STARTTLS. Leave it off for remote mail. |
| `PARATRACK_MAIL_FROM` | none | The From address. |
| `PARATRACK_REQUIRE_EMAIL_VERIFICATION` | `1` | `0` lets a new account sign in without confirming its address; the browser suite uses this on its throwaway server. |
| `PARATRACK_OIDC_ISSUER` | none | The single sign-on issuer URL. |
| `PARATRACK_OIDC_CLIENT_ID` / `PARATRACK_OIDC_CLIENT_SECRET` | none | The single sign-on credentials. All three or none. |
| `PARATRACK_OIDC_TRUST_EMAIL` | unset | `1` trusts an IdP that omits `email_verified`. |
| `PARATRACK_STRIPE_KEY` | none | The fallback Stripe key for a workspace that has none. |
| `PARATRACK_STRIPE_WEBHOOK_SECRET` | none | The fallback Stripe webhook secret. |
| `PARATRACK_WEBHOOK_ALLOW_PRIVATE` | unset | `1` lets outbound webhooks reach private addresses. |
| `PARATRACK_INTEGRATION_ALLOW_PRIVATE` | unset | `1` lets the Jira and GitLab integrations reach private addresses. |
| `PARATRACK_JIRA_SITE` / `PARATRACK_GITLAB_SITE` | none | The default site for those two providers. |
| `PARATRACK_GOOGLE_CALENDAR_CLIENT_ID` / `PARATRACK_GOOGLE_CALENDAR_CLIENT_SECRET` | none | The OAuth client for syncing a member's Google Calendar. Both or neither; with neither the sync is off. Callback: `<public URL>/settings/calendar-sync/google/callback`. |
| `PARATRACK_MICROSOFT_CALENDAR_CLIENT_ID` / `PARATRACK_MICROSOFT_CALENDAR_CLIENT_SECRET` | none | The OAuth client for syncing a member's Outlook calendar. Both or neither. Callback: `<public URL>/settings/calendar-sync/microsoft/callback`. |

## Development

```bash
make ui            # npm ci, then the Tailwind CSS and the React bundle
make build         # compile ./paratrack, with `make ui` first
make test          # race-enabled Go tests on a throwaway Postgres, then the extension tests
make vet           # go vet
make verify        # tidy -diff, vet, staticcheck, govulncheck, build, architecture, UI typecheck and unit tests
make architecture  # scripts/check-architecture.sh
make web           # build and serve the embedded UI on 127.0.0.1:8888
make e2e           # the Playwright suite, against a server on :8888
make e2e-up        # start that server in the background
make qa            # throwaway database, server, suite and teardown, one command
```

Go 1.27.4, Node 22 and Postgres 17. The browser suite needs a Python virtualenv:

```bash
bash scripts/setup_e2e.sh      # .venv, Playwright and chromium
scripts/test.sh                 # every Go test on a throwaway Postgres
scripts/test.sh -run TestName ./internal/web
```

| Path | What it holds |
| --- | --- |
| `internal/web/routes_pages.go` | The page routes and the JSON routes under `/api`. |
| `internal/app/` | The service graph the process root builds. |
| `internal/db/schema.sql` | The SQL schema. |
| `internal/db/migrations.go` | The startup migrations. |
| `scripts/architecture/` | The dependency and boundary rules the architecture check enforces. |
| `web/src/` | The React screens and the Tailwind entry point. |
| `e2e/` | The Playwright suite and the QA scripts. |

CI runs four jobs on every push and pull request: the UI build with the typecheck and the React unit tests, the static and architecture gates, the race-enabled Go tests on Postgres, and the Playwright suite against a freshly built server. The browser suite includes `test_timer_dashboard.py` and `test_invoice_payment_batch.py` in both `make e2e` and CI. The site in `site/` goes out to GitHub Pages from a separate workflow when it changes.

The documents beside this file: [docs/PRODUCT.md](docs/PRODUCT.md) for the capabilities and the money and time rules, [docs/architecture.md](docs/architecture.md) for the packages, [docs/QA.md](docs/QA.md) for the check matrix, [docs/JOURNEY.md](docs/JOURNEY.md) for the screen map, [docs/DOCUMENT_EXCHANGE.md](docs/DOCUMENT_EXCHANGE.md) for the 1C/EDO package boundary, [docs/MCP.md](docs/MCP.md) for the agent endpoint, [docs/OPERATIONS.md](docs/OPERATIONS.md) for running the service, [docs/PAYMENT.md](docs/PAYMENT.md) for the hosted-service payment procedure, [DESIGN.md](DESIGN.md) for the design system, [CONTRIBUTING.md](CONTRIBUTING.md) and [CHANGELOG.md](CHANGELOG.md).

## License

paratrack is dual-licensed under the GNU Affero General Public License v3.0 and a commercial license. The community edition is available under [AGPL-3.0](LICENSE). Organizations that need to use paratrack without the AGPL's source-sharing obligations can obtain a [commercial license](COMMERCIAL_LICENSE.md).

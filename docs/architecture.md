# Architecture

paratrack is a modular Go application shipped as one binary. It has two
entrypoints into the same product: a command-line interface and an HTTP
application. PostgreSQL is the durable store. All current full-page routes mount
React screens built from shadcn components. Go renders typed per-page and shell
bootstrap data, and owns route handling, authorization, validation, persistence
and business workflows. The React application renders the shared navigation,
account/workspace controls, phone tab bar and screen content. Go templates remain
for the base HTML shell, email letters and utility/error pages; there is no HTMX
or Alpine runtime.

`web/src/main.tsx` is the current React entrypoint. The dashboard loads data
from the authenticated `GET /api/dashboard` endpoint; timer mutations reuse the
existing form endpoints and refresh that snapshot. The project list receives
its server-built view model as bootstrap data, and its existing links continue
to drive archive filtering and project navigation. The project creation form
keeps its existing POST endpoint, and the project detail uses the same view
model. Operational project edits and timer links are available to `CanPlan`
(owner, admin or project manager); deletion and money fields remain manager-only.
Goals bootstrap their server-rendered progress view, then refresh from the
existing goals API every minute and keep manager mutations on the same API.
Tags use the same create/delete API and refresh usage counts through its list
response.
The graph page bootstraps the chart view model and keeps the established
ECharts runtime for canvas rendering and legend interactions; its React
component owns the chart container and screen controls.
The timesheet and schedule use the existing week-grid models and cell update endpoints. React
clients request a JSON row-and-totals response after edits so the grid stays
in sync without a full-page refresh; other callers still get the HTML fragment.
Payroll list and detail screens keep their existing POST workflows for run
creation, overlap confirmation, payment, printing and deletion. The new-run
form reads a selection preview before it submits the preview fingerprint;
detail recalculation follows the same preview-then-confirm shape.
Invoice list and detail screens keep existing invoice POST/PDF/email routes;
the list also supports project-based client autofill, assigning unbilled
activity before invoice creation, incoming-payment batches and the exchange
package download.
The stats page keeps its URL-based period/person/project/tag filters and saved
report forms. Inline session edits and tag operations use the existing session
endpoints and refresh the current filtered view after each mutation.
The report gallery and result screens keep report aggregation in the Go report
builder; the React views preserve date-range GET forms, CSV export and printing.
Integration management, imported task details and the marketplace keep their
existing POST workflows for connect, sync, delete and timer start. Credentials
remain password inputs and are submitted directly to the server.
The API-token settings view keeps the same create/delete forms; newly issued raw
tokens are returned without caching and shown only in that creation response.
Each screen loads its code as a separate bundle chunk.
`web/src/components/ui` contains the shadcn-generated Radix primitives, styled
to the existing Honest Ledger design. `web/src/shell/app-shell.tsx` renders the
shared chrome from the typed shell portion of the page bootstrap. `make ui`
builds the stylesheet and React bundles into `internal/web/static/ui/`, which
`internal/web/static_assets.go` embeds in the Go binary. The running-session
minibar and PWA/offline coordination are React modules under `web/src/`.

`web/src/main.tsx` is the browser entrypoint for those bundles.
`internal/web/static/js/app-bootstrap.js` applies the persisted theme and browser
timezone before the page paints, and `offline-reload.js` reloads after an offline
queue is replayed. The offline queue, replay policy and banner live in
`web/src/offline/`. Screen behavior stays in React modules rather than inline
template handlers. The architecture check rejects inline event expressions in
templates, mutable state on `window` or `globalThis`, history in file and test
names, and any new internal package that has not been classified. Tailwind v4
scans the React sources through the Vite build.
Offline replay uses an explicit method/path allowlist for timer, ledger,
schedule, tag and goal mutations. Credential, integration, push-subscription and
payment operations stay online-only, so their request bodies are never written
to the browser's persistent queue. Replay revalidates the allowlist and purges
unsupported entries left by older client versions before sending them.

## Runtime shape

```mermaid
flowchart TD
  CLI[internal/cli: CLI adapter] --> CLIPORTS[internal/cliport: CLI ports]
  HTTP[internal/web: HTTP adapter] --> PORTS[HTTP consumer ports]
  HTTP --> OIDCPORT[internal/oidcport]
  HTTP --> DOCUMENTFORMAT[internal/documentformat: exchange package and verifier]
  CLI --> DOCUMENTFORMAT
  HTTP --> APPMODEL[internal/appmodel: application commands and results]
  ROOT[cmd/paratrack: process composition] --> APP[internal/app: service assembly]
  ROOT --> PORTS
  ROOT --> OIDC[internal/oidcclient: OIDC adapter]
  OIDC -. implements .-> OIDCPORT
  ROOT --> CLI
  APP --> CLIPORTS
  APP --> AUTH[auth workflow]
  APP --> TEAMS[teams workflow]
  APP --> TRACKING[tracking workflow]
  APP --> AUDIT[audit workflow]
  APP --> WEBHOOKS[webhooks workflow]
  APP --> BILLING[billing coordinator]
  APP --> INVOICING[invoicing workflow]
  APP --> STRIPE[internal/stripe adapter]
  BILLING -. "payment port, wired by app" .-> INVOICING
  BILLING -. "audit port, wired by app" .-> AUDIT
  BILLING -. "event port, wired by app" .-> WEBHOOKS
  STRIPE -. "provider ports" .-> INVOICING
  APP --> OTHER[other feature workflows]
  CLI --> APPMODEL
  AUTH --> APPMODEL
  TEAMS --> APPMODEL
  TRACKING --> APPMODEL
  APPMODEL --> MODEL
  AUTH --> MODEL[shared domain types]
  TEAMS --> MODEL
  TRACKING --> MODEL
  DB[internal/db: PostgreSQL adapter] -. implements feature ports .-> AUTH
  DB -. implements feature ports .-> TEAMS
  DB -. implements feature ports .-> TRACKING
  DB -. implements feature ports .-> OTHER
  ROOT --> DB
```

`cmd/paratrack` owns process bootstrap and composition; `internal/cli` and
`internal/web` are transport adapters. They parse CLI arguments or HTTP
requests, establish actor and workspace context, call application workflows,
and format output. HTTP templates render into buffers before the adapter sends
response headers or bodies, so a template failure cannot leave a partial page
with a successful status. Internal HTTP failures are logged with their cause
and return a stable message instead of exposing storage/driver errors. The
projects workflow validates and normalizes project input before persistence;
the HTTP adapter maps typed validation errors to client responses. API response
DTOs for projects, goals and tags live in `internal/web`, keeping those JSON
contracts explicit at the transport boundary. HTML pages adapt users, teams,
members, projects, activities, invites, billing rules and saved reports into
view models before rendering. Shared shell data and page-specific dashboard,
stats, goals, active-list and mini-bar models live in focused adapter files;
templates never receive those full domain records. Route handlers share
request/application helpers instead of invoking one another, so each route
retains its own response contract. HTTP authentication ports and request
context carry `appmodel.UserIdentity`, which omits the stored password hash;
full user records remain inside the auth workflow and persistence adapter.
Page and fragment renderers accept separate sealed view-model interfaces, so
domain records cannot be passed to templates directly. Page models must expose
CSRF and language setters, making request-specific template context explicit
and compile-time checked instead of silently optional.
The JSON response helpers accept only named adapter DTOs that implement the
HTTP package's sealed response interface, preventing raw domain records and
ad-hoc maps from becoming endpoint contracts.
Consumer ports use `model` for domain values such as sessions, activities and
projects. Workflow-facing read contracts and projections live in `appmodel`,
including paginated session history, active-session/activity pairs, project
activity summaries and schedule rows. Results that carry workflow-specific
outcomes stay with their owning workflow; for example, integration connection
returns the persisted integration together with the initial sync error. This
keeps domain entities separate from application read shapes and use-case
semantics.
Application commands, edit fields and options that carry actor, workspace and
operation inputs live in `appmodel`, keeping use-case data out of the shared
domain package. Typed request-validation errors shared across workflows,
persistence ports and adapters live there too; `model` retains domain-state
conflicts and invariants. `ProjectCatalogQuery` and `ProjectSlugQuery` carry
workspace scope across project reads in CLI, HTTP, dashboard, reports,
scheduling, invoicing, workflows and persistence; catalog queries also carry
archived-row selection. `ProjectSummariesQuery` keeps a batch of project IDs
scoped to its workspace across report and session decoration workflows.
`ProjectScopeQuery`, `ProjectActivityQuery` and
`ProjectActivityCatalogQuery` keep project identity, workspace, time range and
archive selection together across preference, detail, CLI and persistence
ports. `ProjectSpansQuery` scopes time aggregation, while
`ActivityLookupQuery`, `ActivityNameQuery`, `SessionLookupQuery`,
`SessionTagsQuery`, `ClosedSessionsQuery` and `SessionHistoryPageQuery` scope
activity, session history and batched tag reads across project, tracking,
reports and tagging workflows. `SessionLookupQuery` also carries session identity
and workspace through tagged row decoration. `TeamMembershipQuery` scopes
membership and role reads across authentication, teams, importing, projects,
project pages, HTTP and invoicing. `InvoiceLookupQuery` scopes invoice reads through HTTP and document workflows,
details and frozen lines; `PayrollRunLookupQuery` scopes individual payroll run
reads and details, while `PayrollRunListQuery` carries workspace scope through
the payroll run list. `WebhookLookupQuery` scopes webhook endpoint reads to their workspace.
`AuditListQuery` carries the workspace and bounded result size from the audit
settings route through the audit workflow to persistence.
`UnbilledProjectQuery` makes the project filter optional without using a zero-ID
sentinel, for invoice, dashboard and project-page reads.
`InvoiceOverlapQuery` carries the period, excluded invoice, labels and workspace
through the advisory duplicate-document check. `PayrollPreviewRequest` carries
the period, selected members, excluded workspace weeks and calculation instant
through the same store computation used by draft creation;
`PayrollDraftRequest.Expect` carries the confirmed preview fingerprint.
`InvoicePaymentBatchRequest`, `InvoicePaymentAllocationRequest` and
`InvoicePaymentBatchReverseRequest` keep receipt, allocation and reversal scope
in typed commands; their result views distinguish received, allocated and
unallocated cents.
`GoalListQuery` scopes configured goals and optional activity filtering to one
workspace. `ScheduleQuery` carries workspace and week together from HTTP to persistence;
the database assembles members, project names and cells in one read-only
repeatable-read snapshot.
`TagListQuery` carries workspace scope through HTTP, CLI, reports, tagging and
persistence for tag catalogs and usage counts.
`TimesheetRequest` keeps workspace, week, calculation instant and extra activity
rows together through the tracking workflow and DB adapter. Goal progress reads carry a typed query with the workspace and
snapshot instant across CLI, HTTP, dashboard, workflow and persistence ports.
Manager goal writes preserve caller and workspace scope through the workflow;
persistence applies multiple targets in one transaction and rechecks the
manager role while holding the workspace lock.
Provider-produced import entries and task snapshots live in `importport` and
`integrationport`; persistence and workflows consume those boundary types without
classifying external payloads as domain entities.
Provider import preview and execution check the caller's manager role before
sending supplied credentials to an external provider. Import persistence checks
the role again under the workspace lock before creating sessions, so a role
change during the provider request cannot authorize a write.
Integration settings use a typed `ProviderConfig` across application and
provider ports; the database adapter alone maps that configuration to and from
the persisted JSON column. `IntegrationLookupQuery` and
`ExternalTaskLookupQuery` carry workspace scope with integration and imported
task reads across the integration and integration-tracking workflows.
`WebhookLookupQuery` scopes endpoint reads to the owning workspace.
`WebhookManagementQuery` carries the workspace and per-endpoint history bound
from the settings handler through the workflow; separate typed list and history
queries preserve those values at the database port.
The architecture guard checks that auth, activity, import, invoice, payroll,
preference, tag, timer, team invite and webhook state-changing database
operations accept typed application commands rather than positional argument
lists, preserving explicit scope and transition data at those ports. Unscoped
legacy activity, session and tag compatibility paths are package-private and
reject a workspace ID; production writes use actor-scoped commands. Invoice
creation uses `InvoiceCreateRequest` so its actor, workspace, period and
prepared lines travel together into the persistence transaction.
Webhook management ports return `model.WebhookSummary`; signing secrets stay
inside the webhook workflow and persistence path used for delivery.
Invoice payment routes call the invoicing workflow for checkout and the billing
workflow for payment events. Workspace and process credentials are supplied at
composition time and never cross into the HTTP adapter. Billing records audit
data after the transition; the database command records the webhook event in
the transition transaction.
The architecture check keeps process entrypoints from wiring feature workflows directly, while adapter
packages use their application contracts. The process owns bounded graceful
HTTP shutdown. The `web` CLI command uses an injected runner,
so the CLI package does not import the HTTP adapter. The binary owns database
creation and injects a lazy application service loader into the CLI; help and
usage paths therefore need no database
connection. The CLI runtime serializes commands with `Close`, keeping the
loaded graph alive until each command finishes. The CLI loader composes only
the workflows it needs; the HTTP
runner composes the complete server graph. `internal/app` shares the
constructors for workflows used by both adapters. The CLI graph wires push
delivery for timer notifications and closes its worker and client before the
database. Webhook events created by CLI commands remain in the transactional
outbox until a server worker processes them. The CLI receives a separate
bundle of narrow interfaces for timer commands, activity selection, read-only
session history, projects, tagging and goals, rather than the full server
service graph. Its `app.CLIConfig` requires only a logger; server provider
settings and the workflow clock are not part of the CLI composition contract.
Local workspace selection and owner resolution use the CLI
`WorkspaceContext` port; cross-workspace project lookups use the separate
`ProjectLookup` port. The project workflow itself stays workspace-scoped.
Report commands depend only on the session-history port. Timer commands receive
pause/resume capabilities; named activity start, focus, and stop transitions
use the shared operations coordinator. That coordinator resolves the activity,
optionally applies its initial project, and starts the session for both CLI and
HTTP callers. The interactive picker receives only the activity catalog.
`internal/web` defines
the HTTP workflow ports; the process root maps the concrete composition graph
to those ports when it constructs the server. The running server retains no DB
handle. The HTTP dependency bundle exposes consumer-side contracts for
identity, workspace, tracking, project, integration, invoice, payroll,
preference, schedule, tag, goal, audit, import, saved-report, push, webhook and
invoice-mail operations, plus report and dashboard builders. Tracking reads
and direct commands have separate ports; state transitions with side effects
use the tracking operations coordinator. Integration and tag queries are
separate from their commands. Invoice queries, draft operations and payment
links also use separate ports. Payroll payment uses a separate coordinator,
which keeps its idempotent transition, audit record and notification together.
The dashboard builder assembles the active-list snapshot across tracking and
project reads, including best-effort tag/project decorations and first-run
state. It also calculates today's tracked-time total and top activity, with a
stable name tie-break. HTTP converts the snapshot to session and project view
models instead of aggregating business totals in the adapter.
`internal/trackingops` coordinates
timer start, focus-created sessions, stop, reopen, and delete transitions with
their audit effects. It checks goal progress after a stop and queues
resulting push notifications, so CLI, UI and API use the same application
policy. Bulk stops retain their session snapshots through the transaction so
the persistence transaction can record one webhook event for each stopped
session and the coordinator can evaluate goal thresholds against the combined
duration per activity. A single stop result carries the activity name and
duration captured by the workflow, so the HTTP adapter does not issue a
post-transition lookup to build its toast. Reopen carries the previously checked stop time into
the persistence command; the transaction compares it with the locked row so a
concurrent edit cannot bypass the reopen window.
Production
handlers and CLI commands call application services instead of issuing DB
operations. The architecture check also fixes the import direction: feature
workflows cannot import HTTP, CLI, composition or persistence adapters, and the
database adapter cannot import workflow packages.
The application graph receives a process-owned logger and passes it to
workflows that emit diagnostics; feature packages do not select a process-global
logger. It keeps outbound clients behind workflow adapters. Its resource closer
owns webhook and push worker shutdown plus the Stripe, provider, and shared
webhook clients. Webhook and push workers drain concurrently under one bounded
shutdown deadline. If the deadline expires, active work is canceled and queued
work is discarded; resource closure then waits for both workers to unwind
before closing their clients. This preserves the database and client lifetime
ordering even when cancellation takes time to propagate. The HTTP adapter
drains requests and its mail worker; delivery
contexts reach the sender, and SMTP cancellation closes the active connection.
After the HTTP adapter returns, the process root closes application resources
and then the database. Worker startup is supplied through HTTP runtime
dependencies, separately from the queue's enqueue-only workflow contract.
Outbound push and webhook delivery use the transport-neutral `internal/pushport`
and `internal/webhookport` contracts, so protocol adapters do not import feature
workflows to exchange delivery requests, results, or network-policy errors.
Credential-bearing push subscriptions and durable mail/webhook delivery jobs
live in `pushport`, `mailport`, and `webhookport`, rather than the shared domain
model; those ports also own lease completion and retry request types. Application
models do not depend on queue payload contracts. Management routes receive only
credential-free webhook summaries. The webhook workflow assembles endpoint
summaries and bounded recent delivery history into one settings-page snapshot;
the HTTP adapter handles only localized date and status presentation.
Provider APIs and web imports share `internal/httpretry` for rate-limit
handling. It returns the transport-neutral `internal/providerstatus` error,
which carries only the upstream name and status code, so remote error payloads
do not flow into user-facing flashes. Request
construction, credentials and provider-specific pagination remain in their
owning adapters. The importing workflow owns typed input and pagination
errors, which its provider adapter returns through the fetch port and the HTTP
adapter maps to localized feedback; unknown storage failures remain generic
for users and retain their causes in server logs. Provider and OIDC JSON responses
use `internal/httpjson` with a fixed body limit and reject trailing JSON
values. Pagination URLs must stay on the source origin before an adapter
attaches credentials; the shared external HTTP client also refuses cross-origin
redirects. Credential-bearing task and time-import APIs use a dedicated client
that blocks resolved private/reserved addresses by default; operators can opt in
to private Jira/GitLab networks with `PARATRACK_INTEGRATION_ALLOW_PRIVATE=1`.
Webhook SSRF policy stays separate
in `internal/netclients` and `internal/netpolicy`.
The process entrypoint reads process settings once and passes immutable service,
database, and HTTP configuration snapshots into the application and adapters.
The HTTP adapter and database use configured loggers for request, error, Sentry,
migration, and secret diagnostics instead of writing through package-global
logging calls. OIDC,
Stripe fallback settings, Sentry, SMTP, provider defaults, webhook network
policy and the default timezone are resolved before request handling; workflow
and transport packages do not read process environment directly.
One process clock is injected into workflows, persistence, and HTTP
configuration. Persistence uses it for application-computed timestamps,
leases, calendar-based identifiers, and live-session snapshots. SQL schema
defaults remain owned by PostgreSQL for rows whose insert omits a timestamp.
The CLI clock carries the configured timezone so naive date input, calendar
periods and displayed timestamps use that same zone.
HTTP
middleware captures one instant per request so multiple date calculations on
the same page cannot straddle a clock boundary.
Forwarded host, protocol, and client-address headers are honored only when the
immediate peer matches an explicitly configured trusted proxy CIDR; this keeps
direct clients from bypassing rate limits or manufacturing secure requests.
Password-reset, invitation, OIDC, and payment return URLs use the configured
canonical public origin in production rather than an incoming Host header.
The HTTP adapter owns OIDC state cookies and redirects through the
`internal/oidcport` capability. `internal/oidcclient` owns discovery, token
exchange, ID-token verification, and userinfo requests; client credentials
remain in its process-owned configuration. Successful discovery metadata is
cached for that client's lifetime, while failed discovery can be retried.
OIDC discovery must declare the configured issuer exactly, and all discovered
authorization, token, userinfo, and JWKS endpoints must be absolute HTTP(S) URLs
without embedded credentials; production-like environments require HTTPS
before the adapter sends client credentials or bearer tokens. Discovery
endpoints are not pinned to the issuer origin because providers may serve their
protocol endpoints from separate hosts. Configuring the issuer therefore
trusts that provider's discovery metadata to nominate those destinations; the
issuer is process configuration, never user or workspace input. The authorization
code uses PKCE S256. The callback validates the ID token signature, issuer,
audience, expiration, subject, access token hash when present, and the nonce, which is
used once, before trusting userinfo claims.
The `internal/stripe` outbound adapter owns Checkout form encoding, response
decoding, webhook event parsing, and signature verification. The invoicing
workflow selects the workspace or process secret, validates payment outcome
and metadata, rechecks manager access before opening a Checkout session, and
applies the invoice state transition. Persistence rechecks the actor when the
payment link is saved. Assigning unbilled history to a billable project
requires explicit confirmation and records its audit inside the invoicing
workflow after the write succeeds. HTTP maps billing workflow errors to
provider retry status codes. Business commands insert typed webhook events into
`webhook_event_outbox` in the same transaction as the business change, including
a snapshot of subscribed endpoint IDs. A dedicated leased worker pool fans
events into a per-endpoint delivery queue; separate delivery workers prevent
event backlog from starving HTTP sends. A unique source event key makes replay
safe if a fan-out worker crashes before acknowledgement. Delivery workers retry
transient failures across process restarts; completed and exhausted payloads
are removed while delivery-attempt history remains. A remote endpoint can
accept a request just before the worker fails to acknowledge it, so HTTP
delivery is at-least-once and may duplicate a request. Shutdown leaves
unclaimed jobs available for the next process. Delivery-result logging uses a
short detached context so canceling an in-flight HTTP request does not suppress
its final best-effort status write.
Invoice email enqueue records its audit after the
durable queue accepts the frozen message; delivery retries remain operational
queue behavior. The mail queue receives its clock explicitly so retry deadlines
follow application policy and can be checked deterministically. Enqueue locks
the draft revision, changes its state to `sending`, and stores the prepared
message in one transaction. A successful worker delivery changes `sending` to
`sent`; payment that arrives while email is queued remains `paid`, and an
exhausted retry returns only a still-`sending` invoice to `draft`.
Webhook endpoint creation and deletion record audit entries inside the webhook
workflow after persistence succeeds, using actor and client metadata from the
request context; delivery worker outcomes remain operational delivery logs.
Workspace audit writes require a positive workspace ID. Account events that
occur before workspace selection, such as password or SSO login, and system
events use the explicit global audit operation; zero is not a general
workspace fallback.
User initiated push subscription changes also record audit entries in the push
workflow. Expired endpoint cleanup uses a separate internal operation and does
not create user audit records. The architecture checker prevents these
workflow-owned audit actions from being reintroduced in HTTP handlers.
The HTTP notification settings page receives only a subscription count; push
endpoints and their browser authentication keys stay inside the workflow.
Worker diagnostics use an injected logger; workflow packages do not write to
the process-global logger.
Webhook event timestamps and delivery signatures use the injected workflow clock.
Feature workflows cannot call `time.Now`, `time.Since`, or `time.Until` directly;
time-sensitive values come from adapter inputs or injected clocks. The
architecture check enforces that rule. Chart aggregation receives one request
timestamp so duration clipping and collapsed-interval handling use the same
instant.
Runtime environment reads are limited to the process composition root and test
fixtures; the database adapter receives its URL and encryption key explicitly.
The architecture check prevents handlers, workflows, mail, service-graph
assembly and persistence code from reading process configuration directly.
`internal/db` owns SQL, transactions, schema changes, and Postgres-specific
behavior. It snapshots the secret-encryption key when a connection is opened;
all reads, writes and startup migration on that handle use the same key.
Production-like process environments require the key before opening the DB,
so new integration, webhook and Stripe credentials cannot silently fall back
to plaintext storage. Development and test may omit it.
One-off compatibility backfills use a transaction-scoped advisory lock and a
migration-history record, so parallel instances apply each backfill once.
Backfills for columns still written by older binaries remain repeatable during
rolling deploys; the activity-name key backfill shares the advisory lock,
processes rows in bounded keyset batches, and uses compare-and-set updates so
it cannot overwrite a concurrently renamed row.
Secret validation and plaintext sealing also share that transaction lock, so
concurrent process starts cannot seal the same values with different keys.
The migration validates ciphertexts before writes and seals plaintext in
bounded keyset batches, limiting its in-memory working set on large installs.
`internal/model` holds shared transport-agnostic domain data and errors and has
no dependencies on other internal packages; HTTP field names are defined by
adapter DTOs rather than serialization tags on those records. `internal/teamslug`
owns deterministic team slug rules shared by the teams workflow and the DB
adapter's atomic account creation. `internal/auth` and `internal/teams` own identity and workspace
workflows. Auth owns password and SSO authentication, account/session issuance,
and records registration, login, logout, password-change and password-reset
audit events after successful account/session transitions.
HTTP session validation returns only a credential-free user identity; the
middleware keeps the presented token from the request for the last-seen update.
SSO audit metadata retains the provider subject. API-token creation and
revocation are audited without storing the raw token. Self-service profile
changes and API-token listing/mutations carry the user and caller explicitly;
the persistence adapter requires the caller to match the authenticated request
actor and the target account. Password-reset tokens
are hashed before persistence; legacy plaintext reset rows are converted to
the digest when consumed. Auth also owns account password-reset lookup,
issuance and completion, plus API-token issuance,
expiry/scope validation and bearer lookup; scoped tokens require current team
membership. Auth and teams receive an explicit clock for expiry and timestamp
rules. Teams owns workspace Stripe credentials as
well as other billing settings; handlers do not read or write those secrets
through the database adapter. Team settings are loaded as one application
operation that fails on any missing component instead of rendering partial
defaults. The billing, currency, requisites, logo and Stripe credential request
types also pass unchanged from the teams workflow to DB writes, keeping actor
and workspace scope attached at the transaction boundary. Auth session creation
passes one typed command from the workflow through its persistence port, keeping
the token, owner and lifetime together at the DB boundary. Auth and teams define
separate persistence ports for account/session,
token/reset and workspace/membership/invite/settings operations. The DB adapter
implements those ports without importing either service package.
`model.TeamRole` separates three capabilities that must not be conflated:
`CanManage` (owner/admin), `CanReadTeam` (manager or project manager) and
`CanPlan` (manager or project manager). `CanReadFinance` admits owner, admin and
accountant, but not project manager. The HTTP shell publishes these as
`canManage`, `canReadTeam`, `canPlan` and `canReadFinance`. Persistence repeats
the decision with `lockTeamManager`, `lockTeamPlanner`, `lockTeamFinance` or
`lockTeamOwner` while holding the workspace and membership rows. Project-manager
writes cover operational project fields, schedules, approvals, time-edit
decisions, tasks, goals and tags; they do not grant rates, budgets, billing
flags, invoices, payroll, payments, own pay or CRM amounts. Team-wide session
reads widen through `CanReadTeam`, but editing or deleting another member's
session still requires authorship or `CanManage`. Account creation,
conditional password changes and password-reset transitions also pass typed
commands containing only password hashes across the auth persistence boundary. Projects,
tracking, invoicing, tagging and integrations also split their ports along the
operations each workflow needs. Integration credentials have their own reader
port, separate from credential-free summaries and task operations.
`internal/requestctx` carries authenticated actor, workspace and read-scope,
and trusted client address metadata across HTTP and workflows without passing
HTTP request objects into application code. `internal/money` owns rounded-hour and cents arithmetic used
by both invoice persistence and HTTP view formatting. `internal/reportstats`
holds pure session aggregation shared by the report workflow and CLI, keeping
report calculation rules below both consumers. `internal/documentformat` is a
leaf for deterministic exchange ZIPs, XML, manifests, validation and offline
verification. The HTTP adapter loads the issued invoice through the document
workflow, renders the invoice and act PDFs, and passes neutral document data to
`Build`; the leaf validates required fields, quantities, integer cents, VAT,
session bounds, CSV formula neutralization, PDF headers and the vendored XSDs.
It writes fixed ZIP order and timestamps, a manifest hash in the ZIP comment,
and SHA-256/size for every payload. `Verify` checks that layout without a
server or account, and the CLI's `documents verify` command also accepts an
optional whole-file `--sha256`. The leaf has no authorization or persistence
policy. Its manifests are explicitly unsigned, and its validation report marks
1C import and EDO signing/transport as external operator gates rather than
completed checks.
Runtime packages do not import test infrastructure or Go's `testing` package.
Cross-package database fixtures live in `internal/testutil` and are referenced
from `_test.go` files only; the architecture check enforces both restrictions.
The same check confines `database/sql` to the persistence adapter and fixtures,
checks each database transaction for its own deferred rollback, and prevents
runtime environment reads from spreading into handlers/workflows. It also
checks that business methods which emit webhook events pass their own
transaction to the outbox writer and requires every new event producer to be
classified explicitly.
It also keeps transport and persistence adapters out of shared
primitives, prevents utility packages and the database adapter from depending
on feature workflows, prevents standalone outbound adapters from depending on
feature workflows, and prevents the database adapter from depending on
outbound provider clients. Workspace-facing workflow methods are checked with
Go's AST to ensure a non-positive workspace ID returns an error before their
legacy persistence paths can run. New internal packages must be classified as a
workflow, shared leaf, outbound adapter, or explicit special package before
the dependency check passes; `documentformat` is classified as a shared leaf.
The typed-command guard explicitly covers payment-batch record, allocation and
reversal as well as payroll draft creation and timer pause/resume transitions.
HTTP request JSON uses the bounded shared decoder; direct decoding from request
bodies is rejected by the check. The HTTP adapter
also caps request bodies before CSRF/form parsing, with narrower limits for
JSON endpoints and file uploads.

`internal/tracking` contains workflows shared by HTTP and CLI. Its session
command, session query, activity and timesheet ports describe the operations
those workflows need, so they do not depend on SQL or the `db` package. The
timer transition commands carry workspace, activity or session IDs and the
operation timestamp as named fields from the workflow into persistence. The
process root composes these ports in `internal/app`; both transports use the
same workflow implementations through adapter-specific service bundles. CLI
commands load their narrow bundle lazily so help and usage output do not
require a database.
Session start, focus and stop-all
lock the actor (or legacy workspace) before changing active sessions. Start
also locks the activity row and checks the actor's scope before inserting.
Bulk pause and stop lock the actor, recheck membership for team-scoped requests,
and update all affected sessions in one transaction.
Tracking owns activity-name resolution; `trackingops.StartActivity` composes
that operation with optional project assignment and the audited session start.
`trackingops.FocusActivity` resolves an existing activity by name and performs
the focus transition through the same coordinator, so lookup, timer mutation
and audit handling are one application use case for HTTP.
Workspace activity resolution rechecks current membership under the workspace
lock before creating an activity. The CLI resolves the default workspace
owner into its actor and personal session scope, then uses the same
membership-checked activity path as HTTP.
The tracking operations coordinator handles web backfill by composing activity
resolution, optional project assignment and historical session creation. CLI
backfill keeps activity selection in the adapter but sends the selected ID
through the same `AddClosed` operation. That operation validates the actor and
time range, persists through the tracking port, then records a `session.add`
audit entry after commit.
Workflow entrypoints require a positive workspace ID. Persistence retains
legacy unscoped reads and selected fixture helpers, while transactional
session transitions reject a missing workspace scope.
Timesheet cell replacement is also a tracking workflow: the database locks
the activity and its dated sessions, checks linked invoice states, and
replaces the synthetic session atomically. Its delete is scoped to the
authenticated actor even for legacy unscoped records, where workspace
membership cannot provide that boundary.
The same tracking boundary returns the weekly timesheet grid; HTTP owns only
date parsing, labels, colors and HTML view-model construction.
Active-session and closed-range reads, first-run checks, and scoped
session/activity lookups also pass through tracking so timer, dashboard,
statistics, graph, export and API handlers share one access boundary.
The reports builder assembles export rows with scoped project names and applies
the requested start-date filters; HTTP parses dates and serializes the rows as
CSV.
Paginated session history also lives there: page-size limits and canonical
cursor validation are application rules, while HTTP only encodes the opaque
cursor token and formats the response.
This keeps starts for different activities valid while serializing competing
changes for one actor, and makes each bulk transition atomic. Pause and resume
write `session_pauses` in the same transaction as the session transition; a
partial unique index permits only one open gap per session. Resume closes the
recorded gap, or recovers the current pause of a legacy session from
`paused_at`; older unknown gaps remain unknown. The dashboard loads pause rows
for the actor's active sessions, reconstructs half-open tracked intervals and
accepts their sum/union only when their whole-second total matches
`Session.DurationSeconds`. If any active timer fails that compatibility check,
the dashboard keeps the stored-duration sum and omits the union rather than
showing an approximate number. Reports and payroll continue to sum sessions.
Quick start by activity ID uses the same audited `trackingops.StartActivity`
operation as a named start, so it does not create a second timer workflow.
Edits and deletes of historical sessions also pass through tracking. The DB
adapter rechecks current workspace membership before locking the session and
linked invoice rows, serializing writes with member removal and ensuring a
concurrent send cannot race an edit to a sent or paid invoice's time ledger.
Tracking validates edit identity and duration bounds, while HTTP passes
duration intent without reading the session. The DB adapter locks the session
row and supplies its current interval to the pure domain resolver; it writes
the resolved values in the same transaction. The domain owns interval rules,
and a concurrent edit cannot make the calculation stale.

`internal/importing` coordinates provider fetches with batch validation and
application. Preview fetches do not persist entries; a run performs the fetch
first, then applies one validated batch through a narrow store contract. A
named `importport.ProviderRequest` carries provider credentials and date range
across the HTTP, workflow and provider boundaries, avoiding positional
credential/configuration arguments. The DB
adapter locks the target workspace, rechecks the authenticated caller's current
membership, and applies deduplication, activity creation and actor-attributed
session insertion in one transaction; any invalid persistence step rolls the
batch back. Activity timestamps and the `import.completed` outbox record use
one captured transaction time. The workflow records its audit after success.
Fetch or persistence failures therefore cannot leave a webhook event without
the imported data.

`internal/integrations` owns connection lifecycle rules and validates fetched
task snapshots through a store contract. Only catalogued, available providers
can be connected; credentials and object configuration must be present.
Integration lists use a credential-free summary type; only the scoped sync
starter reads a provider secret and reserves a monotonically increasing
generation. Integration creation also returns only the safe summary; transient
sync credentials live in a dedicated application result whose fields are
excluded from JSON serialization. Successful create and delete operations
record audit events in the workflow, and audit metadata never contains
credentials.
Connecting, syncing, and removing integrations recheck the current manager role
in the database. Sync checks both before revealing credentials to the provider
adapter and again when the fetched snapshot is committed, so a long network
request cannot write after the caller loses management access. The generation
check also rejects older snapshots when concurrent fetches finish out of
order. `ConnectAndSync`
owns the initial create-then-fetch use case; a failed initial sync is returned
alongside the persisted connection so the HTTP adapter can render its detail
page without taking over orchestration.
Integration management reads assemble credential-free connection summaries
with imported-task counts, and detail reads return the connection with its
tasks. The HTTP adapter formats those results without grouping task records.
`internal/integrationtracking` composes a workspace-scoped imported-task lookup
with the tracking coordinator's named start operation. This keeps the task to
activity mapping in an application use case instead of sequencing integration
and tracking workflows in the HTTP handler.
The `internal/integrations/providers` adapter implements the shared
`internal/integrationport` provider contract, owns provider HTTP parsing and
pagination, and receives its HTTP client and Jira/GitLab default sites from
the process composition root. A workspace's
explicit provider URL takes precedence. The provider client is owned by the
application resource closer. The OIDC client is closed by the HTTP runtime
resource closer; the web adapter receives only its protocol capability and
the mail sender. Push delivery stays in the application graph. Mail producers depend
on `internal/mailport`, which defines message data and sender contracts;
`internal/mail` contains the SMTP and log-sink implementations. The HTTP
adapter does not import the concrete mail adapter, and neither adapter nor
HTTP handlers keep mutable package-global clients.
`internal/importproviders` owns Toggl, Harvest and Clockify HTTP requests,
pagination, date-range conversion and response normalization. Its clock is
injected for default ranges and provider-specific date limits. It implements
the shared `internal/importport` provider-fetch contract, which keeps the
adapter independent of import orchestration. The web adapter owns only form,
flash-message and view-model behavior. It asks the integration service to synchronize by workspace and
integration ID; it never handles the provider secret.
`appmodel.IntegrationCreateRequest` names the credential-bearing fields across
the HTTP, workflow and persistence contracts; audit metadata excludes the
secret. `appmodel.IntegrationTaskSyncRequest` carries the validated provider
snapshot with workspace, integration and caller scope into the atomic sync
transaction.
Provider fetch failures or invalid task data do not close existing tasks. The
DB adapter locks the integration, checks its reserved generation, and upserts
the snapshot plus closes missing tasks in one transaction. Snapshots that hit the provider
pagination cap are rejected before persistence so an incomplete page cannot
incorrectly close tasks omitted by truncation.

`internal/invoicing` owns the workflow that builds a snapshot of the billable time and
creates an invoice draft. It also owns invoice metadata edits and draft
deletion, and the non-blocking overlapping-document advisory check. The HTTP
adapter handles form parsing and response mapping. `appmodel.InvoiceDraftRequest`
names the workspace, caller, period, client details and creation options across
the web, workflow and persistence ports. Draft metadata edits use
`appmodel.InvoiceDraftUpdateRequest`, including actor scope, so IDs and editable
fields are not passed positionally. Invoice send, payment, rebuild and delete
transitions also pass `appmodel.InvoiceMutationRequest` unchanged through the
workflow port, keeping workspace, invoice and caller scope together. Stripe
payment, payment-link persistence, receipt edits and history assignment use
named persistence commands too. The invoicing workflow
coordinates audit effects for invoice creation and payment-link creation; the
database commands record corresponding webhook events transactionally.
Invoice creation persists the document, its lines, session billing
stamps, issuer/client snapshots and project client defaults in one DB
transaction. Creation and draft rebuild lock their billable source sessions
and related activity/project rows before building the snapshot. Invoice list
and detail reads fetch the header and frozen lines in one team-scoped query.
The invoicing workflow calculates their totals with overflow checks; the HTTP
adapter formats those totals and each frozen line for display.
The invoicing workflow also builds draft project options, applying billable,
rate and archive eligibility and joining saved client defaults before the HTTP
adapter formats them for the invoice form. `BuildIndex` composes those options
with invoice summaries and billable/unassigned history, so the HTTP adapter
requests one invoice-index snapshot.
Invoice numbers are allocated while holding the workspace row lock, preventing
parallel requests from choosing the same next number. Draft
creation and payment transitions capture one clock instant for the document,
invoice number year, and transactional webhook event. Manual
status changes are conditional; stale requests cannot roll a sent or paid
invoice backward. Email delivery uses a database outbox: enqueue freezes the
draft and stores the prepared message atomically, leased workers retry failed
delivery, and a revision check rejects a stale prepared document. The HTTP
producer uses `mailport.InvoiceQueueRequest`; persistence receives a separate
serialized `appmodel.InvoiceEmailEnqueueRequest`. The queue
owns a versioned message envelope, continues to decode rows written in the
previous unversioned format, and keeps new payload fields additive for older
workers during rolling deploys. Stored HTML and PDF payloads are cleared when
delivery finishes or exhausts its retry
budget; the outbox retains only delivery metadata. Pending mail remains queued
while SMTP is unconfigured. Delivery is at-least-once because
SMTP acceptance and a database acknowledgement cannot share a transaction; a
crash in that gap can result in a duplicate retry. Deletion locks linked
sessions before the invoice row, matching session-edit lock order, and accepts
drafts only, preserving sent and paid records.
Draft creation builds its time-and-rate snapshot under that transaction and
holds source session and project locks until lines and billing stamps commit
together. Rebuild uses the same lock order and replaces its prior lines and
session stamps atomically. Manual invoice writes pass the authenticated actor
through the workflow and recheck the current manager role under the workspace
lock before create, edit, rebuild, receipt, link, status, payment or deletion
changes. Stripe payment callbacks and the mail worker use their dedicated
provider/outbox transitions. Manual/provider payment links and the explicit
"assign all history" invoice action go through the invoicing service. The
history assignment locks both its eligible billable project and unassigned
activity before checking billed sessions and applying the association. Receipt
updates validate their size in the service, verify the team-scoped row changed,
and bump the invoice revision so queued document snapshots become stale. The
post-create overlap warning also uses the invoicing boundary; `model` owns the
unbilled and unassigned-history read types.

`internal/projects` validates project billing defaults and creates the project
with its initial rate and currency in one transaction. A named
`appmodel.ProjectCreateRequest` carries the caller and all initial settings through
CLI, HTTP, workflow and persistence boundaries. Project edits update
the descriptive fields, estimate, rate, billable flag and currency atomically
as well. Standalone billable-rate edits use the same service boundary and
validate before issuing one scoped update. Invoice draft options load saved
client defaults through the invoicing workflow. A failed write cannot leave
only part of the submitted project change applied.
Project creation, edits, deletion and billable-rate changes recheck the current
manager role while holding the workspace lock, serializing them with ownership,
role changes and member removal. The HTTP adapter passes the authenticated actor;
the trusted local CLI resolves the workspace owner as its write principal.
`ProjectUpdateRequest`, `ProjectMutationRequest`,
`AssignActivityProjectRequest` and `ProjectRateRequest` retain that scope through
the project workflow port into the transaction.
Activity assignment resolves the actor's workspace role through a project
authorization port; HTTP does not pass a `canManage` decision into the
workflow. Persistence repeats the role or membership check under the workspace
lock before assignment.
Project-list usage (activity count, today's tracked time and rolling-month
time) and the project rows are returned together by the projects service from
team-scoped persistence reads. The HTTP adapter passes the user's date
boundaries and formats labels. The CLI asks for the same catalog and activity
counts through a lighter snapshot, so it does not coordinate catalog and usage
queries itself.
Project summaries used to decorate session rows and exports are also loaded
through the service with a workspace constraint on the batch lookup.
Project detail project, activity, recent-session, tracked-time and currency
reads are assembled by one projects use case from a named, scoped
`appmodel.ProjectDetailRequest`; it also returns the total of the tracked time for the
recent window and computes progress against the project estimate. The HTTP
adapter maps sessions and formats totals and progress.
Workspace currency and billing settings are read through their owning services.
The report builder loads all project
currencies in one scoped query and fails on read errors instead of silently
pricing a project in the workspace's default currency.

`internal/goals` owns goal input rules and the activity-name-to-goal workflow.
Both HTTP and CLI adapters use it; goal progress is a shared model type, and
the adapters only format it for their respective outputs. The goal management
page requests its activity catalog and progress together through one workflow
snapshot. Manager-only web and
CLI writes pass the actor to persistence; activity creation and goal upsert are
atomic under the workspace lock, and goal deletion uses the same role recheck.
The CLI service port exposes only those caller-aware mutations.
The service also determines whether a stopped session newly crossed a goal
threshold; HTTP only formats and sends the resulting notification.
Its constructor receives separate activity-list, goal-read and manager-write
ports, and rejects an incomplete dependency set during composition.

`internal/reports` owns report aggregation, report read models and saved
statistics presets. Its builder coordinates session, workspace, project, user
and tag readers, then aggregates time and billing without HTTP or template
dependencies. The stats and graph queries apply project and tag filters through
that workflow; `reportstats` allocates graph time to local hour buckets and
returns transport-neutral totals. HTTP adds localized labels and chart colors.
The CLI log and stats commands reuse its tracked-time clipping and aggregation.
The reports service validates saved preset periods and names, and
passes the actor into one persistence operation for saved-preset deletion. The
database adapter locks the workspace and current membership before allowing a
manager to delete any preset or a member to delete only their own; role changes
cannot race the ownership check.

`internal/dashboard` assembles the dashboard read snapshot through narrow
goal, tracking, project, tag, and invoice ports. It owns the dashboard date
windows and first-run query and batches session annotations; the HTTP adapter
converts that snapshot into localized session and widget view models.

`internal/preferences` owns the persisted user-preference format and loading
and saving. The service verifies that a selected default project belongs to
the active workspace before writing the preference document; middleware falls
back to defaults if preference storage or decoding fails. The workflow serializes
the stable preference format, then passes it with explicit user and caller IDs
in a typed save command. Persistence allows only the authenticated user to
change their own preference row.

`internal/audit` owns event persistence and bounded workspace-scoped audit
reads. `model.AuditRecord` names workspace, actor, action, target, metadata and
client IP at every workflow port. `RecordGlobal` accepts only records with no
workspace scope. `internal/web/audit_adapter.go` is the only HTTP persistence bridge for
transport-level audit actions; it deliberately ignores record errors so audit
storage cannot break the user operation that generated the event. The
architecture checker prevents handlers from writing audit records directly.
Workflow audit writes are also best-effort post-commit effects: they use a
bounded detached context, log failures, and do not turn a completed domain
mutation into a failed response. They are not atomic with the domain write.
Events that must survive a process crash, such as outbound webhooks, use the
transactional outbox instead.

`internal/tagging` owns tag-name normalization and the shared HTTP/CLI write
workflow, scoped tag queries and the session/activity lookup used for row
refreshes, and batched session-tag lookup for rendered rows. HTTP receives that
batch lookup through a dedicated `SessionTagReader` port, separate from tag
management. `internal/projects`
provides the corresponding batched project-summary lookup, so shared web DTO
hydration depends on narrow query ports rather than the concrete DB adapter.
The SQL adapter locks and validates the target session, then creates
or resolves the workspace tag and attaches it in one transaction. This keeps
an invalid cross-workspace request from creating a dangling tag. Authenticated
tag create and session-tag edits recheck current workspace membership under
the same lock order as member removal; manager-only tag deletion rechecks the
actor's role under that lock. Both CLI and HTTP receive only caller-aware write
methods through their consumer-side ports. `TagCreateRequest`,
`TagDeleteRequest` and `SessionTagRequest` pass intact through the tagging
workflow into persistence, keeping authorization scope attached to each write.

`internal/webhooks` validates team-scoped endpoint registration, requires a
signing secret and canonicalizes event subscriptions against the events the
application emits. It owns durable outbox fan-out, subscription
matching, payload signing, delivery logging and retry policy. The process
composition root reads the private-target opt-in once and injects a transport
neutral delivery port. `internal/webhooks/httpdelivery` builds HTTP requests
and uses a webhook-specific outbound client; Web Push uses a separate
public-only client, so the webhook private-target opt-in cannot affect push.
Both clients enforce address restrictions at connection time. Endpoint and
delivery-history reads are
workspace-scoped; routine delivery summaries omit stored payloads. Manager-only
endpoint creation and deletion recheck the actor's role in the transaction.
Normalized endpoint data, event selection and the signing secret cross the
workflow-to-persistence port together in `WebhookRegistrationCommand`.
HTTP owns response mapping.

The webhook event names and payload structs live in `internal/webhookport`.
Database commands persist only these sealed event types, and the webhook
workflow serializes their tagged fields into the public `data` object. Adding
or changing an event therefore updates one explicit contract instead of
passing ad hoc name and payload maps between workflows.

`internal/teams` owns validation for team billing preferences, currency, and
issuer requisites. This includes rounding intervals, rounding mode, invoice
number prefixes, currency code shape and requisites length. HTTP parses the
form and maps validation failures; it no longer reads and rewrites settings
around those workflows. Member roster views load all payroll settings in one
query through the payroll workflow instead of issuing one read per member;
workspace membership does not own compensation policy. Workspace names for
scoped API tokens are resolved with one bounded batch read instead of one query
per token. Logo
updates accept only bounded PNG/JPEG data URLs and check that the team row was
updated. The service also owns the canonical section key set and the legacy
empty-means-all setting; HTTP fails closed if it cannot read section state.
Manager-only workspace-setting writes pass the authenticated actor through the
service and recheck the current role in a transaction holding the workspace
lock. This includes name, currency, requisites, billing rules, logo, modules and
Stripe credentials; the same lock serializes them with role changes and removal.
`internal/teamops` coordinates audit records with currency, billing-rule,
Stripe-credential, member-role and ownership-transfer mutations after the
authorized write succeeds. It also revokes account sessions after deleting the
user's last workspace, keeping the cross-workflow cleanup out of HTTP handlers.

`internal/payroll` owns the workflow that snapshots tracked time into a draft
pay run. The HTTP adapter parses the period, member and week selection and
handles the overlap warning; the service applies payroll-specific rules through
its narrow store port and records audit entries for successful run creation and
member pay changes. Its clock is injected, and draft creation passes one UTC
instant into the DB transaction so open-session pricing, the run number year,
and creation time share the same snapshot boundary. `appmodel.PayrollDraftRequest`
carries the workspace, caller, period, selected members, excluded weeks,
overlap decision and preview fingerprint by name through the service and
transactional store ports.
`PreviewPayrollSelection` runs the same `computePayrollSelection` used by draft
creation in a read-only repeatable-read transaction. Whole workspace weeks can
be excluded for every selected member. Paid member-weeks are removed from
pricing even when their week stays included; new runs persist included-week
markers and per-member seconds/amounts in `payroll_run_weeks`, while legacy paid
runs conservatively cover every week their period touches. Approval is required
only for included windows. Draft overlaps and already paid runs are returned
separately, and a paid member-week is not an overlap to confirm. The fingerprint
covers lines, week inclusion, paid-user counts and overlap/paid-run identities;
a browser submission whose fingerprint no longer matches is refused with
`model.ErrPayrollChanged` under the workspace lock. Empty fingerprints remain
compatible for API and older clients, but the browser always sends one.
Payroll read results include workflow-calculated money and hour totals with
overflow checks; HTTP only formats each run and its line snapshot.
Payment, draft deletion and member-pay changes likewise pass typed mutation
requests through the payroll store port.
Draft creation locks the workspace, rechecks the authenticated manager role,
then locks member/pay records and payable source sessions before building the
time-and-rate snapshot and persisting the run, lines, members and week rows in
one transaction. The service owns the run lifecycle; paying a run returns
notification recipients from the same locked transaction, while deletion is
constrained to drafts in SQL so a paid run cannot be removed by a stale
request. A paid run can be returned to draft only with a reason and outside a
closed period. `internal/payrollops` coordinates the paid transition with its
audit record and push notification; HTTP maps errors and redirects. Payment
transitions are idempotent, so a replayed request does not repeat those
side effects.
The payroll overlap warning is checked under the same workspace lock as draft
creation. A stale preflight check therefore cannot let two concurrent,
unconfirmed requests create overlapping runs; confirmed overlap remains an
explicit user decision with a written reason audited as `payroll.overlap`.
Draft recalculation first runs the same transaction rolled back, showing each
person's before/after hours and amount, people left with no earnings and people
outside the run. Applying it requires a fingerprint over every person's before
and after values, so money moving between two people with an unchanged total
still refuses a stale confirmation.

`internal/scheduling` assembles the weekly plan with its selectable project
catalog, owns weekly row load and team total calculations, and resolves the
first active project for schedule-cell writes that omit a project. It consumes
projects through a narrow catalog port, so page and row fragments do not
coordinate separate schedule and project reads. `appmodel.ScheduleCellRequest`
carries the manager, target member, project, date and minutes by name through
the HTTP, workflow and persistence boundaries. The HTTP adapter formats the workflow's load
percentage into the grid. The DB adapter serializes cell writes with member
removal, verifies current
membership and project ownership under locks, and reports read/scan failures
instead of returning partially populated plans.

Cross-workflow page snapshots have explicit coordinators when a page needs
data from more than one feature. `internal/projectpages` combines project
details, workspace currency, session decorations and optional invoice history;
`internal/sessiondecorations` builds reusable row and list decorations; and
`internal/tokenadmin` joins a user's API tokens with workspace names in one
bounded batch read. The HTTP adapter turns these snapshots into localized
presentation models without sequencing the underlying feature reads.

The `internal/memberadmin` read workflow assembles the workspace member
directory with payroll settings through separate narrow ports. The HTTP adapter
formats rates for the active locale; teams and payroll retain ownership of
their membership and compensation rules.

`internal/billing` coordinates both manual and Stripe payment transitions with
the same `invoice.paid` event. The manual transition runs its scoped invoice
read and idempotent manager-authorized write through invoicing before billing
records the audit. The database transaction writes the event to the outbox
alongside the payment transition. Provider calls and external delivery remain
outside database transactions; the database transition decides, and
external delivery is best effort. Every issued Stripe
checkout session is stored against its invoice, so replacing the displayed
payment link does not orphan an older valid link. Rebuilding a draft retires
all its stored checkout sessions in the same transaction that changes its
revision and amount. Retired sessions remain recorded so their eventual
provider callbacks are acknowledged as stale instead of retried forever. A
signed payment event is accepted only when its active session ID maps to that
invoice. If the event arrives before session persistence commits, the webhook
returns a retryable failure instead of acknowledging and losing the payment
event. If persistence rejects a newly created session, the invoicing workflow
attempts to expire it through Stripe using a bounded detached context and logs
cleanup failures.

Incoming-payment batches are a separate manual-bookkeeping path in
`internal/invoicing`, not a Stripe transfer. `invoice_payment_batches` stores the
receipt once; `invoice_payments` stores signed allocations and stornos against
it. Recording a batch may allocate nothing, part or all of the receipt to
several sent invoices. Every allocation must resolve to the same client and
currency, fit the invoice remainder and leave the invoice sent until coverage
is complete. Later allocation spends only the unallocated remainder and never
changes the original receipt. Whole-batch reversal appends a negative receipt
plus negative allocation rows, then recomputes affected invoice states; it does
not delete the original journal. The database transaction writes the audit row
and any `invoice.paid` outbox event with the state change. The payment ledger
counts an effective receipt once, including unallocated money, while debt counts
allocations only. Legacy single-invoice journal rows are read as synthetic
one-invoice batches with no remainder. Finance routes admit owner, admin and
accountant; project manager is refused at the route and by `lockTeamFinance`.

The web adapter has one page-rendering path for public and authenticated pages.
The authenticated mode adds user, workspace, tab, and preference data to the
shared layout. Authentication middleware distinguishes invalid credentials
from storage failures and fails closed when it cannot verify workspace
membership or role. Direct registrations on the outer HTTP mux are an explicit
public-route allowlist. Protected JSON APIs pass through the API auth wrapper;
form submissions, including endpoints under `/api/`, stay on the page
mux and use page authentication. The architecture check requires every direct
outer-mux route to be reviewed against that list.

Schedule writes lock the workspace and target user, then verify both current
membership and project ownership before writing. This shares the member-removal
lock order and prevents cross-workspace project IDs or concurrent removals
from producing orphaned plan rows. Push-subscription upserts and deletes are
scoped to the owning account so one user's endpoint cannot replace or remove
another user's subscription.

`internal/push` owns subscription validation, VAPID key access, per-recipient
delivery policy, a bounded notification queue, and graceful worker shutdown.
HTTP enqueues notifications and does not own their background lifecycle or call
the Web Push protocol directly. The workflow loads recipients and keys, calls
the outbound Sender port, and removes expired endpoints based on its semantic
result through a dedicated internal cleanup command. Member subscribe and
unsubscribe requests carry the caller ID, which persistence checks against the
authenticated request actor and subscription owner. `internal/push/providers` implements that port with the Web Push
protocol and translates provider status codes. The application composition
root injects its public-address-only HTTP client and owns its lifetime. The database upsert
locks the workspace, user and membership in the same order as member removal,
so an endpoint cannot be attached outside the workspace or race membership
removal. VAPID initialization fails on storage errors, inserts only when
absent, and reads back the persisted winner so concurrent starts use one keypair.

## Dependency rules

New code follows these rules:

1. Dependencies point toward stable domain types. `model` stays independent of
   transports and persistence. Application workflows depend on narrow
   interfaces, not `*db.DB`. An outbound adapter may implement its owning
   workflow's port but must not depend on unrelated workflows.
2. SQL stays in `internal/db`. HTTP handlers and CLI commands use named database
   operations or application workflows; they do not issue SQL themselves.
   Persistence calls use context-aware APIs; every `QueryContext` row set is
   closed and every `Rows.Next` loop checks `Rows.Err` before returning. A
   committed transition that emits an outbound event records it in the same
   transaction, and failure to record the event aborts the transition.
3. Application workflows receive `context.Context` from the adapter. Actor and
   scope values must survive every persistence call that reads or writes a
   user's sessions.
4. HTTP status codes, CLI exit behavior, translations, and HTML/JSON rendering
   stay in adapters. Shared business rules return typed errors for adapters to
   map. Template-facing page models adapt shared domain records into transport
   view types instead of exposing those records directly.
5. Keep feature packages cohesive. Do not add files named after implementation
   history (for example, `waveN`); name files for the capability they contain.
6. Avoid introducing a package or interface for a single pass-through method.
   Add an application boundary when it owns a rule, a multi-step workflow, or a
   useful substitution point.

## Current boundaries

The codebase has feature workflow packages and one SQL adapter. HTTP handlers
and CLI commands use named persistence operations instead of issuing SQL
themselves. Auth, teams, goals, projects, clients, tagging, tracking, invoicing and
integrations divide persistence needs into capability-specific ports; cohesive
single-workflow adapters use a compact store interface. Transaction boundaries
stay in `internal/db`. The CLI project commands resolve typed project errors
through the project workflow, and HTTP adapters map domain errors to
transport-specific responses. Some handlers still compose
multiple application reads while building page view models; move coordination
into a workflow when it owns a business decision, must be atomic, or is shared
by more than one adapter. Production code in `internal/web` has no direct
`internal/db` imports; remaining persistence-specific test setup stays in test
files, while shared request context and currency arithmetic live in dedicated
packages.

The exported `db.DB.TestSQL()` escape hatch remains for integration-test setup
and diagnostics; the architecture check rejects its use from production Go
files. Team deletion, owner transfer,
membership removal, and invite acceptance perform their related writes inside
database transactions. Workspace deletion also loads the caller's remaining
workspaces in the same transaction, so a failed selection read rolls back the
deletion. Invite acceptance reads the invite role from the locked database row
inside the acceptance transaction, instead of trusting the earlier lookup
snapshot. Member removal locks the member row, stops that user's
open timers, preserves payroll history, clears push subscriptions, rechecks
the caller's role and then deletes membership in the same transaction. The
teams workflow assembles public invite-page details; unknown invites use the
normal empty state, while database failures reach HTTP error logging. Push
subscribe/unsubscribe requests retain workspace, user and endpoint scope through
the workflow port; persistence deletes only a matching workspace/user/endpoint
tuple. Timer start/focus hold the same user and membership locks, preventing a request that
started before removal from creating an active timer after membership is gone.

Creating a team and assigning its owner now share one database transaction, so
the team cannot be left without its initial membership if the second write
fails. Account creation and password-reset consumption are atomic as well:
registration commits the user, personal team and owner membership together;
reset consumption marks the token used, changes the password and revokes all
existing sessions in one transaction. Authenticated password changes compare
the stored hash during the update so a concurrent change cannot be overwritten
by a value verified against stale credentials.

The CLI resolves its default team through the project workflow and scopes timer,
report, goal and tag operations to it. Timer start, focus-created sessions and
stop commands use the same tracking operations coordinator as HTTP, so audit
effects are consistent across those transports; webhook events are recorded
with the state transition. Project commands can select a team
explicitly. Project slugs use typed lookups rather than SQL in `cmd/paratrack`.
Every command now returns
errors to `cmd/paratrack`, which owns process exit behavior. `internal/cli`
receives input and output through a `Runtime`; only the process entrypoint
binds that runtime to `os.Stdin`, `os.Stdout` and `os.Stderr`. Commands can
therefore be embedded or exercised with isolated streams without mutating
process globals.

## Decision record: live timer creation

**Status: accepted.** Starting, focusing and stopping all timers are
application workflows shared by the CLI and HTTP adapters. The persistence
adapter owns transaction locking and atomic writes because the invariants must
hold under concurrent requests. The tracking package defines the store
contract; each transport maps failures to its own response. Explicit starts
still allow parallel timers for different activities, while focus changes the
actor's active set as one transaction.

Pause transitions write `session_pauses` in the same transaction, and the
dashboard's interval compatibility check keeps legacy timers and mixed-version
deploys honest; the tracking section above defines that read path.
Start-by-activity-ID uses the same audited `trackingops.StartActivity` transition
as named starts, so quick start does not create a second timer workflow.

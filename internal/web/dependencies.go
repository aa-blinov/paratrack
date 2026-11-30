package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/depcheck"
	"github.com/aa-blinov/paratrack/internal/importport"
	"github.com/aa-blinov/paratrack/internal/mailport"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/webhookport"
)

var ErrIncompleteServices = errors.New("HTTP application dependencies are incomplete")

// Dependencies are the workflow ports consumed by the HTTP adapter.
type Dependencies struct {
	// Idempotency answers replayed writes from the offline queue. Nil disables it.
	Idempotency          IdempotencyStore
	Billing              BillingWorkflow
	Auth                 AuthenticationDependencies
	TokenAdmin           APITokenManagementBuilding
	AuditLog             AuditWorkflow
	Teams                TeamDependencies
	TeamOps              TeamOperations
	Tracking             TrackingDependencies
	TrackingOps          TrackingOperations
	ImportedTaskTracking ImportedTaskTimerStarting
	Imports              ImportWorkflow
	Integrations         IntegrationDependencies
	Invoicing            InvoiceDependencies
	InvoiceDocuments     InvoiceDocumentBuilding
	Payroll              PayrollWorkflow
	MemberAdmin          TeamMemberManagementBuilding
	PayrollPaid          PayrollPaymentWorkflow
	Preferences          PreferenceWorkflow
	Scheduling           SchedulingWorkflow
	Tasks                TaskWorkflow
	WorkspaceFile        WorkspaceFileWorkflow
	Projects             ProjectDependencies
	Clients              ClientWorkflow
	ProjectPages         ProjectPageBuilding
	Reports              SavedReportWorkflow
	ReportBuilder        ReportBuilding
	Dashboard            DashboardBuilding
	SessionDecorations   SessionDecorationBuilding
	Push                 PushWorkflow
	Tagging              TagDependencies
	Search               SearchWorkflow
	Goals                GoalWorkflow
	CRM                  CRMWorkflow
	Calendar             CalendarWorkflow
	CalendarSync         CalendarSyncWorkflow
	Webhooks             WebhookWorkflow
	MailQueue            InvoiceMailQueue
	AgentActions         AgentActionWorkflow
}

// AuthenticationDependencies groups the HTTP consumer contracts for account
// and identity flows while retaining least-capability ports per route area.
type AuthenticationDependencies struct {
	Identity  IdentityWorkflow
	SignIn    SignInWorkflow
	Recovery  PasswordRecoveryWorkflow
	Profile   ProfileWorkflow
	APITokens APITokenWorkflow
}

// TeamDependencies groups workspace consumer contracts by responsibility.
type TeamDependencies struct {
	Directory      TeamDirectory
	Invitations    TeamInvitations
	Settings       TeamSettingsManagement
	Administration TeamAdministration
}

// ProjectDependencies separates project reads from project mutations.
type ProjectDependencies struct {
	Queries  ProjectQueries
	Commands ProjectCommands
}

// ClientWorkflow is the client directory surface used by HTTP routes. It also
// carries the budget read, because a project screen and a client screen must
// not be able to disagree about how much a project has consumed.
type ClientWorkflow interface {
	List(context.Context, appmodel.ClientCatalogQuery) ([]model.Client, error)
	GetInTeam(context.Context, appmodel.ClientScopeQuery) (model.Client, error)
	ForProject(context.Context, appmodel.ProjectScopeQuery) (model.Client, error)
	Create(context.Context, appmodel.ClientCreateRequest) (model.Client, error)
	Update(context.Context, appmodel.ClientUpdateRequest) (model.Client, error)
	Archive(context.Context, appmodel.ClientUpdateRequest) (model.Client, error)
	Restore(context.Context, appmodel.ClientUpdateRequest) (model.Client, error)
	Budgets(context.Context, appmodel.ProjectBudgetQuery) (map[int64]appmodel.ProjectBudget, error)
	Projects(context.Context, appmodel.ClientScopeQuery) ([]appmodel.ClientProject, error)
	Invoices(context.Context, appmodel.ClientScopeQuery, string) ([]appmodel.ClientInvoice, error)
	Tags(context.Context, appmodel.ClientScopeQuery) ([]string, error)
	SetTags(context.Context, appmodel.ClientTagsRequest) ([]string, error)
	// The companies of a card and of the whole workspace (FIN-36).
	Entities(context.Context, appmodel.ClientEntityListQuery) ([]model.ClientEntity, error)
	AllEntities(context.Context, int64) ([]model.ClientEntity, error)
	Entity(context.Context, appmodel.ClientEntityScopeQuery) (model.ClientEntity, error)
	CreateEntity(context.Context, appmodel.ClientEntityCreateRequest) (model.ClientEntity, error)
	UpdateEntity(context.Context, appmodel.ClientEntityUpdateRequest) (model.ClientEntity, error)
	ArchiveEntity(context.Context, appmodel.ClientEntityArchiveRequest) (model.ClientEntity, error)
	// The packages of prepaid hours (FIN-20): what a client bought, what the
	// issued documents drew, and what is left.
	Packages(context.Context, appmodel.HourPackageListQuery) ([]model.HourPackage, error)
	CreatePackage(context.Context, appmodel.HourPackageCreateRequest) (model.HourPackage, error)
	DeletePackage(context.Context, appmodel.HourPackageDeleteRequest) error
	SetPackageArchived(context.Context, appmodel.HourPackageArchiveRequest) error
}

// AuditWorkflow is the audit query and recording surface used by HTTP routes.
type AuditWorkflow interface {
	List(context.Context, appmodel.AuditListQuery) ([]model.AuditEntry, error)
	Record(context.Context, model.AuditRecord) error
	Actors(context.Context, int64) ([]int64, error)
	Labels(context.Context, []int64) (map[int64]string, error)
}

// BillingWorkflow processes provider payment events and coordinates their
// application side effects.
type BillingWorkflow interface {
	ProcessStripeWebhook(context.Context, appmodel.StripeWebhookRequest) (appmodel.StripeWebhookResult, error)
	RecordManualPayment(context.Context, appmodel.ManualPaymentRequest) error
}

// ImportWorkflow is the provider import surface exposed to HTTP routes.
type ImportWorkflow interface {
	Preview(context.Context, appmodel.ProviderImportPreviewRequest) ([]importport.ImportedEntry, error)
	RunFromProvider(context.Context, appmodel.ProviderImportRunRequest) (appmodel.ImportResult, error)
}

// SavedReportWorkflow manages saved report definitions.
type SavedReportWorkflow interface {
	Create(context.Context, appmodel.SavedReportCreateRequest) (model.SavedReport, error)
	Delete(context.Context, appmodel.SavedReportDeleteRequest) error
	List(context.Context, int64) ([]model.SavedReport, error)
}

// PushWorkflow exposes subscription controls and the device count required by
// notification settings. Delivery key material stays inside the workflow.
type PushWorkflow interface {
	PublicKey(context.Context) (string, error)
	Subscribe(context.Context, appmodel.PushSubscribeRequest) error
	SubscriptionCount(context.Context, int64) (int, error)
	UnsubscribeForMember(context.Context, appmodel.PushUnsubscribeRequest) error
	MutedTopics(context.Context, appmodel.NotificationTopicsQuery) ([]string, error)
	NotifyUsers(context.Context, appmodel.PushNotifyRequest) error
	SaveMutedTopics(context.Context, appmodel.NotificationTopicsCommand) error
	TestNotification(context.Context, appmodel.NotificationTestRequest) (appmodel.NotificationTestResult, error)
}

// WebhookWorkflow exposes endpoint management and delivery-history reads to
// HTTP routes. Event dispatch and worker lifecycle stay behind application
// workflows and runtime dependencies.
type WebhookWorkflow interface {
	Create(context.Context, appmodel.WebhookCreateRequest) (webhookport.WebhookSummary, error)
	Delete(context.Context, appmodel.WebhookDeleteRequest) error
	RotateSecret(context.Context, appmodel.WebhookRotateRequest) (string, error)
	Management(context.Context, appmodel.WebhookManagementQuery) (appmodel.WebhookManagementSnapshot, error)
	SendTest(context.Context, appmodel.WebhookTestRequest) (appmodel.WebhookTestResult, error)
}

// InvoiceMailQueue enqueues frozen invoice messages for durable delivery.
type InvoiceMailQueue interface {
	EnqueueInvoice(context.Context, mailport.InvoiceQueueRequest) error
	EnqueueReminder(context.Context, mailport.ReminderQueueRequest) error
	ResendInvoice(context.Context, mailport.InvoiceResendRequest) (bool, error)
}

// InvoiceDocumentBuilding assembles cross-workflow data shared by invoice
// pages and generated documents.
type InvoiceDocumentBuilding interface {
	Build(context.Context, appmodel.InvoiceDocumentRequest) (appmodel.InvoiceDocumentSnapshot, error)
}

// ReportBuilding is the query surface used by the HTTP adapter. Keeping the
// graph on this consumer-facing port lets it use report builders without
// requiring the concrete implementation in application wiring.
type ReportBuilding interface {
	Build(context.Context, appmodel.ReportBuildQuery) (appmodel.ReportAggregateResult, error)
	BuildStats(context.Context, appmodel.ReportStatsQuery) (appmodel.ReportStatsResult, error)
	BuildGraph(context.Context, appmodel.ReportGraphQuery) (appmodel.ReportGraphResult, error)
	BuildExport(context.Context, appmodel.ExportBuildQuery) (appmodel.ExportSnapshot, error)
}

// GoalWorkflow is the manager and display surface for team goals.
type GoalWorkflow interface {
	Management(context.Context, appmodel.GoalProgressQuery) (appmodel.GoalManagementSnapshot, error)
	DeleteForManager(context.Context, appmodel.GoalDeleteRequest) error
	List(context.Context, appmodel.GoalListQuery) ([]model.Goal, error)
	Progress(context.Context, appmodel.GoalProgressQuery) ([]appmodel.GoalProgress, error)
	UpsertForManager(context.Context, appmodel.GoalUpsertRequest) (model.Goal, error)
}

// CRMWorkflow is the client, deal and activity surface for HTTP routes and the
// MCP tools. Both transports call the same workflow, so a rule has one home.
type CRMWorkflow interface {
	CreateContact(context.Context, appmodel.CRMContactCreateRequest) (model.CRMContact, error)
	DeleteContact(context.Context, appmodel.CRMContactDeleteRequest) error
	UpdateContact(context.Context, appmodel.CRMContactUpdateRequest) (model.CRMContact, error)
	Contacts(context.Context, appmodel.CRMContactListQuery) ([]model.CRMContact, error)
	CreateDeal(context.Context, appmodel.CRMDealCreateRequest) (model.CRMDeal, error)
	Deal(context.Context, appmodel.CRMDealLookupQuery) (model.CRMDeal, error)
	Deals(context.Context, appmodel.CRMDealListQuery) ([]model.CRMDeal, error)
	Pipeline(context.Context, appmodel.CRMDealListQuery) (appmodel.CRMPipeline, error)
	UpdateDeal(context.Context, appmodel.CRMDealUpdateRequest) (model.CRMDeal, error)
	MoveDealStage(context.Context, appmodel.CRMDealStageRequest) (model.CRMDeal, error)
	CreateDealProject(context.Context, appmodel.CRMDealProjectRequest) (model.CRMDeal, error)
	Stages(context.Context, appmodel.CRMStageListQuery) ([]model.CRMStage, error)
	CreateStage(context.Context, appmodel.CRMStageCreateRequest) (model.CRMStage, error)
	UpdateStage(context.Context, appmodel.CRMStageUpdateRequest) (model.CRMStage, error)
	MoveStage(context.Context, appmodel.CRMStageMoveRequest) (model.CRMStage, error)
	DeleteStage(context.Context, appmodel.CRMStageDeleteRequest) error
	LogActivity(context.Context, appmodel.CRMActivityCreateRequest) (model.CRMActivity, error)
	Activities(context.Context, appmodel.CRMActivityListQuery) ([]model.CRMActivity, error)
	CreateLead(context.Context, appmodel.CRMLeadCreateRequest) (model.CRMLead, error)
	Leads(context.Context, appmodel.CRMLeadListQuery) ([]model.CRMLead, error)
	UpdateLead(context.Context, appmodel.CRMLeadUpdateRequest) (model.CRMLead, error)
	MoveLeadStatus(context.Context, appmodel.CRMLeadStatusRequest) (model.CRMLead, error)
	ConvertLead(context.Context, appmodel.CRMLeadConvertRequest) (model.CRMLead, error)
	LeadResponseStats(context.Context, appmodel.CRMLeadResponseStatsQuery) (model.CRMLeadResponseStats, error)
	FunnelReport(context.Context, appmodel.CRMFunnelQuery) (model.CRMFunnel, error)
	CreateIntakeKey(context.Context, appmodel.CRMIntakeKeyRequest) (string, model.CRMIntakeKey, error)
	RevokeIntakeKey(context.Context, appmodel.CRMIntakeKeyRequest) error
	IntakeKeyStatus(context.Context, appmodel.CRMIntakeKeyQuery) (model.CRMIntakeKey, error)
	IntakeKeyTeam(context.Context, string) (int64, error)
	CaptureIntakeLead(context.Context, appmodel.CRMLeadIntakeRequest) (model.CRMLead, error)
}

// AgentActionWorkflow is the confirmation queue the agent's requests wait in. The
// transport reads and decides requests here and runs the action itself, through the
// same service the page uses for that action.
type AgentActionWorkflow interface {
	Request(context.Context, appmodel.AgentActionCreateRequest) (appmodel.AgentActionView, error)
	Pending(context.Context, appmodel.AgentActionListQuery) ([]appmodel.AgentActionView, error)
	Journal(context.Context, appmodel.AgentActionListQuery) ([]appmodel.AgentActionView, error)
	Decide(context.Context, appmodel.AgentActionDecisionRequest) (appmodel.AgentActionView, error)
	Finish(context.Context, appmodel.AgentActionFinishRequest) error
}

// CalendarSyncWorkflow is a member's own calendar connections in a workspace (CRM-19).
type CalendarSyncWorkflow interface {
	Providers() []string
	Connections(context.Context, int64, int64) ([]appmodel.CalendarConnection, error)
	BeginConnect(context.Context, appmodel.CalendarConnectRequest) (string, error)
	CompleteConnect(context.Context, appmodel.CalendarConnectCallbackRequest) error
	Disconnect(context.Context, int64, int64, string) error
	SyncMine(context.Context, int64, int64) ([]appmodel.CalendarConnection, error)
}

// CalendarWorkflow is the team event surface for HTTP routes and the MCP tools.
type CalendarWorkflow interface {
	Create(context.Context, appmodel.CalendarEventCreateRequest) (model.CalendarEvent, error)
	Update(context.Context, appmodel.CalendarEventUpdateRequest) (model.CalendarEvent, error)
	Delete(context.Context, appmodel.CalendarEventDeleteRequest) error
	Agenda(context.Context, appmodel.CalendarEventListQuery) ([]model.CalendarEvent, error)
}

// PreferenceWorkflow exposes a user's persisted interface preferences.
type PreferenceWorkflow interface {
	Load(context.Context, int64) (appmodel.UserPreferences, error)
	Save(context.Context, appmodel.PreferencesSaveRequest) error
}

// SchedulingWorkflow exposes schedule reads and cell updates to HTTP routes.
type SchedulingWorkflow interface {
	List(context.Context, appmodel.ScheduleQuery) (appmodel.ScheduleSnapshot, error)
	SetCell(context.Context, appmodel.ScheduleCellRequest) error
	PlannedMinutesByUser(ctx context.Context, teamID int64, from, to time.Time) (map[int64]int, error)
	CopyScheduleWeek(context.Context, appmodel.ScheduleCopyRequest) (appmodel.ScheduleCopyResult, error)
	SetScheduleAdminMinutes(context.Context, appmodel.ScheduleAdminRequest) error
	ProjectPlanByMember(ctx context.Context, teamID, projectID int64, now time.Time) (planned, tracked map[int64]int, err error)
	PlannedAhead(ctx context.Context, teamID, projectID int64, from time.Time) (int, error)
	ProjectWeekTotals(ctx context.Context, teamID, projectID int64, weeks []time.Time, now time.Time) ([]appmodel.ProjectWeekTotal, error)
	SetProjectWeeklyNorm(ctx context.Context, request appmodel.ProjectWeeklyNormRequest) error
	ProjectWeeklyNorm(ctx context.Context, teamID, projectID int64) (int, bool, error)
	PlannedFromDayForUser(ctx context.Context, teamID, projectID, userID int64, from time.Time) (int, error)
	TrackedSecondsByPersonDay(ctx context.Context, query appmodel.PersonDayQuery) (map[int64][]int, error)
	TrackedSecondsByPersonProject(ctx context.Context, query appmodel.PersonDayQuery) (map[int64]map[int64]int, error)
	SetDayMark(ctx context.Context, request appmodel.DayMarkRequest) error
	MarkWorkday(ctx context.Context, request appmodel.WorkdayRequest) error
	TrackedSecondsByProject(ctx context.Context, query appmodel.PersonDayQuery) (map[int64]int, error)
	WorkdayOf(ctx context.Context, teamID, userID int64, day string) (appmodel.WorkdayMark, bool, error)
	DayMarks(ctx context.Context, teamID int64, from, until string) ([]appmodel.DayMark, error)
	SetTeamHolidays(ctx context.Context, request appmodel.TeamHolidayRequest) error
	SetAbsence(ctx context.Context, request appmodel.AbsenceRequest) error
	Absences(ctx context.Context, teamID int64, from, until string) ([]appmodel.Absence, error)
	TeamHolidays(ctx context.Context, teamID int64, from, until string) (map[string]string, error)
	TeamWorkdays(ctx context.Context, teamID int64, from, until string) (map[string]string, error)
	TeamShortDays(ctx context.Context, teamID int64, from, until string) (map[string]string, error)
	MovePlanFromDay(ctx context.Context, request appmodel.PlanMoveRequest) (int, error)
	AddLine(ctx context.Context, request appmodel.ScheduleLineRequest) error
	RemoveLine(ctx context.Context, request appmodel.ScheduleLineRequest) error
}

// SearchWorkflow answers the global search across the workspace (UI-01).
type SearchWorkflow interface {
	Find(context.Context, appmodel.SearchQuery) (appmodel.SearchResults, error)
}

// TagDependencies separates tag reads from mutations at the HTTP boundary.
type TagDependencies struct {
	Queries  TagQueries
	Commands TagCommands
}

// TagQueries provides the tag views used by HTTP routes.
type TagQueries interface {
	List(context.Context, appmodel.TagListQuery) ([]model.Tag, error)
	ListWithCounts(context.Context, appmodel.TagListQuery) ([]appmodel.TagWithCount, error)
}

// TagCommands manages tags and their session assignments.
type TagCommands interface {
	AttachForMember(context.Context, appmodel.SessionTagRequest) error
	CreateForMember(context.Context, appmodel.TagCreateRequest) (model.Tag, error)
	Delete(context.Context, appmodel.TagDeleteRequest) error
	DetachForMember(context.Context, appmodel.SessionTagRequest) error
	Rename(context.Context, appmodel.TagRenameRequest) (model.Tag, error)
}

// SessionDecorationBuilding batches optional tag and project metadata for session rows.
type SessionDecorationBuilding interface {
	Build(context.Context, appmodel.SessionDecorationRequest) (appmodel.SessionDecorationSnapshot, error)
	BuildRow(context.Context, appmodel.SessionLookupQuery) (appmodel.SessionDecorationRowSnapshot, error)
}

// ProjectQueries provides project and activity data to HTTP views.
type ProjectQueries interface {
	Detail(context.Context, appmodel.ProjectDetailRequest) (appmodel.ProjectDetail, error)
	GetBySlug(context.Context, appmodel.ProjectSlugQuery) (model.Project, error)
	List(context.Context, appmodel.ProjectCatalogQuery) ([]model.Project, error)
	ListWithUsage(context.Context, appmodel.ProjectUsageQuery) (appmodel.ProjectListSnapshot, error)
}

// ProjectCommands owns project and activity assignment mutations.
type ProjectCommands interface {
	AssignActivity(context.Context, appmodel.AssignActivityProjectRequest) error
	Create(context.Context, appmodel.ProjectCreateRequest) (model.Project, error)
	Delete(context.Context, appmodel.ProjectMutationRequest) error
	DeleteBySlug(context.Context, appmodel.ProjectSlugMutationRequest) error
	Update(context.Context, appmodel.ProjectUpdateRequest) (model.Project, error)
	UpdateBySlug(context.Context, appmodel.ProjectSlugUpdateRequest) (model.Project, error)
	UpdateRate(context.Context, appmodel.ProjectRateRequest) error
	// The estimate stages of a project (FIN-21).
	Stages(context.Context, appmodel.ProjectStageListQuery) ([]model.ProjectStage, error)
	CreateStage(context.Context, appmodel.ProjectStageCreateRequest) (model.ProjectStage, error)
	DeleteStage(context.Context, appmodel.ProjectStageDeleteRequest) error
	SetStageArchived(context.Context, appmodel.ProjectStageArchiveRequest) error
}

// ProjectPageBuilding assembles cross-workflow data for project detail views.
type ProjectPageBuilding interface {
	Build(context.Context, appmodel.ProjectPageRequest) (appmodel.ProjectPageSnapshot, error)
}

// PayrollWorkflow is the payroll operation set consumed by HTTP routes.
type PayrollWorkflow interface {
	CreateRun(context.Context, appmodel.PayrollDraftRequest) (model.PayrollRun, []model.PayrollRun, error)
	DeleteDraft(context.Context, appmodel.PayrollMutationRequest) error
	Unpay(context.Context, appmodel.PayrollUnpayRequest) error
	GetRun(context.Context, int64, int64) (appmodel.PayrollRunDetail, error)
	ListRuns(context.Context, appmodel.PayrollRunListQuery) ([]appmodel.PayrollRunSummary, error)
	MemberLines(context.Context, appmodel.MemberPayrollQuery) ([]appmodel.MemberPayrollLine, error)
	UnapprovedPayrollTime(context.Context, int64, time.Time, time.Time) (*model.PayrollNotApprovedError, error)
	UnapprovedPayrollStarts(context.Context, int64, time.Time, time.Time) ([]time.Time, error)
	UnapprovedPayrollSessions(context.Context, int64, time.Time, time.Time) ([]appmodel.UnapprovedPayrollSession, error)
	PreviewLines(context.Context, int64, time.Time, time.Time, []int64) ([]model.PayrollLine, error)
	PreviewOverlaps(context.Context, int64, time.Time, time.Time, []int64) ([]model.PayrollRun, error)
	PreviewSelection(context.Context, appmodel.PayrollPreviewRequest) (appmodel.PayrollPreview, error)
	MemberSettings(context.Context, int64) ([]model.MemberPayrollSettings, error)
	UpdateMemberPay(context.Context, appmodel.PayrollMemberPayRequest) error
	AddAdjustment(context.Context, appmodel.PayrollAdjustmentRequest) error
	DeleteAdjustment(context.Context, appmodel.PayrollAdjustmentDeleteRequest) error
	RecalculateDraft(context.Context, appmodel.PayrollRecalculateRequest) (appmodel.PayrollRecalculateResult, error)
	PreviewRecalculation(context.Context, appmodel.PayrollRecalculateRequest) (appmodel.PayrollRecalculateResult, error)
}

// PayrollPaymentWorkflow includes payment-transition side effects used by the
// HTTP adapter as one application operation.
type PayrollPaymentWorkflow interface {
	MarkPaid(context.Context, appmodel.PayrollMutationRequest) error
}

// InvoiceDependencies separates invoice queries, draft operations and payment
// link operations at the HTTP boundary.
type InvoiceDependencies struct {
	Queries      InvoiceQueries
	Drafts       InvoiceDrafts
	PaymentLinks InvoicePaymentLinks
	Shares       InvoiceShares
}

// InvoiceShares makes and opens the links a client uses to read an invoice without an
// account (FIN-13).
type InvoiceShares interface {
	CreateShareLink(context.Context, appmodel.InvoiceShareRequest) (string, time.Time, error)
	ResolveShareLink(context.Context, string, time.Time) (appmodel.InvoiceShareLookup, error)
	RevokeShareLinks(context.Context, appmodel.InvoiceShareRevokeRequest) (int64, error)
	ShareLinks(context.Context, appmodel.InvoiceShareLookupQuery) ([]appmodel.InvoiceShareLinkView, error)
}

// InvoiceQueries provides the read capabilities used by invoice pages and
// payment handlers.
type InvoiceQueries interface {
	BuildIndex(context.Context, appmodel.InvoiceIndexRequest) (appmodel.InvoiceIndexSnapshot, error)
	UnapprovedWeeks(context.Context, int64, int64, time.Time, time.Time) ([]time.Time, error)
	Get(context.Context, appmodel.InvoiceLookupQuery) (appmodel.InvoiceDetailResult, error)
	Sessions(context.Context, appmodel.InvoiceLookupQuery) ([]appmodel.InvoiceSessionRow, error)
	SessionEdits(context.Context, appmodel.InvoiceLookupQuery) ([]appmodel.SessionEditRow, error)
	HideNames(context.Context, appmodel.InvoiceLookupQuery) (appmodel.InvoiceHideNames, error)
	IssuedSnapshot(context.Context, appmodel.InvoiceLookupQuery) (string, error)
	VoidReason(context.Context, appmodel.InvoiceLookupQuery) (string, error)
	SaveIssuedSnapshot(context.Context, appmodel.InvoiceSnapshotSaveRequest) error
	Reconcile(context.Context, appmodel.ReconcileQuery) ([]appmodel.ClientReconciliation, error)
	PreviewLines(context.Context, int64, time.Time, time.Time, int64) ([]model.InvoiceLine, error)
	ExportLines(context.Context, appmodel.InvoiceExportQuery) ([]appmodel.InvoiceExportLine, error)
	// PackageDraw is what an issued document took from the client's prepaid
	// hours (FIN-20).
	PackageDraw(context.Context, appmodel.InvoiceLookupQuery) (*appmodel.InvoicePackageDraw, error)
	// AccountantDesk lists the workspaces a bookkeeper serves (FIN-22).
	AccountantDesk(context.Context, int64, string) ([]appmodel.AccountantWorkspace, error)
	PaymentLedger(context.Context, appmodel.InvoiceExportQuery) ([]appmodel.PaymentLedgerRow, error)
	StripeReady(context.Context, int64) (bool, error)
	UnbilledProjectTime(context.Context, appmodel.UnbilledProjectQuery) ([]appmodel.UnbilledProject, error)
}

// InvoiceDrafts owns draft lifecycle and invoice history assignment.
type InvoiceDrafts interface {
	AssignHistoryToBillableProject(context.Context, appmodel.AssignBillableHistoryRequest) error
	CreateDraftWithOverlapCheck(context.Context, appmodel.InvoiceDraftRequest) (appmodel.InvoiceDraftCreation, error)
	DeleteDraft(context.Context, appmodel.InvoiceMutationRequest) error
	MarkSent(context.Context, appmodel.InvoiceMutationRequest) error
	BookPayment(context.Context, appmodel.InvoicePaymentRequest) (bool, error)
	ReversePayment(context.Context, appmodel.InvoicePaymentReverseRequest) error
	RecordPaymentBatch(context.Context, appmodel.InvoicePaymentBatchRequest) (appmodel.InvoicePaymentBatchResult, error)
	AllocatePaymentBatch(context.Context, appmodel.InvoicePaymentAllocationRequest) (appmodel.InvoicePaymentBatchResult, error)
	ReversePaymentBatch(context.Context, appmodel.InvoicePaymentBatchReverseRequest) error
	Void(context.Context, appmodel.InvoiceVoidRequest) error
	RebuildDraft(context.Context, appmodel.InvoiceMutationRequest) error
	SetReceipt(context.Context, appmodel.InvoiceReceiptRequest) error
	UpdateDraftDetails(context.Context, appmodel.InvoiceDraftUpdateRequest) error
	AddDraftLine(context.Context, appmodel.InvoiceLineAddRequest) error
	DeleteDraftLine(context.Context, appmodel.InvoiceLineDeleteRequest) error
}

// InvoicePaymentLinks contains the provider and manual payment-link actions.
type InvoicePaymentLinks interface {
	CreateStripePaymentLink(context.Context, appmodel.InvoiceStripeLinkRequest) (appmodel.InvoiceStripePaymentLink, error)
	SetManualPaymentLink(context.Context, appmodel.InvoiceManualLinkRequest) error
}

// IntegrationDependencies separates integration reads from provider commands
// at the HTTP boundary.
type IntegrationDependencies struct {
	Queries  IntegrationQueries
	Commands IntegrationCommands
}

// IntegrationQueries serves integration and imported-task views.
type IntegrationQueries interface {
	Management(context.Context, int64) (appmodel.IntegrationManagementSnapshot, error)
	Detail(context.Context, appmodel.IntegrationLookupQuery) (appmodel.IntegrationDetailSnapshot, error)
	List(context.Context, int64) ([]appmodel.IntegrationSummary, error)
	Summary(context.Context, appmodel.IntegrationLookupQuery) (appmodel.IntegrationSummary, error)
	Task(context.Context, appmodel.ExternalTaskLookupQuery) (model.ExternalTask, error)
	Tasks(context.Context, appmodel.IntegrationLookupQuery) ([]model.ExternalTask, error)
	TasksForTeam(context.Context, int64) ([]appmodel.ExternalTaskWithProvider, error)
}

// IntegrationCommands manages provider connections and synchronization.
// Provider access and credentials remain behind this contract.
type IntegrationCommands interface {
	ConnectAndSync(context.Context, appmodel.IntegrationCreateRequest) (appmodel.IntegrationConnectResult, error)
	Delete(context.Context, appmodel.IntegrationMutationRequest) error
	SyncProvider(context.Context, appmodel.IntegrationMutationRequest) (int, error)
}

// TrackingDependencies separates session reads from direct tracking commands.
type TrackingDependencies struct {
	Queries  TrackingQueries
	Commands TrackingCommands
}

// TrackingQueries provides session, activity and timesheet reads to HTTP views.
type TrackingQueries interface {
	ActiveSessions(context.Context, int64) ([]appmodel.ActiveSession, error)
	Activity(context.Context, int64, int64) (model.Activity, error)
	ClosedSessions(context.Context, appmodel.ClosedSessionsQuery) ([]appmodel.ActiveSession, error)
	FindActivity(context.Context, appmodel.ActivityNameQuery) (model.Activity, error)
	// ListActivities carries each activity's stored mark, so views that
	// aggregate by name can resolve colours without threading ids through
	// every aggregation query.
	ListActivities(context.Context, int64, bool) ([]model.Activity, error)
	HasAnySession(context.Context, int64) (bool, error)
	Session(context.Context, int64, int64) (model.Session, error)
	SessionProjectImpact(context.Context, appmodel.SessionProjectImpactQuery) (appmodel.SessionProjectImpact, error)
	SessionHistoryPage(context.Context, appmodel.SessionHistoryPageQuery) (appmodel.SessionPage, error)
	// ClosedMonths reads the months the workspace closed as a whole (FIN-25).
	ClosedMonths(context.Context, int64) ([]appmodel.PeriodClose, error)
	Timesheet(context.Context, appmodel.TimesheetRequest) (appmodel.TimesheetWeek, error)
	TimesheetApprovals(context.Context, int64, time.Time, time.Time) ([]appmodel.TimesheetApproval, error)
	TimesheetAutoLockCutoff(context.Context, int64) (time.Time, bool, error)
	TimeEditRequests(context.Context, int64, int64, bool) ([]appmodel.TimeEditRequest, error)
}

// TrackingCommands handles direct session and timesheet mutations that do not
// require the cross-cutting transition coordinator.
type TrackingCommands interface {
	ClearRow(context.Context, appmodel.TimesheetRowClearRequest) error
	Pause(context.Context, appmodel.TimerSessionRequest) (model.Session, error)
	PauseAll(context.Context, appmodel.TimerStopAllRequest) ([]int64, error)
	Resume(context.Context, appmodel.TimerSessionRequest) (model.Session, error)
	SetDayTotal(context.Context, appmodel.TimesheetCellUpdateRequest) error
	RequestTimeEdit(context.Context, appmodel.TimeEditCreateRequest) (appmodel.TimeEditRequest, error)
	DecideTimeEdit(context.Context, appmodel.TimeEditDecisionRequest) error
	ApproveWeek(context.Context, appmodel.TimesheetApprovalRequest) error
	ReopenWeek(context.Context, appmodel.TimesheetApprovalRequest) error
	ClosePeriod(context.Context, appmodel.PeriodCloseRequest) error
	ReopenPeriod(context.Context, appmodel.PeriodCloseRequest) error
	UpdateFields(context.Context, appmodel.SessionUpdateRequest) error
}

// TrackingOperations coordinates named timer actions and session transitions
// that span tracking, projects, or cross-cutting side effects.
type TrackingOperations interface {
	AddClosedActivity(context.Context, appmodel.TimerAddByNameRequest) (model.Activity, model.Session, error)
	Focus(context.Context, appmodel.TimerFocusRequest) (appmodel.FocusResult, error)
	FocusActivity(context.Context, appmodel.TimerFocusByNameRequest) (model.Activity, appmodel.FocusResult, error)
	FocusActivityForMember(context.Context, appmodel.TimerFocusForMemberRequest) (model.Activity, appmodel.FocusResult, error)
	Delete(context.Context, appmodel.SessionDeleteRequest) error
	Reopen(context.Context, appmodel.TimerReopenRequest) (model.Session, error)
	Start(context.Context, appmodel.TimerStartRequest) (model.Session, error)
	StartActivity(context.Context, appmodel.TimerStartByNameRequest) (model.Activity, model.Session, error)
	Stop(context.Context, appmodel.TimerStopRequest) (appmodel.TimerStopResult, error)
	StopAll(context.Context, appmodel.TimerStopAllRequest) ([]int64, error)
}

type ImportedTaskTimerStarting interface {
	Start(context.Context, appmodel.ImportedTaskStartRequest) (model.Activity, model.Session, error)
}

// IdentityWorkflow resolves authenticated users and maintains their sessions.
type IdentityWorkflow interface {
	APITokenByRaw(context.Context, appmodel.APITokenLookupRequest) (appmodel.APITokenIdentity, error)
	Logout(context.Context, appmodel.LogoutRequest) error
	IdentityByID(context.Context, int64) (appmodel.UserIdentity, error)
	AuthenticateSessionToken(context.Context, string) (appmodel.UserIdentity, error)
}

// SignInWorkflow handles password, SSO and account-registration sign-in.
type SignInWorkflow interface {
	AuthenticatePassword(context.Context, appmodel.PasswordLoginRequest) (appmodel.UserIdentity, appmodel.AuthSessionCredential, error)
	AuthenticateSSO(context.Context, appmodel.SSOAuthenticationRequest) (appmodel.UserIdentity, appmodel.AuthSessionCredential, bool, error)
	RegisterAndStartSession(context.Context, appmodel.RegistrationRequest) (appmodel.AuthSessionCredential, int64, error)
	// RegisterAccount is the signup: with the email check on it leaves a confirmation token
	// to mail instead of a session (SEC-01).
	RegisterAccount(context.Context, appmodel.RegistrationRequest) (appmodel.RegistrationOutcome, error)
	ResendEmailVerification(context.Context, int64) (appmodel.UserIdentity, string, error)
	ConfirmEmail(context.Context, string) (appmodel.UserIdentity, error)
	// StartTwoFactor opens the code step after a correct password (SEC-02).
	StartTwoFactor(context.Context, int64) (string, error)
	CompleteTwoFactor(context.Context, appmodel.TwoFactorLoginRequest) (appmodel.UserIdentity, appmodel.AuthSessionCredential, error)
}

// PasswordRecoveryWorkflow owns password reset request and completion.
type PasswordRecoveryWorkflow interface {
	CompletePasswordReset(context.Context, appmodel.PasswordResetCompletionRequest) (appmodel.UserIdentity, appmodel.AuthSessionCredential, error)
	RequestPasswordReset(context.Context, appmodel.PasswordResetRequest) (appmodel.UserIdentity, string, error)
}

// ProfileWorkflow exposes signed-in profile changes.
type ProfileWorkflow interface {
	UpdateName(context.Context, appmodel.ProfileNameRequest) error
	ChangeEmail(context.Context, appmodel.ProfileEmailRequest) error
	ChangePassword(context.Context, appmodel.PasswordChangeRequest) error
	// The two-factor set-up on the profile page (SEC-02).
	TwoFactorEnabled(context.Context, int64) (bool, error)
	BeginTwoFactor(context.Context, int64) (appmodel.TwoFactorSetup, error)
	ConfirmTwoFactor(context.Context, appmodel.TwoFactorConfirmRequest) ([]string, error)
	DisableTwoFactor(context.Context, appmodel.TwoFactorDisableRequest) error
}

// APITokenWorkflow manages a user's personal API tokens.
type APITokenWorkflow interface {
	CreateAPIToken(context.Context, appmodel.APITokenCreateRequest) (string, appmodel.APITokenSummary, error)
	DeleteAPIToken(context.Context, appmodel.APITokenDeleteRequest) error
	ListAPITokens(context.Context, appmodel.APITokenListRequest) ([]appmodel.APITokenSummary, error)
}

type APITokenManagementBuilding interface {
	Management(context.Context, appmodel.APITokenListRequest) (appmodel.APITokenManagementSnapshot, error)
}

// TeamDirectory is the workspace and membership query surface consumed by
// HTTP routes.
type TeamDirectory interface {
	FindByID(context.Context, int64) (model.Team, error)
	IsMember(context.Context, appmodel.TeamMembershipQuery) (model.TeamRole, bool, error)
	Members(context.Context, int64) ([]model.TeamMember, error)
	FormerMembers(context.Context, int64) ([]model.FormerMember, error)
	MembershipForUser(context.Context, appmodel.TeamMembershipQuery) (model.TeamMembership, bool, error)
	MembershipsForUser(context.Context, int64) ([]model.TeamMembership, error)
}

type TeamMemberManagementBuilding interface {
	Management(context.Context, int64) (appmodel.TeamMemberManagementSnapshot, error)
	Planning(context.Context, int64) ([]model.MemberPlanningSettings, error)
}

// TeamInvitations handles workspace invitation lifecycle operations.
type TeamInvitations interface {
	AcceptInvite(context.Context, appmodel.TeamInviteAcceptRequest) (model.Team, error)
	FindInvite(context.Context, string) (appmodel.TeamInviteResult, error)
	InvitePage(context.Context, string) (appmodel.TeamInvitePageSnapshot, error)
	InvitesForTeam(context.Context, int64) ([]appmodel.TeamInviteResult, error)
	NewInvite(context.Context, appmodel.TeamInviteCreateRequest) (appmodel.TeamInviteResult, error)
	RevokeInvite(context.Context, appmodel.TeamInviteRevokeRequest) error
}

// TeamSettingsManagement exposes workspace configuration reads and writes.
type TeamSettingsManagement interface {
	BillingRules(context.Context, int64) (model.BillingRules, error)
	// Rates is each member's hourly rate for the client, by user id: a
	// project without a rate of its own is priced by these.
	Rates(context.Context, int64) (map[int64]int, error)
	Currency(context.Context, int64) (string, error)
	SectionModules(context.Context, int64) (map[string]bool, error)
	SectionsChosen(context.Context, int64) (bool, error)
	Settings(context.Context, int64) (model.TeamSettings, error)
	UpdateLogo(context.Context, appmodel.TeamLogoRequest) error
	UpdateModules(context.Context, appmodel.TeamModulesRequest) error
	UpdateRequisites(context.Context, appmodel.TeamRequisitesRequest) error
}

// TeamAdministration contains workspace and membership mutations that do not
// require the coordinated audit operations in TeamOperations.
type TeamAdministration interface {
	Create(context.Context, appmodel.TeamCreateRequest) (model.Team, error)
	RemoveMember(context.Context, appmodel.TeamMemberRemovalRequest) error
	ReturnMember(context.Context, appmodel.TeamMemberReturnRequest) error
	Rename(context.Context, appmodel.TeamRenameRequest) error
	SetCalendar(context.Context, appmodel.TeamCalendarRequest) error
}

// TeamOperations contains workspace mutations whose audit records are part of
// the same application operation.
type TeamOperations interface {
	DeleteWorkspace(context.Context, appmodel.WorkspaceDeleteRequest) ([]int64, error)
	SetRole(context.Context, appmodel.TeamMemberRoleRequest) error
	SetStripeCredentials(context.Context, appmodel.TeamStripeCredentialsRequest) error
	TransferOwnership(context.Context, appmodel.TeamOwnershipTransferRequest) error
	UpdateBilling(context.Context, appmodel.TeamBillingRequest) error
	UpdateCurrency(context.Context, appmodel.TeamCurrencyRequest) error
}

// DashboardBuilding is the dashboard query surface used by the HTTP adapter.
type DashboardBuilding interface {
	Build(context.Context, appmodel.DashboardQuery) (appmodel.DashboardSnapshot, error)
	BuildActiveList(context.Context, int64) (appmodel.ActiveListSnapshot, error)
}

// Validate reports missing required workflows before an adapter starts
// serving requests.
func (s Dependencies) Validate() error {
	return s.validate(
		dependency{"billing", depcheck.IsNil(s.Billing)},
		dependency{"identity", depcheck.IsNil(s.Auth.Identity)},
		dependency{"sign in", depcheck.IsNil(s.Auth.SignIn)},
		dependency{"password recovery", depcheck.IsNil(s.Auth.Recovery)},
		dependency{"profile", depcheck.IsNil(s.Auth.Profile)},
		dependency{"API tokens", depcheck.IsNil(s.Auth.APITokens)},
		dependency{"API token management", depcheck.IsNil(s.TokenAdmin)},
		dependency{"audit", depcheck.IsNil(s.AuditLog)},
		dependency{"team directory", depcheck.IsNil(s.Teams.Directory)},
		dependency{"team invitations", depcheck.IsNil(s.Teams.Invitations)},
		dependency{"team settings", depcheck.IsNil(s.Teams.Settings)},
		dependency{"team administration", depcheck.IsNil(s.Teams.Administration)},
		dependency{"team operations", depcheck.IsNil(s.TeamOps)},
		dependency{"team member administration", depcheck.IsNil(s.MemberAdmin)},
		dependency{"tracking queries", depcheck.IsNil(s.Tracking.Queries)},
		dependency{"tracking commands", depcheck.IsNil(s.Tracking.Commands)},
		dependency{"tracking operations", depcheck.IsNil(s.TrackingOps)},
		dependency{"imported task tracking", depcheck.IsNil(s.ImportedTaskTracking)},
		dependency{"imports", depcheck.IsNil(s.Imports)},
		dependency{"integration queries", depcheck.IsNil(s.Integrations.Queries)},
		dependency{"integration commands", depcheck.IsNil(s.Integrations.Commands)},
		dependency{"invoice queries", depcheck.IsNil(s.Invoicing.Queries)},
		dependency{"invoice drafts", depcheck.IsNil(s.Invoicing.Drafts)},
		dependency{"invoice payment links", depcheck.IsNil(s.Invoicing.PaymentLinks)},
		dependency{"invoice shares", depcheck.IsNil(s.Invoicing.Shares)},
		dependency{"search", depcheck.IsNil(s.Search)},
		dependency{"invoice documents", depcheck.IsNil(s.InvoiceDocuments)},
		dependency{"payroll", depcheck.IsNil(s.Payroll)},
		dependency{"payroll payment operations", depcheck.IsNil(s.PayrollPaid)},
		dependency{"preferences", depcheck.IsNil(s.Preferences)},
		dependency{"scheduling", depcheck.IsNil(s.Scheduling)},
		dependency{"tasks", depcheck.IsNil(s.Tasks)},
		dependency{"workspace file", depcheck.IsNil(s.WorkspaceFile)},
		dependency{"project queries", depcheck.IsNil(s.Projects.Queries)},
		dependency{"project commands", depcheck.IsNil(s.Projects.Commands)},
		dependency{"project page builder", depcheck.IsNil(s.ProjectPages)},
		dependency{"reports", depcheck.IsNil(s.Reports)},
		dependency{"report builder", depcheck.IsNil(s.ReportBuilder)},
		dependency{"dashboard builder", depcheck.IsNil(s.Dashboard)},
		dependency{"push", depcheck.IsNil(s.Push)},
		dependency{"tag queries", depcheck.IsNil(s.Tagging.Queries)},
		dependency{"tag commands", depcheck.IsNil(s.Tagging.Commands)},
		dependency{"session decorations", depcheck.IsNil(s.SessionDecorations)},
		dependency{"goals", depcheck.IsNil(s.Goals)},
		dependency{"CRM", depcheck.IsNil(s.CRM)},
		dependency{"calendar", depcheck.IsNil(s.Calendar)},
		dependency{"calendar sync", depcheck.IsNil(s.CalendarSync)},
		dependency{"webhooks", depcheck.IsNil(s.Webhooks)},
		dependency{"mail queue", depcheck.IsNil(s.MailQueue)},
		dependency{"agent actions", depcheck.IsNil(s.AgentActions)},
	)
}

type dependency struct {
	name  string
	isNil bool
}

func (s Dependencies) validate(required ...dependency) error {
	for _, dependency := range required {
		if dependency.isNil {
			return fmt.Errorf("%w: %s", ErrIncompleteServices, dependency.name)
		}
	}
	return nil
}

// WorkspaceFileWorkflow writes a workspace's export file as it reads the records,
// and restores one from the body of a request.
type WorkspaceFileWorkflow interface {
	Export(ctx context.Context, request appmodel.WorkspaceExportRequest, w io.Writer, begin func(slug string, exportedAt time.Time)) error
	Restore(ctx context.Context, callerID int64, body io.Reader) (appmodel.WorkspaceRestoreResult, error)
}

// TaskWorkflow is the task board the HTTP adapter drives.
type TaskWorkflow interface {
	Create(ctx context.Context, request appmodel.TaskCreateRequest) (model.Task, error)
	Update(ctx context.Context, request appmodel.TaskUpdateRequest) (model.Task, error)
	SetStatus(ctx context.Context, request appmodel.TaskStatusRequest) error
	Archive(ctx context.Context, request appmodel.TaskArchiveRequest) error
	Restore(ctx context.Context, request appmodel.TaskRestoreRequest) error
	LinkActivity(ctx context.Context, request appmodel.TaskActivityRequest) (appmodel.Activity, error)
	List(ctx context.Context, query appmodel.TaskQuery) ([]appmodel.TaskRow, error)
	Linkable(ctx context.Context, query appmodel.TaskQuery) ([]appmodel.Activity, error)
	ActivityHasTask(ctx context.Context, teamID, activityID int64) (bool, error)
	TrackedSecondsByTask(ctx context.Context, query appmodel.TaskReportQuery) (map[int64]int, error)
	ImportGitHubProject(ctx context.Context, request appmodel.GitHubImportRequest) (appmodel.TaskImportResult, error)
	AddComment(ctx context.Context, request appmodel.TaskCommentRequest) (appmodel.TaskComment, error)
	TaskOfActivity(ctx context.Context, teamID, activityID int64) (int64, error)
	StartWork(ctx context.Context, request appmodel.TaskStartRequest) error
	Comments(ctx context.Context, teamID, taskID int64) ([]appmodel.TaskComment, error)
	AddChecklistItem(ctx context.Context, request appmodel.TaskChecklistAddRequest) (appmodel.TaskChecklistItem, error)
	SetChecklistItem(ctx context.Context, request appmodel.TaskChecklistSetRequest) error
	DeleteChecklistItem(ctx context.Context, request appmodel.TaskChecklistDeleteRequest) error
	Checklist(ctx context.Context, teamID, taskID int64) ([]appmodel.TaskChecklistItem, error)
	Subtasks(ctx context.Context, teamID, parentID int64) ([]model.Task, error)
	AddTaskDependency(ctx context.Context, request appmodel.TaskDependencyRequest) error
	DeleteTaskDependency(ctx context.Context, request appmodel.TaskDependencyRequest) error
	TaskDependencies(ctx context.Context, teamID, taskID int64) ([]appmodel.TaskLink, []appmodel.TaskLink, error)
	AddTaskAttachment(ctx context.Context, request appmodel.TaskAttachmentAddRequest) (appmodel.TaskAttachmentInfo, error)
	ListTaskAttachments(ctx context.Context, teamID, taskID int64) ([]appmodel.TaskAttachmentInfo, error)
	GetTaskAttachment(ctx context.Context, teamID, taskID, attachmentID int64) (appmodel.TaskAttachmentFile, error)
	DeleteTaskAttachment(ctx context.Context, request appmodel.TaskAttachmentDeleteRequest) error
	SetTaskWatcher(ctx context.Context, request appmodel.TaskWatchRequest) error
	ListTaskWatchers(ctx context.Context, teamID, taskID int64) ([]appmodel.TaskWatcher, error)
	TaskWatcherIDs(ctx context.Context, teamID, taskID int64) ([]int64, error)
	LinkedActivityTasks(ctx context.Context, teamID int64) (map[int64]appmodel.ActivityTask, error)
}

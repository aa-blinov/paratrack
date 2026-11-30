export interface Activity {
  ID: number
  Name: string
  Color: string
  ProjectID: number
  Archived: boolean
}

export interface Project {
  ID: number
  Slug: string
  Name: string
  Color: string
  Archived: boolean
  Billable: boolean
}

export interface Tag {
  ID: number
  Name: string
}

export interface Session {
  ID: number
  ActivityID: number
  ActivityName: string
  PersonName?: string
  Locked?: boolean
  LockNote?: string
  Color: string
  ProjectID: number
  ProjectName: string
  ProjectColor: string
  ProjectSlug: string
  StartISO: string
  StartInput?: string
  EndInput?: string
  ResumeISO: string
  Clock: string
  StartLocal: string
  EndLocal: string
  Duration: string
  DurationSecs: number
  DurationInput: string
  AccumulatedSeconds: number
  Paused: boolean
  Note: string
  Tags: Tag[]
}

export interface Goal {
  ID: number
  ActivityName: string
  Color: string
  TargetLabel: string
  AchievedLabel: string
  Percent: number
  PeriodRangeLabel: string
  Kind?: string
}

export interface UnbilledItem {
  ProjectID: number
  ProjectName: string
  Slug: string
  Hours: string
  Amount: string
  Since: string
  SinceISO: string
}

export interface OpenTask {
  ID: number
  Title: string
  ProjectID: number
  ProjectName: string
  ActivityID: number
}

export interface DashboardData {
  Workday?: { Started: string; Ended: string }
  OpenTasks?: OpenTask[]
  Mode?: "solo" | "freelance" | "studio" | "studio-core" | "custom"
  SectionsOpen?: number
  SectionsTotal?: number
  SectionsPersonal?: boolean
  Title: string
  Active: string
  User?: { ID: number; Email: string; Name: string } | null
  Team?: { ID: number; Name: string } | null
  UserTeams: Array<{ ID: number; Name: string; Role: string }>
  RequestPath: string
  CSRFToken: string
  Lang: string
  CanManage: boolean
  Mods: Record<string, boolean>
  Widgets: Record<string, boolean>
  ReactApp: boolean
  Activities: Activity[]
  Projects: Project[]
  ActiveSessions: Session[]
  Recent: Session[]
  ActiveCount: number
  RunningCount: number
  PausedCount: number
  TodayTotal: string
  ActiveSumTotal: string
  ActiveUnionTotal: string
  ActiveOverlapTotal: string
  ActiveSumSecs: number
  ActiveUnionSecs: number
  ActiveOverlapSecs: number
  ActiveUnionExact: boolean
  DayNormLabel: string
  MonthTotal?: string
  MonthAmount?: string
  MonthUnpricedNote?: string
  Earned?: string
  /** What issued invoices still owe: the other half of a month's money. */
  Owed?: string
  /** What the rows of the unbilled card add up to, when they share a currency. */
  UnbilledTotal?: string
  TodaySecs: number
  TopToday: string
  Goals: Goal[]
  HasProject: boolean
  HasSession: boolean
  Unbilled: UnbilledItem[]
  DefaultProject: number
}

export interface ProjectListActivity {
  Name: string
  Color: string
  Hidden: boolean
}

export interface ProjectListRow {
  ID: number
  Slug: string
  Name: string
  Color: string
  Archived: boolean
  Activities: number
  TodaySecs: number
  MonthSecs: number
  TodayLabel: string
  MonthLabel: string
  /** Who this project is billed to. Empty when it is not linked to a client. */
  ClientName: string
  /** Hourly rate in the billing currency; managers only, empty when unset. */
  RateLabel: string
  /** What the last 30 days come to at that rate; empty when the project has none. */
  MonthAmount: string
  /** Activities behind the count; a row opens into them. */
  ActivityNames: ProjectListActivity[]
}

export interface ProjectListData {
  Active: string
  Lang: string
  Projects: ProjectListRow[]
  ShowArchived: boolean
  Flash: string
  FlashOK: boolean
  CanManage: boolean
  CanPlan?: boolean
  /** Hours over the last 30 days across the listed projects. */
  MonthTotal: string
  /** Their money at the projects' rates; empty when they bill in several currencies. */
  MonthAmount: string
}

/** Shared currency picker entry. Label is display-ready, e.g. "RUB (₽)". */
export interface CurrencyOption {
  Code: string
  Label: string
}

export interface ClientRow {
  ID: number
  Name: string
  Email: string
  Details: string
  Notes: string
  /** The agreement this client is billed under, printed on the invoice and the act. */
  Contract: string
  Currency: string
  Archived: boolean
  Projects: number
  /** The day of the month this client's period starts, 1 being the calendar month. */
  BillingDay: number
  /** The day it closes on: 31 is the month's last day, an end before the start closes next month. */
  BillingEndDay: number
  TrackedLabel: string
  BilledLabel: string
  UnbilledLabel: string
}

export interface ClientsPageData {
  Title: string
  Active: string
  ClientsReact: true
  Lang: string
  CSRFToken: string
  Flash: string
  FlashOK: boolean
  CanManage: boolean
  ShowArchived: boolean
  Clients: ClientRow[]
  Currencies: CurrencyOption[]
}

export interface ClientDetailClient {
  ID: number
  Name: string
  Email: string
  Details: string
  Notes: string
  /** The agreement this client is billed under, printed on the invoice and the act. */
  Contract: string
  Currency: string
  Archived: boolean
  /** The day of the month this client's period starts, 1 being the calendar month. */
  BillingDay: number
  /** The day it closes on: 31 is the month's last day. */
  BillingEndDay: number
  /** The same rule written out, already localised. */
  BillingPeriod: string
  /** Every money label here is already formatted, or "—" when there is nothing to show. */
  TrackedLabel: string
  BilledLabel: string
  UnbilledLabel: string
  BilledTotal: string
  /** Tags by name. Read by every member; changed by a manager only (CRM-18). */
  Tags: string[]
  /** The companies this client pays through (FIN-36), archived ones included. */
  Entities: ClientEntityRow[]
  /** The hours this client paid for in advance (FIN-20). */
  Packages?: ClientPackageRow[]
}

/** A package of prepaid hours: bought, carried over, drawn by documents, left. */
export interface ClientPackageRow {
  ID: number
  Period: string
  BoughtLabel: string
  CarriedLabel: string
  DrawnLabel: string
  BalanceLabel: string
  AmountLabel: string
  Note: string
  Archived: boolean
  /** True when the work ran past the package: the balance reads with a minus. */
  Over: boolean
  /** The package this one continues, 0 when it stands alone. */
  StartedFrom: number
}

/** One company of a client: its own реквизиты, agreement and invoice series. */
export interface ClientEntityRow {
  ID: number
  Name: string
  Details: string
  Contract: string
  /** Starts this company's invoice numbers; empty keeps the workspace series. */
  NumberPrefix: string
  Archived: boolean
}

export interface ClientDetailProject {
  Slug: string
  Name: string
  Color: string
  Archived: boolean
  TrackedLabel: string
  /** Empty while the project has no ceiling — the row then shows no money. */
  BudgetLabel: string
  SpentLabel: string
  Over: boolean
}

export interface ClientDetailInvoice {
  ID: number
  Number: string
  /** Ready to print, e.g. "2026-10-01 — 2026-10-31". */
  Period: string
  Status: string
  Currency: string
  TotalLabel: string
}

export interface ClientDetailData {
  InvoicesOn: boolean
  Title: string
  Active: string
  ClientDetailReact: true
  Lang: string
  CSRFToken: string
  Flash: string
  FlashOK: boolean
  CanManage: boolean
  Client: ClientDetailClient
  Projects: ClientDetailProject[]
  Invoices: ClientDetailInvoice[]
}

/** Money summary for the project budget. Every label is already formatted. */
export interface ProjectBudget {
  HasBudget: boolean
  BudgetLabel: string
  SpentLabel: string
  UnbilledLabel: string
  /** Empty once the budget is blown — the page shows OverByLabel instead. */
  RemainingLabel: string
  Over: boolean
  OverByLabel: string
  Currency: string
  /** Ceiling formatted for the form without the currency symbol; "" when unset. */
  BudgetInput: string
  HasRate: boolean
  /** Which rule chose the currency — client, project or workspace. */
  CurrencySourceLabel?: string
  /** What the budget will be once the plan ahead is worked; "" without a rate or a plan. */
  ForecastLabel?: string
  /** The plan ahead alone takes the project over its ceiling. */
  ForecastOver?: boolean
  /** That forecast as a share of the ceiling, for the line under the figure. */
  ForecastShare?: number
}

/** Один этап сметы: обещание и то, что окно этапа показало (FIN-21). */
export interface ProjectStageRow {
  ID: number
  Name: string
  Window: string
  EstimateLabel: string
  ActualLabel: string
  LeftLabel: string
  AmountLabel: string
  ActualAmountLabel: string
  Archived: boolean
  Over: boolean
  Progress: number
}

/** Одно пространство на столе бухгалтера: имя и долг в его валюте (FIN-22). */
export interface AccountingRow {
  TeamID: number
  Name: string
  UnpaidLabel: string
  OverdueLabel: string
  UnpaidCount: number
  OverdueCount: number
  Clean: boolean
}

export interface AccountingData {
  Lang: string
  CSRFToken: string
  Rows: AccountingRow[]
  None: boolean
}

export interface ProjectDetailData {
  ReportURL?: string
  Title: string
  Active: string
  ReactApp: boolean
  Lang: string
  Project: Project
  Activities: Activity[]
  Sessions: Session[]
  PlannedLabel: string
  TrackedLabel: string
  People: Array<{ Name: string; Planned: string; Tracked: string }>
  Weeks: Array<{ Start: string; Label: string; Planned: string; Tracked: string; Deviation: string; Off: boolean; Current: boolean }>
  WeeklyNormLabel: string
  WeeklyNormInput: string
  /** The estimate broken into stages; StagesOn gates the block on invoicing. */
  Stages?: ProjectStageRow[]
  StagesOn?: boolean
  StagesAmountLabel?: string
  StagesHoursLabel?: string
  RemainingLabel: string
  RemainingOver: boolean
  LeadLabel: string
  LeadInput: string
  DeadlineInput: string
  DeadlineLabel: string
  DeadlineNote: string
  DeadlineOverdue: boolean
  MemberOptions: Array<{ ID: number; Name: string }>
  Total: string
  MonthTotal: string
  Archived: boolean
  EstimateLabel: string
  EstimateInput: string
  EstimatePercent: number
  RateInput: string
  RateLabel: string
  Currency: string
  TeamCurrency: string
  Currencies: Array<{ Code: string; Label: string }>
  Flash: string
  FlashOK: boolean
  CSRFToken: string
  CanManage: boolean
  CanPlan?: boolean
  Unbilled: UnbilledItem[]
  /** ID is 0 when the project belongs to nobody. Optional so a payload
      without the client block still renders the page. */
  Client?: { ID: number; Name: string } | null
  /** Empty for members, who never pick a client. */
  ClientOptions?: Array<{ ID: number; Name: string }>
  Budget?: ProjectBudget
}

export interface ProjectCreateData {
  Mods?: Record<string, boolean> | null
  Title: string
  Active: string
  ReactApp: boolean
  NewProject: boolean
  Lang: string
  CSRFToken: string
  Currencies: Array<{ Code: string; Label: string }>
  TeamCurrency: string
  /** The first palette colour this team is not already wearing. */
  SuggestedColor: string
  MemberOptions: Array<{ ID: number; Name: string }>
  ClientOptions?: Array<{ ID: number; Name: string }>
  CanManage?: boolean
  CanPlan?: boolean
}

export interface GoalView {
  ID: number
  ActivityName: string
  Color: string
  Period: string
  Kind?: string
  TargetMinutes: number
  TargetLabel: string
  AchievedMinutes: number
  AchievedLabel: string
  Percent: number
  PeriodStartLabel: string
  PeriodEndLabel: string
  PeriodRangeLabel: string
}

export interface GoalsData {
  Title: string
  Active: string
  ReactApp: boolean
  GoalsReact: boolean
  Lang: string
  CSRFToken: string
  CanManage: boolean
  CanPlan?: boolean
  Activities: Activity[]
  Goals: GoalView[]
}

export interface CRMData {
  Title: string
  Active: string
  ReactApp: boolean
  CRMReact: boolean
  Lang: string
  CSRFToken: string
  CanManage: boolean
}

export interface CalendarData {
  Title: string
  Active: string
  ReactApp: boolean
  CalendarReact: boolean
  Lang: string
  CSRFToken: string
  CanManage: boolean
  Zone: string
  Today: string
  NowLocal: string
  WeekStartsSunday: boolean
  /** The providers this member has connected in the workspace (CRM-19). */
  SyncProviders: string[]
  UserID: number
}

export interface CalendarSyncProvider {
  /** google or microsoft: the key the routes use. */
  Key: string
  Enabled: boolean
  Connected: boolean
  LastSyncedAt: string
  /** A code the page translates (token_rejected, unreachable, internal), or the provider and its status. */
  LastError: string
}

export interface CalendarSyncData {
  Title: string
  Active: string
  ReactApp: boolean
  CalendarSyncReact: boolean
  Lang: string
  CSRFToken: string
  CanManage: boolean
  Providers: CalendarSyncProvider[]
  Flash: string
  FlashOK: boolean
}

export interface TagView {
  ID: number
  Name: string
  SessionCount: number
  Lang: string
}

export interface TagsData {
  Title: string
  Active: string
  ReactApp: boolean
  ReactTags: boolean
  Lang: string
  CSRFToken: string
  CanManage: boolean
  CanPlan?: boolean
  Tags: TagView[]
  AllTagNames: string[]
}

export interface GraphData {
  Title: string
  Active: string
  ReactApp: boolean
  GraphReact: boolean
  Lang: string
  Period: { Label: string; Start: string; End: string }
  PeriodStartInput: string
  PeriodEndInput: string
  Chart: { hasData: boolean; hours: string[]; series: Array<{ name: string; color: string; data: number[]; total: number }>; totalLabel: string; legend: Array<{ name: string; color: string }> }
  ChartJSON: string
  ProjectFilter: string
  ProjectName: string
  TagFilter: string
  PersonFilter: number
  PersonName: string
  RunningCount: number
  RunningTotal: string
}

export interface TimesheetCell {
  Index: number
  ISO: string
  Secs: number
  Min: number
  Total: string
  IsToday: boolean
  /** Running timer's part of Secs; Min is the stopped time only. */
  Live?: number
}

export interface TimesheetRow {
  ProjectID: number
  ActivityID: number
  ActivityName: string
  Color: string
  Cells: TimesheetCell[]
  RowTotal: number
  RowTotalLabel: string
}

export interface TimesheetDay {
  Index: number
  Label: string
  Date: string
  ISO: string
  Secs: number
  Min: number
  Total: string
  IsToday: boolean
}

// The week's approval as the timesheet shows it. Dates are the week's first
// and last day in the viewer's location, as YYYY-MM-DD.
export interface TimesheetApproval {
  Approved: boolean
  Finished: boolean
  ApprovedOn: string
  CanManage: boolean
  StartISO: string
  EndISO: string
}

// TimeEditRequest is one request to change a timesheet cell (TIME-19).
export interface TimeEditRequest {
  ID: number
  Person: string
  Activity: string
  Day: string
  Minutes: number
  Hours: string
  Reason: string
  Status: string
  Note: string
  Mine: boolean
}

export interface TimesheetData {
  Approval: TimesheetApproval & { MemberApprovals?: Array<{ UserID: number; UserName: string; ApprovedOn: string }> }
  // Empty when the workspace closes no past days; the server writes the sentence.
  AutoLockNotice?: string
  EditRequests: TimeEditRequest[]
  CanDecide: boolean
  Flash: string
  FlashOK: boolean
  Title: string
  Active: string
  ReactApp: boolean
  TimesheetReact: boolean
  Lang: string
  CSRFToken: string
  Days: TimesheetDay[]
  Rows: TimesheetRow[]
  ProjectNames: Record<string, string>
  ProjectSlugs: Record<string, string>
  DayTotalLabels: string[]
  GrandTotal: number
  GrandTotalLabel: string
  Others: Activity[]
  Added: number[]
  DateISO: string
  PrevWeek: string
  NextWeek: string
  WeekLabel: string
  // Whose sheet is on screen: 0 = the whole workspace (manager view) or the
  // viewer's own (member). People fills the manager's selector (TIME-24).
  Person: number
  People: Array<{ ID: number; Name: string }>
  Holidays?: string[]
  CalendarYears?: number[]
  MonthNorm?: string
  Absences?: Array<{ UserID: number; Name: string; Kind: string; Label: string; From: string; To: string }>
  TeamSummary?: Array<{
    UserID: number
    Name: string
    TrackedLabel: string
    NormLabel: string
    Percent: number
    MissingDays: number
    Approved: boolean
    Status: "approved" | "ok" | "away" | "warn" | "empty"
      AwayLabel?: string
  }>
  // This week's scheduled minutes by project: the row answers "how much of
  // the plan did this time cover". Absent key = no plan for the project.
  PlannedByProject?: Record<string, number>
}

export interface PayrollSummary {
  ID: number
  Number: string
  Status: string
  Total: string
  Hours: string
  Period: string
  Members: string
  DuplicateOf: string
}

export interface PayrollData {
  CanManage: boolean
  Title: string
  Active: string
  ReactApp: boolean
  PayrollReact: boolean
  Lang: string
  CSRFToken: string
  Items: PayrollSummary[]
  Members?: Array<{ ID: number; Name: string; PayKind: string }>
  DefStart: string
  DefEnd: string
  DefNotes: string
  DefUserIDs?: number[]
  DefExcludedWeeks?: string[]
  DefExpect?: string
  Overlap: string
  ClosedMonths?: Array<{ Month: string; Label: string; ClosedOn: string; ClosedBy: string; CanReopen: boolean }>
  UnapprovedWeeks?: Array<{ Date: string; Last: string; Label: string; Count: number; Hours: string; Amount: string }>
  UnapprovedFrom: string
  UnapprovedTo: string
  UnapprovedAsked: boolean
  Flash: string
  FlashOK: boolean
}

export interface PayrollDetailData {
  CanManage: boolean
  Title: string
  Active: string
  ReactApp: boolean
  PayrollReact: boolean
  PayrollDetail: boolean
  Lang: string
  CSRFToken: string
  Run: {
    PaidOn: string
    TodayISO: string
    ID: number
    Number: string
    Status: string
    Notes: string
    PeriodLabel: string
    Lines: Array<{ ID?: number; Adjustment?: boolean; Under?: boolean; Label: string; Hours: string; Rate: string; Amount: string; Days?: Array<{ Day: string; Hours: string }>; Projects?: Array<{ Project: string; Hours: string }> }>
    Total: string
    TotalCents: number
    Hours: string
    WeeksLabel: string
  }
  Members?: Array<{ ID: number; Name: string }>
  RecalcPreview?: PayrollRecalcPreview
  Flash: string
  FlashOK: boolean
}

export interface PayrollRecalcPreview {
  Before: string
  After: string
  Expect: string
  Changed: boolean
  People?: Array<{ UserID: number; Name: string; Before: string; After: string; Delta: string; Changed: boolean; HoursBefore: string; HoursAfter: string; HoursChanged: boolean }>
  NoEarnings?: string[]
  NotInRun?: string[]
}

export interface ScheduleDay {
  Index: number
  Label: string
  Date: string
  ISO: string
  Min: number
  Total: string
  IsToday: boolean
}

export interface ScheduleLine {
  ProjectID: number
  ProjectName: string
  Color: string
  CanEdit: boolean
  Cells: ScheduleDay[]
  TotalMin: number
  Total: string
}

export interface SchedulePerson {
  UserID: number
  UserName: string
  AdminMin: number
  AvailableMin: number
  AvailableLabel: string
  PlannedMin: number
  Total: string
  LoadPct: number
  TrackedLabel: string
  TrackedPct: number
  TrackedMin: number
  AwayLabel?: string
  Lines: ScheduleLine[]
}

export interface ScheduleData {
  Horizon?: Array<{ Week: string; Label: string; Cells: Array<{ UserID: number; Name: string; Percent: number; Planned: string; Available: string; Over: boolean }> | null }>
  ReactApp: boolean
  ScheduleReact: boolean
  Lang: string
  CSRFToken: string
  CanManage: boolean
  CanInvite?: boolean
  WeekLabel: string
  PrevWeek: string
  NextWeek: string
  ThisWeek: string
  Days: ScheduleDay[]
  People: SchedulePerson[]
  Projects: Project[]
  EditableProjects: Project[]
  GrandTotal: string
  GrandMin: number
  CopyFrom: boolean
  WeekEmpty: boolean
  DurationFormat: string
}

export interface InvoiceSummary {
  ID: number
  Number: string
  Client: string
  Status: string
  Total: string
  Hours: string
  Period: string
  Due: string
  Overdue: boolean
  Issued: string
  IssuedLabel: string
  Partial: string
  /** What this document still owes, in cents, and in which currency (FIN-08). */
  OutstandingCents: number
  Currency: string
}

export interface InvoiceProjectOption {
  ID: number
  Name: string
  Rate: string
  ClientName: string
  ClientDetails: string
  ClientEmail: string
  /** The agreement on the client's card, copied into the draft. */
  Contract?: string
  /** The companies of this client's card (FIN-36), offered as the document's buyer. */
  Entities?: Array<{ ID: number; Name: string; Details: string; Contract: string }>
  Selected: boolean
  Eligible: boolean
  HasClientCard?: boolean
  /** The client's period as two days of the month. */
  BillingDay?: number
  BillingEndDay?: number
  /** The rule written out, for the hint under the dates. */
  BillingLabel?: string
  /** The window that period closed on, as dates the form fills in; empty for the calendar month. */
  PeriodStart?: string
  PeriodEnd?: string
}

export interface InvoicePaymentBatchData {
  ID: number
  Date: string
  Client: string
  Currency: string
  Total: string
  Allocated: string
  Unallocated: string
  UnallocatedCents: number
  Note: string
  Source: string
  Reversed: boolean
  CanAllocate: boolean
  CanReverse: boolean
  Allocations: Array<{ InvoiceID: number; InvoiceNumber: string; Amount: string; Reversed: boolean }>
}

export interface InvoicePaymentInvoiceOption {
  ID: number
  Number: string
  Client: string
  Currency: string
  Outstanding: string
}

export interface InvoicesData {
  CanManage: boolean
  CanRecordPayment: boolean
  TodayISO: string
  PaymentBatches: InvoicePaymentBatchData[]
  PaymentInvoices: InvoicePaymentInvoiceOption[]
  Reconcile?: {
    From: string
    To: string
    Note: string
    Notes?: Array<{ Text: string; InvoiceID: number }>
    Rows: Array<{ Client: string; Worked: string; Billed: string; NotBilled: string; Difference: string; WorkedMoney: string; BilledMoney: string; NotBilledMoney: string; Mismatched: boolean }>
  } | null
  ReactApp: boolean
  InvoicesReact: boolean
  Lang: string
  CSRFToken: string
  Billable: boolean
  Items: InvoiceSummary[]
  Projects: InvoiceProjectOption[]
  Prefill: InvoiceProjectOption
  Unbilled: Array<{ ProjectID: number; ProjectName: string; Slug: string; Hours: string; Amount: string; Since: string; SinceISO: string }>
  Unassigned: Array<{ ID: number; Sessions: number; Name: string; Billed: boolean }>
  DefStart: string
  DefEnd: string
  // What the client still owes, and what has been collected. Grouped by
  // currency on the server; HasOutstanding is false when there is nothing
  // to chase, which is when the total stays hidden.
  Outstanding: string
  Paid: string
  HasOutstanding: boolean
  // The issuer's details are blank: invoices will print only the name (ADM-17).
  RequisitesEmpty: boolean
  RoundMinutes: number
  RoundMode: string
  Flash: string
  FlashOK: boolean
}

export interface InvoiceDetailData {
  CanManage: boolean
  ReactApp: boolean
  InvoiceReact: boolean
  InvoiceDetail: boolean
  InvoiceActReact?: boolean
  Lang: string
  CSRFToken: string
  Inv: {
    ID: number
    Number: string
    ClientName: string
    PeriodLabel: string
    PeriodISO: string
    Status: string
    Notes: string
    Lines: Array<{ ID?: number; Extra?: boolean; Label: string; Detail?: string; Hours: string; Rate: string; Amount: string; Days?: Array<{ Day: string; Hours: string }> }>
    Total: string
    VATIncluded: string
    Hours: string
    /** Prepaid hours this document spent, and what the package has left (FIN-20). */
    PackageDrawnLabel: string
    PackageLeftLabel: string
    PackagePeriod: string
    DriftMessage: string
    PaymentURL: string
    Currency: string
    IssuedLabel: string
    SellerDetails: string
    ClientDetails: string
  HasClientCard?: boolean
    VATNote: string
    /** The agreement the act cites as its basis, when the client's card carried one. */
    Contract?: string
    ClientEmail: string
    Receipt: string
    DueISO: string
    DueLabel: string
    Overdue: boolean
    PaidLabel: string
    RemainingLabel: string
    Remaining: boolean
    PartialPaid: boolean
    VoidReason: string
    TodayISO: string
    Payments: Array<{ Date: string; Amount: string; Note: string; Source: string; ID: number; CanReverse: boolean }>
    /** The act's proof: the sessions behind the hours, filled on /invoices/<id>/act only. */
    Sessions?: Array<{ Day: string; Person: string; Project: string; Activity: string; Hours: string }> | null
    /** False when the invoice leaves the executors' names out, and the column goes (FIN-15). */
    SessionsWithPeople?: boolean
    Logo: string
  }
  Seller: string
  StripeReady: boolean
  MailReady: boolean
  MailtoURL: string
  Flash: string
  FlashOK: boolean
}

export interface StatsData {
  Overview?: {
    /** The week the card describes, e.g. «30 ноя — 6 дек»: the filter may be a month. */
    Span?: string
    DayNorm: string
    Projects: Array<{ Name: string; Plan: string; Fact: string; Over: boolean }>
    People: Array<{ Name: string; Planned: string; Available: string; Tracked: string; Mark: string; Over: boolean }>
  } | null
  TeamWeek?: {
    /** The week the card describes, e.g. «30 ноя — 6 дек». */
    Span?: string
    Norm: string
    Days: Array<{ Label: string; Date: string; Today: boolean }>
    Rows: Array<{ Name: string; Cells: Array<{ Label: string; Below: boolean; Mark: string; Note: string }>; Total: string }>
  } | null
  MarkWeek?: {
    Days: Array<{ Value: string; Label: string; Today: boolean }>
    Marks: Array<{ Day: string; DayLabel: string; Kind: string; KindLabel: string; Note: string }>
  } | null
  Title: string
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  Mods: Record<string, boolean>
  Period: { Start: string; End: string; Label: string }
  PeriodStartInput: string
  PeriodEndInput: string
  Aggregated: Array<{ ActivityName: string; Color: string; Duration: string; Share: number }>
  ByProject: Array<{ ProjectID: number; ProjectName: string; Slug: string; Color: string; Duration: string; Share: number; Amount?: string; Activities: Array<{ ActivityName: string; Color: string; Duration: string; Share: number }> }>
  Projects: Project[]
  ProjectFilter: string
  People: Array<{ ID: number; Name: string; Selected: boolean }>
  PersonFilter: number
  Sessions: Session[]
  Total: string
  AmountTotal?: string
  Unpriced?: number
  UnpricedNote?: string
  SessionCount: number
  RunningCount: number
  RunningTotal: string
  SessionsCut: boolean
  MeID: number
  ShowAllURL: string
  TagFilter: string
  AllTagNames: string[]
  SavedReports: Array<{ ID: number; Name: string; Period: string; ProjectSlug: string; Tag: string; CreatedBy: number }>
  Elsewhere?: Array<{ Label: string; Count: number; Total: string }>
}

export interface ReportsData {
  Active: string
  Lang: string
  ReportsReact: boolean
  Templates: Array<{ ID: string; Name: string; Blurb: string; Icon: string }>
  DefFrom: string
  DefTo: string
  Flash?: string
  FlashOK?: boolean
  CSRFToken: string
  SavedReports: Array<{ ID: number; Name: string; Period: string; ProjectSlug: string; Tag: string; CreatedBy: number }>
  CanManage: boolean
  MeID: number
}

export interface ReportRunData {
  Active: string
  Lang: string
  CSRFToken: string
  ReportRunReact: boolean
  VM: {
    Template: { id: string; name: string; billable: boolean }
    PeriodLabel: string
    From: string
    To: string
    Rows: Array<{ Key: string; Detail: string; Secs: number; Hours: string; PlannedSecs: number; Planned: string; Rate: string; Amount: string; Share: number }>
    Total: string
    TotalAmount: string
    ShowPlan: boolean
    TotalPlan: string
    ProjectID?: number
    ClientID?: number
    Scope?: string
    Projects?: Array<{ ID: number; Name: string }>
    Clients?: Array<{ ID: number; Name: string }>
    ShowUnlinked: boolean
    UnlinkedLabel: string
    UnlinkedPercent: string
  }
}

export interface ExportData {
  Active: string
  Lang: string
  CanManage: boolean
  ReportsEnabled: boolean
  CanReadReports?: boolean
  CanExportWorkspace: boolean
}

export interface IntegrationsData {
  Active: string
  Lang: string
  CSRFToken: string
  IntegrationsReact: boolean
  Items: Array<{ ID: number; Provider: string; Name: string; TaskCount: number; LastSyncError: string }>
  Flash: string
  FlashOK: boolean
}

export interface IntegrationDetailData {
  Active: string
  Lang: string
  CSRFToken: string
  IntegrationReact: boolean
  Integration: { ID: number; Provider: string; Name: string; TaskCount: number; LastSyncError: string }
  Tasks: Array<{ ID: number; Title: string; URL: string; Status: string; ExternalID: string }>
  Flash: string
  FlashOK: boolean
}

export interface MarketplaceData {
  Active: string
  Lang: string
  MarketReact: boolean
  Items: Array<{ ID: string; Name: string; Category: string; Icon: string; Blurb: string; Available: boolean; Connected: boolean; SecretHint: string; TargetHint: string }>
}

export interface TokensData {
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  TokensReact: boolean
  Tokens: Array<{ ID: number; Name: string; Prefix: string; Created: string; Expires: string; Expired: boolean; Team: string; ReadOnly: boolean }>
  JustCreated: string
  Flash: string
  FlashOK: boolean
}

export interface ProfileData {
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  TwoFactorEnabled: boolean
  ProfileReact: boolean
  User: { ID: number; Email: string; Name: string }
  Flash: string
  FlashOK: boolean
  Team?: { ID: number; Name: string; CreatedAt: string }
  Role?: string
  CanLeave?: boolean
  ShowPay?: boolean
  Pay?: Array<{ Run: string; Period: string; Hours: string; Rate: string; Amount: string; Paid: boolean }>
  PayOpen?: string
  PayPaid?: string
}

export interface PreferencesData {
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  PrefsReact: boolean
  Sections: Array<{ Key: string; Icon: string; Label: string; On: boolean }>
  TabOpts: Array<{ Key: string; Icon: string; Label: string; On: boolean }>
  Widgets: Array<{ Key: string; Icon: string; Label: string; On: boolean }>
  P: { Duration: string; WeekStart: string; TZ: string; LongTimerHours?: number | null }
  Zones: string[]
  Projects: Array<{ ID: number; Name: string }>
  DefProj: number
  Flash: string
  FlashOK: boolean
}

export interface NotificationTopic {
  Key: string
  Label: string
  Muted: boolean
}

export interface NotificationsData {
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  NotificationsReact: boolean
  DeviceCount: number
  Topics: NotificationTopic[]
}

export interface TeamSettingsData {
  // The requisites card's switch: the members' names stay off by-person invoice lines (FIN-15).
  HideExecutorNames: boolean
  // VAT rate in percent for new invoices, 0 for none (FIN-16).
  VATRate: number
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  TeamSettingsReact: boolean
  Team: { ID: number; Name: string; CreatedAt: string }
  TimeZone: string
  WeekStart: string
  AutoLockDays: number
  Zones: string[]
  Currency: string
  Currencies: Array<{ Code: string; Label: string }>
  Requisites: string
  VATNote: string
  Billing: { RoundMinutes: number; RoundMode: string; InvoicePrefix: string; Recurring: string; HasLogo: boolean }
  RoundOpts: number[]
  LogoURL: string
  Flash: string
  FlashOK: boolean
  StripeKeySet: boolean
  StripeSecretSet: boolean
  IsOwner?: boolean
}

export interface TeamMembersData {
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  MembersReact: boolean
  User: { ID: number; Email: string; Name: string }
  Members: Array<{ UserID: number; Email: string; Name: string; Role: string }>
  /** Seats as a hosted plan bills them: with hours, and viewers without (ADM-18).
      Absent on a page served by a build that predates the count. */
  Seats?: { WithHours: number; WithoutHours: number }
  Former: Array<{ UserID: number; Email: string; Name: string; LeftAt: string }>
  Pay: Record<string, { Rate: string; Capacity: number; Kind?: "hourly" | "monthly"; Monthly?: string; WorkDays?: string; BillRate?: string; EmployedFrom?: string }>
  IsOwner: boolean
  Flash: string
  FlashOK: boolean
}

export interface TeamInvitesData {
  Active: string
  Lang: string
  CSRFToken: string
  CanManage: boolean
  InvitesReact: boolean
  Invites: Array<{ Token: string; CreatedAt: string; ExpiresAt: string; Used: boolean; Expired: boolean; Live: boolean }>
  Flash: string
  FlashOK: boolean
}

export interface SectionsData {
  Active: string
  Lang: string
  CSRFToken: string
  SectionsReact: boolean
  Welcome: boolean
  Modules: Array<{ Key: string; Icon: string; Label: string; Hint: string; On: boolean; Manage: boolean }>
  Presets: Array<{ Key: string; Title: string; Blurb: string; Icon: string; Active: boolean; Names: string[]; Off: string[]; Hint: string }>
  Flash: string
  FlashOK: boolean
}

export interface WebhooksData {
  Active: string
  Lang: string
  CSRFToken: string
  WebhooksReact: boolean
  Items: Array<{ ID: number; URL: string; Events: string; Active: boolean; Deliveries: Array<{ ID: number; When: string; Event: string; Status: number; OK: boolean; Error: string; RequestBody: string; ResponseBody: string; BodyTruncated: boolean; Test: boolean }> }>
  Flash: string
  FlashOK: boolean
}

export interface AgentActionsData {
  Active: string
  Lang: string
  CSRFToken: string
  AgentActionsReact: boolean
  Items: Array<{ ID: number; Kind: string; Target: string; Reason: string; RequestedBy: string; When: string; CanDecide: boolean; Claimed: boolean }>
  Journal: Array<{ Kind: string; Target: string; Status: string; Error: string; RequestedBy: string; When: string }>
  Flash: string
  FlashOK: boolean
}

export interface AuditData {
  Active: string
  Lang: string
  AuditReact: boolean
  Items: Array<{ Time: string; Action: string; Actor: string; Target: string; Detail: string; IP: string }>
  /** Current filter state, echoed from the address so a shared link reopens the same list. */
  From: string
  To: string
  UserID: number
  Action: string
  People: Array<{ ID: number; Name: string }>
  Actions: string[]
  /** How many rows this view asked for. */
  Window: number
  /** Present when the trail was cut at the window; widens it. */
  MoreURL?: string
  Filtered: boolean
  EmptyFiltered: boolean
}

export interface ImportData {
  Active: string
  Lang: string
  CSRFToken: string
  ImportReact: boolean
  Provider: string
  From: string
  To: string
  Secret: string
  Extra: string
  TZ: string
  Entries: Array<{ ExtID: string; Activity: string; Start: string; End: string; Note: string }>
  Error: string
}

export interface HelpData {
  Active: string
  Lang: string
  HelpReact: boolean
  CanManage: boolean
  Mods: Record<string, boolean>
}

export interface InviteAcceptData {
  Title: string
  Token: string
  Invite: { Used: boolean; Expired: boolean; Live: boolean }
  Team: { ID: number; Name: string; CreatedAt: string }
  User: { ID: number; Email: string; Name: string }
  LoggedIn: boolean
  CSRFToken: string
  Lang: string
  InviteReact: boolean
  AlreadyIn?: boolean
  Flash?: string
  FlashOK?: boolean
}

export interface AuthPageData {
  AuthReact: string
  Title: string
  ErrorMsg: string
  InfoMsg: string
  Email: string
  Name: string
  Next: string
  Token: string
  CSRFToken: string
  Lang: string
  SSO: boolean
  InviteTeam?: string
}

export type ReactPageData = TasksData | TaskDetailData | import("@/access-denied/access-denied-page").AccessDeniedData | DashboardData | ProjectListData | ClientsPageData | ClientDetailData | ProjectDetailData | ProjectCreateData | GoalsData | CRMData | CalendarData | CalendarSyncData | TagsData | GraphData | TimesheetData | PayrollData | PayrollDetailData | ScheduleData | InvoicesData | InvoiceDetailData | StatsData | ReportsData | ReportRunData | ExportData | IntegrationsData | IntegrationDetailData | MarketplaceData | TokensData | ProfileData | PreferencesData | NotificationsData | TeamSettingsData | TeamMembersData | TeamInvitesData | SectionsData | WebhooksData | AgentActionsData | AuditData | AccountingData | ImportData | HelpData | InviteAcceptData | AuthPageData

export interface ReactPageBootstrap {
	data: ReactPageData
	shell: import("@/shell/app-shell").AppShellData
}

export interface TaskActivity {
  ID: number
  Name: string
  Color: string
}

export interface TaskPerson {
  ID: number
  Name: string
}

export interface TaskItem {
  ID: number
  Title: string
  Status: string
  ProjectID: number
  ProjectName: string
  ProjectColor: string
  AssigneeID: number
  AssigneeName: string
  AssigneeGone: boolean
  Due: string
  DueLabel: string
  Overdue: boolean
  EstimateMin: number
  Description: string
  EstimateLabel: string
  TrackedMin: number
  TrackedLabel: string
  Activities: TaskActivity[]
  CanArchive: boolean
  Archived: boolean
  ExternalURL: string
}

export interface TasksData {
  Title: string
  Active: string
  ReactApp: boolean
  Lang: string
  CSRFToken: string
  TasksReact: boolean
  View: string
  ProjectID: number
  Projects: Project[]
  People: TaskPerson[]
  Tasks: TaskItem[]
  ViewerID: number
  CanImport: boolean
  Flash: string
  FlashOK: boolean
  CanReport: boolean
  ReportFrom: string
  ReportTo: string
  ReportNote: string
  ReportRows: TaskReportRow[]
  ReportTotal: string
}

export interface TaskReportRow {
  Title: string
  ProjectName: string
  AssigneeName: string
  AssigneeGone: boolean
  Status: string
  EstimateMin: number
  EstimateLabel: string
  Due: string
  DueLabel: string
  Archived: boolean
  Seconds: number
  TrackedLabel: string
}

export interface TaskDetailData {
  Title: string
  Active: string
  ReactApp: boolean
  Lang: string
  CSRFToken: string
  TaskDetailReact: boolean
  Task: TaskItem
  Projects: Project[]
  People: TaskPerson[]
  Linkable: TaskActivity[]
  Comments: Array<{ ID: number; Author: string; Body: string; When: string }>
  Checklist: Array<{ ID: number; Body: string; Done: boolean }>
  // Subtasks of this task and their rollup line (TASK-09).
  Subtasks: Array<{ ID: number; Title: string; Status: string; Done: boolean; TrackedLabel: string }>
  SubtaskRollup: string
  // Files attached to this task (TASK-13).
  Attachments: Array<{ ID: number; Name: string; Size: string; Author: string; When: string; URL: string }>
  // Dependencies: what this task waits for, what it blocks, the tasks it could wait for, and whether it is blocked (TASK-11).
  WaitsFor: Array<{ ID: number; Title: string; Done: boolean }>
  Blocks: Array<{ ID: number; Title: string; Done: boolean }>
  DependencyOptions: Array<{ ID: number; Title: string; Done: boolean }>
  Blocked: boolean
  ViewerID: number
  // Who follows the task, whether the viewer does, and whether the viewer may add others (TASK-12).
  Watchers: Array<{ UserID: number; Name: string; Role: string; RoleLabel: string }>
  Watching: boolean
  CanManage: boolean
  CanPlan?: boolean
}

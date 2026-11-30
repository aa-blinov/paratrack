// Package app assembles application services around infrastructure adapters.
// Entrypoints create this dependency graph and pass it to their transports.
package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/aa-blinov/paratrack/internal/mail"
	"github.com/aa-blinov/paratrack/internal/reminders"
	"github.com/aa-blinov/paratrack/internal/tasks"
	"github.com/aa-blinov/paratrack/internal/workspacefile"
	"sync"
	"time"

	"github.com/aa-blinov/paratrack/internal/agentactions"
	"github.com/aa-blinov/paratrack/internal/auth"
	"github.com/aa-blinov/paratrack/internal/billing"
	"github.com/aa-blinov/paratrack/internal/calendar"
	"github.com/aa-blinov/paratrack/internal/dashboard"
	"github.com/aa-blinov/paratrack/internal/db"
	"github.com/aa-blinov/paratrack/internal/importing"
	"github.com/aa-blinov/paratrack/internal/importproviders"
	"github.com/aa-blinov/paratrack/internal/integrations"
	"github.com/aa-blinov/paratrack/internal/integrations/providers"
	"github.com/aa-blinov/paratrack/internal/integrationtracking"
	"github.com/aa-blinov/paratrack/internal/invoicedocuments"
	"github.com/aa-blinov/paratrack/internal/invoicing"
	"github.com/aa-blinov/paratrack/internal/mailqueue"
	"github.com/aa-blinov/paratrack/internal/memberadmin"
	"github.com/aa-blinov/paratrack/internal/netclients"
	"github.com/aa-blinov/paratrack/internal/payroll"
	"github.com/aa-blinov/paratrack/internal/payrollops"
	"github.com/aa-blinov/paratrack/internal/preferences"
	"github.com/aa-blinov/paratrack/internal/projectpages"
	savedreports "github.com/aa-blinov/paratrack/internal/reports"
	"github.com/aa-blinov/paratrack/internal/scheduling"
	"github.com/aa-blinov/paratrack/internal/sessiondecorations"
	"github.com/aa-blinov/paratrack/internal/teamops"
	"github.com/aa-blinov/paratrack/internal/teams"
	"github.com/aa-blinov/paratrack/internal/tokenadmin"
	"github.com/aa-blinov/paratrack/internal/trackingops"
)

var ErrNilDatabase = errors.New("application database is nil")

type applicationResources struct {
	webhooks workerShutdown
	push     workerShutdown
	clients  idleHTTPClients
	// shutdownBudget caps the drain wait at close. The server can afford ten
	// seconds; a CLI command is a person at a terminal, so it passes a much
	// smaller budget and drops a straggler delivery instead of hanging the
	// prompt. Zero means the server default.
	shutdownBudget time.Duration
	closeOnce      sync.Once
	closeErr       error
}

type workerShutdown interface {
	Shutdown(context.Context) error
}

func (r *applicationResources) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		budget := r.shutdownBudget
		if budget <= 0 {
			budget = 10 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), budget)
		defer cancel()
		shutdownResults := make(chan error, 2)
		shutdownCount := 0
		if r.webhooks != nil {
			shutdownCount++
			go func() { shutdownResults <- r.webhooks.Shutdown(ctx) }()
		}
		if r.push != nil {
			shutdownCount++
			go func() { shutdownResults <- r.push.Shutdown(ctx) }()
		}
		for range shutdownCount {
			r.closeErr = errors.Join(r.closeErr, <-shutdownResults)
		}
		r.closeErr = errors.Join(r.closeErr, r.clients.Close())
	})
	return r.closeErr
}

// NewServices constructs concrete server workflows from infrastructure
// adapters. The process root maps them to each transport's consumer ports.
// It requires an initialized database adapter.
func NewServices(database *db.DB, config Config) (result *Services, returnErr error) {
	if database == nil {
		return nil, ErrNilDatabase
	}
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	logger := config.Logger
	resources := &applicationResources{}
	defer func() {
		if returnErr != nil {
			returnErr = errors.Join(returnErr, resources.Close())
		}
	}()
	now := config.Now
	shared, err := newSharedWorkflows(database)
	if err != nil {
		return nil, err
	}
	projectService := shared.Projects
	trackingService := shared.Tracking
	taggingService := shared.Tagging
	sessionDecorationBuilder, err := sessiondecorations.New(sessiondecorations.Dependencies{
		Sessions: taggingService, Tags: taggingService, Projects: projectService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct session decoration builder: %w", err)
	}
	goalService := shared.Goals
	searchService := shared.Search
	auditService := shared.Audit
	authService, err := auth.NewService(auth.Dependencies{
		Users: database, Sessions: database, Resets: database,
		Tokens: database, Memberships: database, Security: database,
		RequireEmailVerification: config.RequireEmailVerification,
		PasswordCost:             config.PasswordCost,
		Now:                      now, Audit: auditService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct auth service: %w", err)
	}
	teamService, err := teams.NewService(teams.Dependencies{
		Teams: database, Memberships: database, Invites: database,
		Settings: database, Modules: database, Now: now,
	})
	if err != nil {
		return nil, fmt.Errorf("construct teams service: %w", err)
	}
	tokenAdminBuilder, err := tokenadmin.New(tokenadmin.Dependencies{Tokens: authService, Teams: teamService})
	if err != nil {
		return nil, fmt.Errorf("construct API token management builder: %w", err)
	}
	stripeHTTPClient := netclients.External()
	resources.clients = append(resources.clients, stripeHTTPClient)
	webhookService, pushService, err := newDeliveryServices(database, database, config.WebhookAllowPrivate, logger, now, auditService, resources)
	if err != nil {
		return nil, err
	}
	invoiceService, err := invoicing.NewService(invoicing.Dependencies{
		Reader: database, Projects: database, Writer: database, Authorizer: database, StripeCredentials: database,
		StripeGateway: stripeProtocol{client: stripeHTTPClient},
		StripeAPIKey:  config.StripeAPIKey, StripeWebhookSecret: config.StripeWebhookSecret,
		Audit: auditService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct invoicing service: %w", err)
	}
	invoiceDocuments, err := invoicedocuments.New(invoicedocuments.Dependencies{
		Invoices: invoiceService, Teams: teamService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct invoice document builder: %w", err)
	}
	projectPageBuilder, err := projectpages.New(projectpages.Dependencies{
		Projects: projectService, Teams: teamService, Memberships: teamService, Invoicing: invoiceService,
		Decorations: sessionDecorationBuilder,
	})
	if err != nil {
		return nil, fmt.Errorf("construct project page builder: %w", err)
	}
	reportService, err := savedreports.New(database)
	if err != nil {
		return nil, fmt.Errorf("construct saved reports service: %w", err)
	}
	teamOpsService, err := teamops.New(teamops.Dependencies{
		Mutations: teamService, Workspace: workspaceLifecycle{teams: teamService},
		Sessions: authService, Audit: auditService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct team operations: %w", err)
	}
	payrollService, err := payroll.NewServiceWithClock(database, now, auditService, logger)
	if err != nil {
		return nil, fmt.Errorf("construct payroll service: %w", err)
	}
	memberAdminService, err := memberadmin.New(memberadmin.Dependencies{Members: teamService, Payroll: payrollService, Former: teamService, Planning: database})
	if err != nil {
		return nil, fmt.Errorf("construct member administration service: %w", err)
	}
	schedulingService, err := scheduling.New(scheduling.Dependencies{Store: database, Projects: projectService})
	if err != nil {
		return nil, err
	}
	preferenceService, err := preferences.New(database, projectService)
	if err != nil {
		return nil, fmt.Errorf("construct preferences service: %w", err)
	}
	mailQueueService, err := mailqueue.New(database, now, logger, auditService)
	if err != nil {
		return nil, fmt.Errorf("construct mail queue service: %w", err)
	}
	reminderMailer := mail.Sender(nil)
	if config.SMTP.Host != "" {
		reminderMailer, err = mail.NewSender(config.SMTP, config.Logger)
		if err != nil {
			return nil, fmt.Errorf("construct reminder mail sender: %w", err)
		}
	}
	reminderService, err := reminders.New(reminders.Dependencies{
		Store: database, Planner: schedulingService, Sender: reminderPushNotifications{push: pushService}, Now: now,
		Mailer:    reminderEmail{push: pushService, identities: authService, sender: reminderMailer, publicURL: config.PublicURL},
		Audience:  crmAudience{push: pushService, identities: authService, preferences: preferenceService, queue: mailQueueService, sender: reminderMailer},
		PublicURL: config.PublicURL,
		Logger:    logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct reminder service: %w", err)
	}
	// The recurring invoice schedule (UX-20) rides the same persistence adapter
	// and the same mail queue; it starts when the web process starts the workers.
	if err := invoiceService.StartRecurring(database, recurringInvoicesMail{
		sender: reminderMailer, identities: authService, preferences: preferenceService,
		queue: mailQueueService, managers: database,
	}, now); err != nil {
		return nil, fmt.Errorf("construct recurring invoice schedule: %w", err)
	}
	agentActionService, err := agentactions.New(database)
	if err != nil {
		return nil, fmt.Errorf("construct agent action queue: %w", err)
	}
	providerHTTPClient := netclients.Providers(config.IntegrationAllowPrivate)
	resources.clients = append(resources.clients, providerHTTPClient)
	payrollPaidService, err := payrollops.New(payrollops.Dependencies{
		Payments: payrollService, Audit: auditService,
		Notifications: payrollPushNotifications{push: pushService}, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct payroll payment operations: %w", err)
	}
	importProviderService, err := importproviders.New(providerHTTPClient, config.DefaultTimezone, now)
	if err != nil {
		return nil, fmt.Errorf("construct import providers: %w", err)
	}
	importService, err := importing.New(database, importProviderService, database, auditService, logger)
	if err != nil {
		return nil, fmt.Errorf("construct importing service: %w", err)
	}
	providerClient, err := providers.NewConfigured(providerHTTPClient, providers.Config{
		JiraSite:   config.JiraSite,
		GitLabSite: config.GitLabSite,
	})
	if err != nil {
		return nil, fmt.Errorf("construct integration provider client: %w", err)
	}
	taskService, err := tasks.New(database, providerClient, now)
	if err != nil {
		return nil, err
	}
	workspaceFileService, err := workspacefile.New(database)
	if err != nil {
		return nil, err
	}
	calendarAdapters, calendarClient, err := calendarSyncAdapters(config)
	if err != nil {
		return nil, fmt.Errorf("construct calendar sync adapters: %w", err)
	}
	if calendarClient != nil {
		resources.clients = append(resources.clients, calendarClient)
	}
	calendarSyncService, err := calendar.NewSync(calendar.SyncDependencies{
		Store: database, Adapters: calendarAdapters, Now: now, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct calendar sync: %w", err)
	}
	integrationService, err := integrations.New(integrations.Dependencies{
		Manager: database, Catalog: database, Tasks: database, SyncStarter: database,
		Audit: auditService, Logger: logger,
	}, providerClient)
	if err != nil {
		return nil, fmt.Errorf("construct integrations service: %w", err)
	}
	reportBuilder, err := savedreports.NewBuilder(savedreports.BuilderDependencies{
		Sessions: trackingService, Teams: teamService,
		Projects: projectService, Users: authService, Tags: taggingService, Decorations: sessionDecorationBuilder,
		Tasks: taskService,
	})
	if err != nil {
		return nil, fmt.Errorf("construct report builder: %w", err)
	}
	trackingOpsService, err := trackingops.New(trackingops.Dependencies{
		Sessions: trackingService, Activities: trackingService, Resolver: trackingService,
		Projects: projectService, ClosedSessions: trackingService, Goals: goalService,
		Audit:         auditService,
		Notifications: trackingPushNotifications{push: pushService}, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct tracking operations: %w", err)
	}
	integrationTaskTracking, err := integrationtracking.New(integrationtracking.Dependencies{
		Tasks: integrationService, Timers: trackingOpsService,
	})
	if err != nil {
		return nil, fmt.Errorf("construct imported task tracking: %w", err)
	}
	billingService, err := billing.New(billing.Dependencies{
		Payments: stripeInvoiceProcessor{service: invoiceService}, ManualPayments: invoiceService,
		Audit: auditService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct billing service: %w", err)
	}
	dashboardBuilder, err := dashboard.NewBuilder(dashboard.Dependencies{
		Goals: goalService, Tracking: trackingService,
		Projects: projectService, Decorations: sessionDecorationBuilder, Invoices: invoiceService, Logger: logger,
	})
	if err != nil {
		return nil, fmt.Errorf("construct dashboard builder: %w", err)
	}
	return &Services{
		Idempotency:             database,
		Billing:                 billingService,
		Auth:                    authService,
		TokenAdmin:              tokenAdminBuilder,
		AuditLog:                auditService,
		Teams:                   teamService,
		TeamOps:                 teamOpsService,
		Tracking:                trackingService,
		TrackingOps:             trackingOpsService,
		IntegrationTaskTracking: integrationTaskTracking,
		Imports:                 importService,
		Integrations:            integrationService,
		Invoicing:               invoiceService,
		InvoiceDocuments:        invoiceDocuments,
		Payroll:                 payrollService,
		PayrollPaid:             payrollPaidService,
		Preferences:             preferenceService,
		Scheduling:              schedulingService,
		Reminders:               reminderService,
		Tasks:                   taskService,
		WorkspaceFile:           workspaceFileService,
		Projects:                projectService,
		Clients:                 shared.Clients,
		ProjectPages:            projectPageBuilder,
		Reports:                 reportService,
		ReportBuilder:           reportBuilder,
		Dashboard:               dashboardBuilder,
		SessionDecorations:      sessionDecorationBuilder,
		MemberAdmin:             memberAdminService,
		Push:                    pushService,
		Tagging:                 taggingService,
		Search:                  searchService,
		Goals:                   goalService,
		CRM:                     shared.CRM,
		Calendar:                shared.Calendar,
		CalendarSync:            calendarSyncService,
		Webhooks:                webhookService,
		MailQueue:               mailQueueService,
		AgentActions:            agentActionService,
		Resources:               resources,
	}, nil
}

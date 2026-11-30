package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

// handleProjectStageCreate adds one stage to a project's estimate.
func (s *Server) handleProjectStageCreate(w http.ResponseWriter, r *http.Request) {
	project, slug, ok := s.stageProject(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18nText(r, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	seconds, hoursErr := parsePackageHours(r.FormValue("hours"))
	if hoursErr != nil && strings.TrimSpace(r.FormValue("hours")) != "" {
		s.redirectProjectFlash(w, r, slug, false, i18nText(r, "stages.badInput"))
		return
	}
	amount := 0
	if raw := strings.TrimSpace(r.FormValue("amount")); raw != "" {
		parsed, parseErr := money.ParseCents(strings.NewReplacer(" ", "", "\u00a0", "", ",", ".").Replace(raw))
		if parseErr != nil {
			s.redirectProjectFlash(w, r, slug, false, i18nText(r, "stages.badInput"))
			return
		}
		amount = parsed
	}
	_, err := s.services.Projects.Commands.CreateStage(r.Context(), appmodel.ProjectStageCreateRequest{
		TeamID: teamID(r), ProjectID: project.ID, CallerID: authenticatedUserID(r),
		Name: r.FormValue("name"), Seconds: seconds, AmountCents: amount,
		StartsOn: r.FormValue("starts_on"), EndsOn: r.FormValue("ends_on"),
	})
	if err != nil {
		s.redirectProjectFlash(w, r, slug, false, stageFlashError(err, resolveLang(r)))
		return
	}
	s.redirectProjectFlash(w, r, slug, true, i18nText(r, "stages.created"))
}

// handleProjectStageDelete removes a stage from an estimate. Nothing outside the
// workspace has seen it, so it goes rather than being archived.
func (s *Server) handleProjectStageDelete(w http.ResponseWriter, r *http.Request) {
	project, slug, ok := s.stageProject(w, r)
	if !ok {
		return
	}
	stageID, ok := stageIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.services.Projects.Commands.DeleteStage(r.Context(), appmodel.ProjectStageDeleteRequest{
		TeamID: teamID(r), ProjectID: project.ID, StageID: stageID, CallerID: authenticatedUserID(r),
	})
	s.respondStageWrite(w, r, slug, err, "stages.deleted")
}

// handleProjectStageArchive closes a finished stage, or reopens it.
func (s *Server) handleProjectStageArchive(w http.ResponseWriter, r *http.Request) {
	project, slug, ok := s.stageProject(w, r)
	if !ok {
		return
	}
	stageID, ok := stageIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.services.Projects.Commands.SetStageArchived(r.Context(), appmodel.ProjectStageArchiveRequest{
		TeamID: teamID(r), ProjectID: project.ID, StageID: stageID,
		CallerID: authenticatedUserID(r), Archived: r.PathValue("action") == "archive",
	})
	s.respondStageWrite(w, r, slug, err, "stages.archived")
}

// handleProjectStageInvoice drafts the document that bills one stage: the same
// window the stage covers, the same project, so the act for the stage is the act
// of its invoice.
func (s *Server) handleProjectStageInvoice(w http.ResponseWriter, r *http.Request) {
	project, slug, ok := s.stageProject(w, r)
	if !ok {
		return
	}
	stageID, ok := stageIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	card, err := s.services.Clients.ForProject(r.Context(), appmodel.ProjectScopeQuery{TeamID: teamID(r), ProjectID: project.ID})
	if err != nil || card.ID == 0 {
		s.redirectProjectFlash(w, r, slug, false, i18nText(r, "stages.noClient"))
		return
	}
	stages, err := s.services.Projects.Commands.Stages(r.Context(), appmodel.ProjectStageListQuery{TeamID: teamID(r), ProjectID: project.ID})
	if err != nil {
		s.writeInternalError(w, err)
		return
	}
	var stage model.ProjectStage
	for _, candidate := range stages {
		if candidate.ID == stageID {
			stage = candidate
		}
	}
	if stage.ID == 0 {
		http.NotFound(w, r)
		return
	}
	// EndsOn is inclusive in the stage and exclusive on an invoice, so the
	// document covers the stage's last day too.
	end, err := time.Parse("2006-01-02", stage.EndsOn)
	if err != nil {
		s.redirectProjectFlash(w, r, slug, false, i18nText(r, "stages.badInput"))
		return
	}
	created, err := s.services.Invoicing.Drafts.CreateDraftWithOverlapCheck(operationContext(r), appmodel.InvoiceDraftRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), Client: card.Name,
		Start: mustDay(stage.StartsOn), End: end.AddDate(0, 0, 1),
		Options: appmodel.InvoiceOptions{ProjectID: project.ID, RememberClient: true},
		// A stage is billed when it is delivered, so the draft is made and the
		// invoice page itself tells what is still unapproved in the window.
		ConfirmUnapproved: true,
	})
	var billed *model.AlreadyBilledInPeriodError
	switch {
	case errors.As(err, &billed):
		s.redirectProjectFlash(w, r, slug, false, i18nText(r, "stages.alreadyBilled"))
		return
	case errors.Is(err, appmodel.ErrNoBillableTime):
		s.redirectProjectFlash(w, r, slug, false, i18nText(r, "stages.nothingToBill"))
		return
	case err != nil:
		s.redirectProjectFlash(w, r, slug, false, stageFlashError(err, resolveLang(r)))
		return
	}
	http.Redirect(w, r, "/invoices/"+strconv.FormatInt(created.Invoice.ID, 10)+"?flash="+encodeFlash(true, i18nText(r, "stages.invoiced")), http.StatusSeeOther)
}

// stageProject resolves the project a stage route writes to, or writes the
// lookup error and reports that the handler is done.
func (s *Server) stageProject(w http.ResponseWriter, r *http.Request) (model.Project, string, bool) {
	slug := strings.TrimPrefix(r.URL.Path, "/projects/")
	if i := strings.IndexByte(slug, '/'); i >= 0 {
		slug = slug[:i]
	}
	project, err := s.services.Projects.Queries.GetBySlug(r.Context(), appmodel.ProjectSlugQuery{TeamID: teamID(r), Slug: slug})
	if err != nil {
		s.writeProjectLookupError(w, r, err)
		return model.Project{}, slug, false
	}
	return project, slug, true
}

func (s *Server) respondStageWrite(w http.ResponseWriter, r *http.Request, slug string, err error, ok string) {
	if err != nil {
		s.redirectProjectFlash(w, r, slug, false, stageFlashError(err, resolveLang(r)))
		return
	}
	s.redirectProjectFlash(w, r, slug, true, i18nText(r, ok))
}

func (s *Server) redirectProjectFlash(w http.ResponseWriter, r *http.Request, slug string, ok bool, message string) {
	http.Redirect(w, r, "/projects/"+slug+"?flash="+encodeFlash(ok, message), http.StatusSeeOther)
}

// stageFlashError turns the refusals a stage write can meet into words.
func stageFlashError(err error, lang i18n.Lang) string {
	switch {
	case errors.Is(err, model.ErrInvalidStage):
		return i18n.T(lang, "stages.badInput")
	case errors.Is(err, model.ErrForbidden):
		return i18n.T(lang, "err.forbidden")
	case errors.Is(err, model.ErrNotFound):
		return i18n.T(lang, "stages.notFound")
	}
	return i18n.T(lang, "err.internal")
}

// stageIDFromPath reads the stage of a /projects/{slug}/stages/{stage} path.
func stageIDFromPath(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("stage"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// mustDay reads a day the workspace itself wrote; a value that cannot be read
// comes back as the zero time, which the invoice refuses rather than guesses.
func mustDay(value string) time.Time {
	day, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}
	}
	return day
}

// projectStageRows builds the page's table out of the store's stages, priced at
// the project's own rate: the same rate the invoice for that window will use.
func projectStageRows(lang i18n.Lang, project model.Project, stages []model.ProjectStage, currency string, includeMoney bool) []projectStageRow {
	rate := 0
	if project.BillableRateCents != nil {
		rate = *project.BillableRateCents
	}
	// A project without a currency of its own is priced in the workspace's.
	if strings.TrimSpace(currency) == "" {
		currency = "RUB"
	}
	rows := make([]projectStageRow, 0, len(stages))
	for _, stage := range stages {
		row := projectStageRow{
			ID: stage.ID, Name: stage.Name, Window: dayRangeLabel(lang, stage.StartsOn, stage.EndsOn),
			EstimateLabel: packageHoursLabel(lang, stage.Seconds),
			ActualLabel:   packageHoursLabel(lang, stage.ActualSeconds),
			LeftLabel:     packageHoursLabel(lang, stage.Left()),
			Archived:      stage.Archived, Over: stage.Over(), Progress: stageProgress(stage),
		}
		if includeMoney && stage.AmountCents > 0 {
			row.AmountLabel = moneyL(lang, stage.AmountCents, currency)
		}
		if includeMoney && rate > 0 && stage.ActualSeconds > 0 {
			if priced, err := money.PriceCents(stage.ActualSeconds, rate); err == nil {
				row.ActualAmountLabel = moneyL(lang, priced, currency)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// dayRangeLabel writes a window the way the app writes every other period: the
// days as the reader reads them, and the stored form when it cannot be read.
func dayRangeLabel(lang i18n.Lang, from, to string) string {
	first, firstErr := time.Parse("2006-01-02", from)
	last, lastErr := time.Parse("2006-01-02", to)
	if firstErr != nil || lastErr != nil {
		return from + " — " + to
	}
	return periodSpan(lang, fmtDate(lang, first), fmtDate(lang, last))
}

// stageProgress is how much of the estimate the work used, for the bar the page
// draws. A stage past its estimate keeps a full bar and is marked as over.
func stageProgress(stage model.ProjectStage) int {
	if stage.Seconds <= 0 {
		return 0
	}
	percent := stage.ActualSeconds * 100 / stage.Seconds
	return min(max(percent, 0), 100)
}

// projectStageRow is one stage as the project page lists it.
type projectStageRow struct {
	ID                int64
	Name              string
	Window            string
	EstimateLabel     string
	ActualLabel       string
	LeftLabel         string
	AmountLabel       string
	ActualAmountLabel string
	Archived          bool
	Over              bool
	Progress          int
}

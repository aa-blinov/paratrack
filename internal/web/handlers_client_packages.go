package web

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
	"github.com/aa-blinov/paratrack/internal/money"
)

// handleClientPackageCreate opens a package of prepaid hours on a client's card
// : the hours the client paid for, what they paid, and the period the
// package covers. Everything is validated in hours and cents here, so a typo
// with a comma cannot become a different number of hours.
func (s *Server) handleClientPackageCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := clientIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18nText(r, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	seconds, hoursErr := parsePackageHours(r.FormValue("hours"))
	// The amount is typed the way the rest of the app is: a comma or a point
	// for the kopeks, thin spaces through the thousands.
	amount, amountErr := money.ParseCents(strings.NewReplacer(" ", "", "\u00a0", "", ",", ".").Replace(strings.TrimSpace(r.FormValue("amount"))))
	if hoursErr != nil || amountErr != nil {
		s.redirectClientFlash(w, r, id, i18nText(r, "clients.packageInvalid"))
		return
	}
	carry, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue("carry_from")), 10, 64)
	_, err := s.services.Clients.CreatePackage(r.Context(), appmodel.HourPackageCreateRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: id,
		Seconds: seconds, AmountCents: amount, Currency: strings.TrimSpace(r.FormValue("currency")),
		StartsOn: r.FormValue("starts_on"), EndsOn: r.FormValue("ends_on"), CarryFrom: carry,
		Note: r.FormValue("note"),
	})
	s.respondPackageWrite(w, r, id, err, "clients.packageCreated")
}

// handleClientPackageDelete removes a package nobody drew from yet.
func (s *Server) handleClientPackageDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := clientIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	packageID, ok := packageIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.services.Clients.DeletePackage(r.Context(), appmodel.HourPackageDeleteRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: id, PackageID: packageID,
	})
	s.respondPackageWrite(w, r, id, err, "clients.packageDeleted")
}

// handleClientPackageArchive closes a package the work has drawn from, or
// reopens it. A closed package takes no hours from new documents.
func (s *Server) handleClientPackageArchive(w http.ResponseWriter, r *http.Request) {
	id, ok := clientIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	packageID, ok := packageIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	archive := r.PathValue("action") == "archive"
	err := s.services.Clients.SetPackageArchived(r.Context(), appmodel.HourPackageArchiveRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: id, PackageID: packageID, Archived: archive,
	})
	s.respondPackageWrite(w, r, id, err, "clients.packageArchived")
}

// respondPackageWrite answers a package write the way the card answers its other
// forms: a redirect with a flash, and a sentence that says what happened.
func (s *Server) respondPackageWrite(w http.ResponseWriter, r *http.Request, clientID int64, err error, ok string) {
	if err != nil {
		s.redirectClientFlash(w, r, clientID, packageFlashError(err, resolveLang(r)))
		return
	}
	s.redirectClientFlash(w, r, clientID, i18nText(r, ok))
}

// packageFlashError turns the refusals a package write can meet into words. A
// package with draws is the one an accountant meets: it is closed, not deleted,
// because the client already holds the document that spent it.
func packageFlashError(err error, lang i18n.Lang) string {
	switch {
	case errors.Is(err, model.ErrPackageHasDraws):
		return i18n.T(lang, "clients.packageHasDraws")
	case errors.Is(err, model.ErrInvalidHourPackage):
		return i18n.T(lang, "clients.packageInvalid")
	case errors.Is(err, model.ErrPackageSource):
		return i18n.T(lang, "clients.packageSource")
	}
	return i18n.T(lang, "err.internal")
}

// parsePackageHours reads the hours of a package as a person types them: "40",
// "40,5" and "40.5" are one number, and the result is seconds.
func parsePackageHours(raw string) (int, error) {
	value := strings.ReplaceAll(strings.TrimSpace(raw), ",", ".")
	value = strings.ReplaceAll(value, " ", "")
	if value == "" {
		return 0, model.ErrInvalidHourPackage
	}
	hours, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(hours) || math.IsInf(hours, 0) {
		return 0, model.ErrInvalidHourPackage
	}
	seconds := int(math.Round(hours * 3600))
	if seconds <= 0 || seconds > model.HourPackageMaxSeconds {
		return 0, model.ErrInvalidHourPackage
	}
	return seconds, nil
}

// packageIDFromPath reads the package of a /clients/{id}/packages/{package}
// path.
func packageIDFromPath(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("package"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// clientPackageRow is one package as the card lists it: what was bought, what
// came over from the previous one, what the documents drew, and what is left.
type clientPackageRow struct {
	ID           int64
	Period       string
	BoughtLabel  string
	CarriedLabel string
	DrawnLabel   string
	BalanceLabel string
	AmountLabel  string
	Note         string
	Archived     bool
	Over         bool
	// StartedFrom is the package this one continues, 0 when it stands alone.
	StartedFrom int64
}

// packageRows builds the card's list out of the store's packages.
func packageRows(lang i18n.Lang, packages []model.HourPackage) []clientPackageRow {
	rows := make([]clientPackageRow, 0, len(packages))
	for _, pkg := range packages {
		row := clientPackageRow{
			ID: pkg.ID, Period: dayRangeLabel(lang, pkg.StartsOn, pkg.EndsOn),
			BoughtLabel:  packageHoursLabel(lang, pkg.Seconds),
			CarriedLabel: packageHoursLabel(lang, pkg.CarriedSeconds),
			DrawnLabel:   packageHoursLabel(lang, pkg.DrawnSeconds),
			BalanceLabel: packageHoursLabel(lang, pkg.Balance()),
			AmountLabel:  moneyL(lang, pkg.AmountCents, pkg.Currency),
			Note:         pkg.Note, Archived: pkg.Archived, Over: pkg.Over(),
			StartedFrom: pkg.SourcePackageID,
		}
		rows = append(rows, row)
	}
	return rows
}

// packageHoursLabel writes seconds as the app writes hours everywhere else. A
// package the work ran past reads with a minus, not as a zero remainder.
func packageHoursLabel(lang i18n.Lang, seconds int) string {
	if seconds < 0 {
		return "−" + fmtDurL(lang, -seconds)
	}
	return fmtDurL(lang, seconds)
}

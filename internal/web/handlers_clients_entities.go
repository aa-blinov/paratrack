package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/i18n"
	"github.com/aa-blinov/paratrack/internal/model"
)

// handleClientEntityCreate files a company under a client card: its own
// реквизиты, its own agreement and the prefix its invoices get.
func (s *Server) handleClientEntityCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := clientIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18nText(r, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	_, err := s.services.Clients.CreateEntity(r.Context(), appmodel.ClientEntityCreateRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: id,
		Name: r.FormValue("name"), Details: r.FormValue("details"),
		Contract: r.FormValue("contract"), NumberPrefix: r.FormValue("number_prefix"),
	})
	s.respondEntityWrite(w, r, id, err, "clients.entityCreated")
}

// handleClientEntityUpdate rewrites one company's fields.
func (s *Server) handleClientEntityUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := clientIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	entityID, ok := entityIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18nText(r, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	_, err := s.services.Clients.UpdateEntity(r.Context(), appmodel.ClientEntityUpdateRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: id, EntityID: entityID,
		Name: r.FormValue("name"), Details: r.FormValue("details"),
		Contract: r.FormValue("contract"), NumberPrefix: r.FormValue("number_prefix"),
	})
	s.respondEntityWrite(w, r, id, err, "clients.entityUpdated")
}

// handleClientEntityArchive closes or reopens a company. Nothing is deleted:
// the invoices it paid keep their own copy of the name and the реквизиты.
func (s *Server) handleClientEntityArchive(w http.ResponseWriter, r *http.Request) {
	id, ok := clientIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	entityID, ok := entityIDFromPath(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, i18nText(r, "err.invalidInput"), http.StatusBadRequest)
		return
	}
	archived := r.PathValue("action") != "restore"
	_, err := s.services.Clients.ArchiveEntity(r.Context(), appmodel.ClientEntityArchiveRequest{
		TeamID: teamID(r), CallerID: authenticatedUserID(r), ClientID: id, EntityID: entityID, Archived: archived,
	})
	flash := "clients.entityArchived"
	if !archived {
		flash = "clients.entityRestored"
	}
	s.respondEntityWrite(w, r, id, err, flash)
}

// respondEntityWrite answers a write the same way every other write on the card
// does: back to the card with a flash that says what happened, or with the
// reason it did not. A company's name is unique inside its card only, so a
// repeated name is the one message this screen adds to the card's own.
func (s *Server) respondEntityWrite(w http.ResponseWriter, r *http.Request, clientID int64, err error, flash string) {
	if err != nil {
		lang := resolveLang(r)
		code := s.clientFlashError(err, lang)
		var field appmodel.FieldError
		switch {
		case errors.As(err, &field) && field.Field == "name":
			code = "clients.entityNameRequired"
		case errors.Is(err, model.ErrAlreadyExists):
			code = "clients.entityDuplicate"
		}
		s.redirectClientFlash(w, r, clientID, encodeFlash(false, code))
		return
	}
	s.redirectClientFlash(w, r, clientID, encodeFlash(true, flash))
}

// entityIDFromPath reads the company id out of the card's address.
func entityIDFromPath(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("entity"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// i18nText is the dictionary entry for the request's language.
func i18nText(r *http.Request, key string) string {
	return i18n.T(resolveLang(r), key)
}

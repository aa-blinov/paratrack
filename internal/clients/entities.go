package clients

import (
	"context"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// Entities lists the companies of one client card.
func (s *Service) Entities(ctx context.Context, query appmodel.ClientEntityListQuery) ([]model.ClientEntity, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return nil, appmodel.ErrInvalidClientTeam
	}
	return s.directory.ListClientEntities(ctx, query)
}

// AllEntities lists the companies of every card in the workspace, which is what
// the invoice form needs: one query for the whole list of choices.
func (s *Service) AllEntities(ctx context.Context, teamID int64) ([]model.ClientEntity, error) {
	if teamID <= 0 {
		return nil, appmodel.ErrInvalidClientTeam
	}
	return s.directory.ListTeamClientEntities(ctx, teamID)
}

// Entity resolves one company inside its card.
func (s *Service) Entity(ctx context.Context, query appmodel.ClientEntityScopeQuery) (model.ClientEntity, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 || query.EntityID <= 0 {
		return model.ClientEntity{}, appmodel.ErrInvalidClientTeam
	}
	return s.directory.GetClientEntity(ctx, query)
}

// CreateEntity files a company under a card. Its реквизиты go through the same
// check as the card's own: a company whose ИНН does not check out is refused
// before the invoice is addressed to it.
func (s *Service) CreateEntity(ctx context.Context, request appmodel.ClientEntityCreateRequest) (model.ClientEntity, error) {
	if request.TeamID <= 0 || request.ClientID <= 0 {
		return model.ClientEntity{}, appmodel.ErrInvalidClientTeam
	}
	request.Details = model.NormalizeDetails(request.Details)
	if bad := model.RequisiteProblems(request.Details); len(bad) > 0 {
		return model.ClientEntity{}, &model.RequisitesError{Client: true, Fields: bad}
	}
	return s.writes.CreateClientEntity(ctx, request)
}

// UpdateEntity rewrites a company's fields. An issued invoice keeps the copy it
// was addressed to, so this changes the next document.
func (s *Service) UpdateEntity(ctx context.Context, request appmodel.ClientEntityUpdateRequest) (model.ClientEntity, error) {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.EntityID <= 0 {
		return model.ClientEntity{}, appmodel.ErrInvalidClientTeam
	}
	request.Details = model.NormalizeDetails(request.Details)
	if bad := model.RequisiteProblems(request.Details); len(bad) > 0 {
		return model.ClientEntity{}, &model.RequisitesError{Client: true, Fields: bad}
	}
	return s.writes.UpdateClientEntity(ctx, request)
}

// ArchiveEntity closes or reopens a company. Nothing is deleted: the invoices
// it was billed under keep their own name and details.
func (s *Service) ArchiveEntity(ctx context.Context, request appmodel.ClientEntityArchiveRequest) (model.ClientEntity, error) {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.EntityID <= 0 {
		return model.ClientEntity{}, appmodel.ErrInvalidClientTeam
	}
	return s.writes.ArchiveClientEntity(ctx, request)
}

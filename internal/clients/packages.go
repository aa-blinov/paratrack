package clients

import (
	"context"
	"strings"
	"time"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// Packages lists the prepaid hours of one client card. Everyone in the
// workspace reads them: the remainder is what the client asks about on the
// phone, and it is not a figure the people who bill keep to themselves.
func (s *Service) Packages(ctx context.Context, query appmodel.HourPackageListQuery) ([]model.HourPackage, error) {
	if query.TeamID <= 0 || query.ClientID <= 0 {
		return nil, appmodel.ErrInvalidClientTeam
	}
	return s.directory.ListClientPackages(ctx, query)
}

// CreatePackage opens a package of hours the client paid for. The permit is the
// manager's, and the workspace checks it inside the transaction that writes the
// row, so this only refuses what cannot be meant: no hours, a period that ends
// before it starts, an amount below zero.
func (s *Service) CreatePackage(ctx context.Context, request appmodel.HourPackageCreateRequest) (model.HourPackage, error) {
	if request.TeamID <= 0 || request.ClientID <= 0 {
		return model.HourPackage{}, appmodel.ErrInvalidClientTeam
	}
	if request.Seconds <= 0 || request.Seconds > model.HourPackageMaxSeconds || request.AmountCents < 0 {
		return model.HourPackage{}, model.ErrInvalidHourPackage
	}
	starts, err := time.Parse("2006-01-02", strings.TrimSpace(request.StartsOn))
	if err != nil {
		return model.HourPackage{}, model.ErrInvalidHourPackage
	}
	ends, err := time.Parse("2006-01-02", strings.TrimSpace(request.EndsOn))
	if err != nil || ends.Before(starts) {
		return model.HourPackage{}, model.ErrInvalidHourPackage
	}
	request.StartsOn = starts.Format("2006-01-02")
	request.EndsOn = ends.Format("2006-01-02")
	if strings.TrimSpace(request.Currency) == "" {
		request.Currency = "RUB"
	}
	return s.writes.CreateClientPackage(ctx, request)
}

// DeletePackage removes a package no document has drawn from. One that a client
// has already been billed against is closed instead: its hours are on a document
// in the client's hands.
func (s *Service) DeletePackage(ctx context.Context, request appmodel.HourPackageDeleteRequest) error {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.PackageID <= 0 {
		return appmodel.ErrInvalidClientTeam
	}
	return s.writes.DeleteClientPackage(ctx, request)
}

// SetPackageArchived closes or reopens a package.
func (s *Service) SetPackageArchived(ctx context.Context, request appmodel.HourPackageArchiveRequest) error {
	if request.TeamID <= 0 || request.ClientID <= 0 || request.PackageID <= 0 {
		return appmodel.ErrInvalidClientTeam
	}
	return s.writes.SetClientPackageArchived(ctx, request)
}

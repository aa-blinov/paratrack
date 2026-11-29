package projects

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aa-blinov/paratrack/internal/appmodel"
	"github.com/aa-blinov/paratrack/internal/model"
)

// Stages lists a project's estimate stages with what each window actually took.
func (s *Service) Stages(ctx context.Context, query appmodel.ProjectStageListQuery) ([]model.ProjectStage, error) {
	if query.TeamID <= 0 || query.ProjectID <= 0 {
		return nil, appmodel.ErrInvalidProjectTeam
	}
	return s.stages.ListProjectStages(ctx, query)
}

// CreateStage adds one stage of an estimate. What cannot be meant is refused
// here; who may write it is checked in the transaction that writes the row.
func (s *Service) CreateStage(ctx context.Context, request appmodel.ProjectStageCreateRequest) (model.ProjectStage, error) {
	if request.TeamID <= 0 || request.ProjectID <= 0 {
		return model.ProjectStage{}, appmodel.ErrInvalidProjectTeam
	}
	request.Name = strings.TrimSpace(request.Name)
	if request.Name == "" || utf8.RuneCountInString(request.Name) > model.ClientTagMaxLength*2 {
		return model.ProjectStage{}, model.ErrInvalidStage
	}
	if request.Seconds < 0 || request.Seconds > model.StageMaxSeconds || request.AmountCents < 0 {
		return model.ProjectStage{}, model.ErrInvalidStage
	}
	starts, err := time.Parse("2006-01-02", strings.TrimSpace(request.StartsOn))
	if err != nil {
		return model.ProjectStage{}, model.ErrInvalidStage
	}
	ends, err := time.Parse("2006-01-02", strings.TrimSpace(request.EndsOn))
	if err != nil || ends.Before(starts) {
		return model.ProjectStage{}, model.ErrInvalidStage
	}
	request.StartsOn = starts.Format("2006-01-02")
	request.EndsOn = ends.Format("2006-01-02")
	return s.stages.CreateProjectStage(ctx, request)
}

// DeleteStage removes a stage from an estimate.
func (s *Service) DeleteStage(ctx context.Context, request appmodel.ProjectStageDeleteRequest) error {
	if request.TeamID <= 0 || request.ProjectID <= 0 || request.StageID <= 0 {
		return appmodel.ErrInvalidProjectTeam
	}
	return s.stages.DeleteProjectStage(ctx, request)
}

// SetStageArchived closes a finished stage or reopens it.
func (s *Service) SetStageArchived(ctx context.Context, request appmodel.ProjectStageArchiveRequest) error {
	if request.TeamID <= 0 || request.ProjectID <= 0 || request.StageID <= 0 {
		return appmodel.ErrInvalidProjectTeam
	}
	return s.stages.SetProjectStageArchived(ctx, request)
}

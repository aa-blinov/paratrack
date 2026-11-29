package appmodel

// ProjectStageListQuery selects the stages of one project (FIN-21).
type ProjectStageListQuery struct {
	TeamID    int64
	ProjectID int64
}

// ProjectStageCreateRequest adds a stage to a project's estimate.
type ProjectStageCreateRequest struct {
	TeamID      int64
	ProjectID   int64
	CallerID    int64
	Name        string
	Seconds     int
	AmountCents int
	Currency    string
	StartsOn    string
	EndsOn      string
}

// ProjectStageDeleteRequest removes a stage from an estimate.
type ProjectStageDeleteRequest struct {
	TeamID    int64
	ProjectID int64
	StageID   int64
	CallerID  int64
}

// ProjectStageArchiveRequest closes a stage the work is done with, or reopens it.
type ProjectStageArchiveRequest struct {
	TeamID    int64
	ProjectID int64
	StageID   int64
	CallerID  int64
	Archived  bool
}

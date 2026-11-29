package appmodel

// AccountantWorkspace is one workspace an accountant serves, as the desk lists
// it: what is still owed, what is past its due day, and how many documents that
// is. Amounts stay in the workspace's own currency: two studios' books
// are never added together.
type AccountantWorkspace struct {
	TeamID   int64
	Slug     string
	Name     string
	Currency string
	// Unpaid and Overdue count issued documents with money still owed; Overdue
	// is the part of them past the due day.
	Unpaid, Overdue           int
	UnpaidCents, OverdueCents int
}

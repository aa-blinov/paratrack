package appmodel

// HourPackageListQuery selects the packages of one client card (FIN-20).
type HourPackageListQuery struct {
	TeamID   int64
	ClientID int64
}

// HourPackageCreateRequest opens a package: hours the client paid for, the
// period they cover, and optionally the package this one continues, whose
// remainder comes over.
type HourPackageCreateRequest struct {
	TeamID      int64
	ClientID    int64
	CallerID    int64
	Seconds     int
	AmountCents int
	Currency    string
	StartsOn    string
	EndsOn      string
	// CarryFrom is the package whose unspent hours this one starts with, 0 for
	// a package that begins empty.
	CarryFrom int64
	Note      string
}

// HourPackageDeleteRequest removes a package nobody drew from yet.
type HourPackageDeleteRequest struct {
	TeamID    int64
	ClientID  int64
	PackageID int64
	CallerID  int64
}

// HourPackageArchiveRequest closes a package that documents have drawn from, or
// reopens it.
type HourPackageArchiveRequest struct {
	TeamID    int64
	ClientID  int64
	PackageID int64
	CallerID  int64
	Archived  bool
}

// InvoicePackageDraw is what an issued invoice took from a package, for the
// document to state it: the hours drawn and what is left after them.
type InvoicePackageDraw struct {
	PackageID   int64
	Seconds     int
	Balance     int
	Hours       int
	Carried     int
	AmountCents int
	Currency    string
	StartsOn    string
	EndsOn      string
}

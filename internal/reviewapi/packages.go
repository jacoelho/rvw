package reviewapi

// PackageGraph is the reply of GET /api/packages: which Go packages of the repository import which, over both
// trees of the snapshot (REQ-PKG-001). Only a complete graph has packages.
type PackageGraph struct {
	State PackagesState `json:"state"`
	// Error says why a failed graph has no packages.
	Error    string          `json:"error,omitzero"`
	Packages []GoPackage     `json:"packages"`
	Imports  []PackageImport `json:"imports"`
	// Start lists the packages to show at first, by index, those at a changed import first (REQ-PKG-005).
	Start []int `json:"start"`
}

// PackagesState is how far the derivation of the package graph got.
type PackagesState string

// PackagesRunning is the only state that changes later. PackagesNone means that no Go package changes.
const (
	PackagesNone     PackagesState = "none"
	PackagesRunning  PackagesState = "running"
	PackagesComplete PackagesState = "complete"
	PackagesFailed   PackagesState = "failed"
)

// PackageChange is how a package or an import differs between the trees; it is empty when it does not.
type PackageChange string

// The package changes. An import is only added or removed.
const (
	PackageAdded   PackageChange = "added"
	PackageRemoved PackageChange = "removed"
	PackageChanged PackageChange = "changed"
)

// GoPackage is a directory with Go files. Files are its changed Go files, tests included, by index in
// Session.Files.
type GoPackage struct {
	Path   string        `json:"path"`
	Dir    string        `json:"dir"`
	Change PackageChange `json:"change,omitzero"`
	Files  []int         `json:"files,omitempty"`
}

// PackageImport says that package From imports package To, both by index in PackageGraph.Packages.
type PackageImport struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	From   int           `json:"from"`
	To     int           `json:"to"`
	Change PackageChange `json:"change,omitzero"`
}

// Package paging holds the transport-agnostic list query (page, limit, sort)
// that handlers parse and repositories apply. Standard library only, so domain
// and use-case packages can carry it.
package paging

const (
	// DefaultLimit is the page size when the client sends none.
	DefaultLimit = 10
	// MaxLimit is the largest page size a client may request.
	MaxLimit = 100
	// MaxSortFields bounds how many sort keys one request may combine.
	MaxSortFields = 3
)

// Sort is one ORDER BY key. Field is the API field name; repositories map it
// to a column through a whitelist, never by interpolating it.
type Sort struct {
	Field string
	Desc  bool
}

// Query is a validated list request. An empty Sort means "repository default".
type Query struct {
	Page  int
	Limit int
	Sort  []Sort
}

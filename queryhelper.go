// Package queryhelper turns the query parameters of a REST list endpoint
// (page, page_size, search, order, plus per-field filters) into a backend-
// agnostic Spec, then applies that Spec to a slice, a GORM table, or any
// custom Backend you write.
//
// Pattern is the same as Django REST Framework's list views: the caller
// declares which fields the resource exposes, the library refuses anything
// else. This is a defense-in-depth posture — callers never pass user input
// directly into a column name.
//
//	import (
//	    qh "github.com/PS-safe/queryhelper"
//	    "github.com/PS-safe/queryhelper/slice"
//	)
//
//	cfg := qh.Config{
//	    SearchableFields: []string{"title", "body"},
//	    FilterableFields: []string{"status", "author_id"},
//	    OrderableFields:  []string{"created_at", "title"},
//	    DefaultPageSize:  20,
//	    MaxPageSize:      100,
//	    DefaultOrder:     []qh.OrderBy{{Field: "created_at", Desc: true}},
//	}
//
//	spec, err := qh.Parse(r.URL.Query(), cfg)
//	page, err := slice.New(items).Apply(ctx, spec, cfg)
package queryhelper

import (
	"context"
	"errors"
)

// OrderBy is one sort directive. Desc=true sorts descending; otherwise ascending.
type OrderBy struct {
	Field string
	Desc  bool
}

// Spec is the parsed, backend-agnostic description of what the client asked
// for. It's the contract every Backend operates on. Spec is intentionally a
// plain struct so callers can build it directly in tests without going
// through HTTP parsing.
type Spec struct {
	// Page is 1-based; Page=1 is the first page. Always >= 1 after parsing.
	Page int

	// PageSize is the number of items per page. Always within
	// [1, Config.MaxPageSize] after parsing.
	PageSize int

	// Search is a free-text query applied across Config.SearchableFields
	// (case-insensitive substring match). Empty means no search filter.
	Search string

	// Filters maps a field name to one or more exact-match values. Multiple
	// values become an IN-style match (any one value matches). Field names
	// here are guaranteed to be in Config.FilterableFields when Spec came
	// from Parse — backends can trust them.
	Filters map[string][]string

	// Order is the list of sort directives in priority order (first wins
	// on ties). Empty means Config.DefaultOrder applies.
	Order []OrderBy
}

// Config declares what a given resource exposes to the outside world.
// Anything not on these allowlists is rejected by Parse, so a malicious
// caller can't inject a column name through the query string.
type Config struct {
	// SearchableFields are columns the ?search= parameter compares against
	// with a case-insensitive substring match. Empty disables ?search.
	SearchableFields []string

	// FilterableFields are columns the client may use as filter keys
	// (e.g. ?status=active). Empty disables per-field filters.
	FilterableFields []string

	// OrderableFields are columns the client may sort by (?order=field
	// or ?order=-field for descending). Empty disables custom ordering.
	OrderableFields []string

	// DefaultPageSize is the page size used when the caller omits
	// ?page_size. Must be > 0; Parse normalises 0 to 20.
	DefaultPageSize int

	// MaxPageSize is the upper bound on ?page_size. Clients asking for
	// more are clamped down to this number (not rejected). 0 means 100.
	MaxPageSize int

	// DefaultOrder is applied when the client doesn't ask for one.
	DefaultOrder []OrderBy
}

// Page is the paginated result every Backend returns. It carries the items
// plus enough metadata that a typical client can render "page 2 of 7".
type Page[T any] struct {
	Items      []T `json:"items"`
	Total      int `json:"total"`
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalPages int `json:"total_pages"`
}

// Backend turns a Spec into a Page of items. Implementations may be a
// pure-Go slice walker, a GORM chain builder, or anything else. Backends
// MUST trust that Spec's field names have already been validated against
// Config — they should not re-check, and they should not accept Spec values
// that didn't come from Parse without doing their own validation first.
type Backend[T any] interface {
	Apply(ctx context.Context, spec Spec, cfg Config) (Page[T], error)
}

var (
	// ErrUnknownField is returned by Parse when a query parameter references
	// a column that isn't in the matching allowlist on Config.
	ErrUnknownField = errors.New("queryhelper: unknown field")

	// ErrInvalidValue is returned by Parse when a parameter value can't be
	// interpreted (e.g. ?page=abc).
	ErrInvalidValue = errors.New("queryhelper: invalid value")
)

const (
	// FallbackDefaultPageSize is used when Config.DefaultPageSize is 0.
	FallbackDefaultPageSize = 20
	// FallbackMaxPageSize is used when Config.MaxPageSize is 0.
	FallbackMaxPageSize = 100
)

// allowed reports whether name is in list. The lookup is O(n) but the lists
// are tiny (typically <10) — a map allocation would cost more than it saves.
func allowed(name string, list []string) bool {
	for _, f := range list {
		if f == name {
			return true
		}
	}
	return false
}

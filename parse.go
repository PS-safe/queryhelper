package queryhelper

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Reserved query parameter names. Anything else in the URL is treated as a
// per-field filter (and validated against Config.FilterableFields).
const (
	paramPage     = "page"
	paramPageSize = "page_size"
	paramSearch   = "search"
	paramOrder    = "order"
)

// Parse builds a Spec from URL query values, validating every field name
// against Config's allowlists. Unknown field names return ErrUnknownField;
// malformed numerics return ErrInvalidValue. The returned Spec is safe for
// a Backend to apply without re-validation.
func Parse(v url.Values, cfg Config) (Spec, error) {
	spec := Spec{
		Page:     1,
		PageSize: defaultedPageSize(cfg),
		Filters:  map[string][]string{},
		Order:    nil,
	}

	if p := v.Get(paramPage); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			return Spec{}, fmt.Errorf("%w: page = %q", ErrInvalidValue, p)
		}
		spec.Page = n
	}

	if ps := v.Get(paramPageSize); ps != "" {
		n, err := strconv.Atoi(ps)
		if err != nil || n < 1 {
			return Spec{}, fmt.Errorf("%w: page_size = %q", ErrInvalidValue, ps)
		}
		max := maxPageSize(cfg)
		if n > max {
			n = max
		}
		spec.PageSize = n
	}

	if s := strings.TrimSpace(v.Get(paramSearch)); s != "" && len(cfg.SearchableFields) > 0 {
		spec.Search = s
	}

	if o := v.Get(paramOrder); o != "" {
		orders, err := parseOrder(o, cfg)
		if err != nil {
			return Spec{}, err
		}
		spec.Order = orders
	}
	if len(spec.Order) == 0 {
		spec.Order = append(spec.Order, cfg.DefaultOrder...)
	}

	// Anything left is a per-field filter. Reject unknown columns.
	for key, vals := range v {
		switch key {
		case paramPage, paramPageSize, paramSearch, paramOrder:
			continue
		}
		if !allowed(key, cfg.FilterableFields) {
			return Spec{}, fmt.Errorf("%w: %q is not filterable", ErrUnknownField, key)
		}
		// Expand a single comma-separated value into multiple values so
		// callers can do either ?status=a&status=b or ?status=a,b.
		var expanded []string
		for _, raw := range vals {
			for _, part := range strings.Split(raw, ",") {
				if p := strings.TrimSpace(part); p != "" {
					expanded = append(expanded, p)
				}
			}
		}
		if len(expanded) > 0 {
			spec.Filters[key] = expanded
		}
	}

	return spec, nil
}

// parseOrder splits ?order=a,-b,c into ordered OrderBy entries. A leading
// "-" flips the direction. Unknown fields raise ErrUnknownField.
func parseOrder(raw string, cfg Config) ([]OrderBy, error) {
	parts := strings.Split(raw, ",")
	out := make([]OrderBy, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		desc := false
		if strings.HasPrefix(p, "-") {
			desc = true
			p = p[1:]
		}
		if !allowed(p, cfg.OrderableFields) {
			return nil, fmt.Errorf("%w: %q is not orderable", ErrUnknownField, p)
		}
		out = append(out, OrderBy{Field: p, Desc: desc})
	}
	return out, nil
}

func defaultedPageSize(cfg Config) int {
	if cfg.DefaultPageSize > 0 {
		return cfg.DefaultPageSize
	}
	return FallbackDefaultPageSize
}

func maxPageSize(cfg Config) int {
	if cfg.MaxPageSize > 0 {
		return cfg.MaxPageSize
	}
	return FallbackMaxPageSize
}

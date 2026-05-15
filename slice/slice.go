// Package slice is an in-process queryhelper.Backend that works on a Go
// slice. Useful for tests, small admin tools, or when "the database" is a
// list of structs in memory.
//
// The caller wires fields to values via a Lookup func; for the common case
// of struct fields named after json tags, NewWithReflection builds one
// automatically.
package slice

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	qh "github.com/PS-safe/queryhelper"
)

// Lookup returns the value of a named field on an item. ok=false means the
// field doesn't exist on this item (caller will then skip filter/sort logic
// for it rather than treat absence as a zero value).
type Lookup[T any] func(item T, field string) (value any, ok bool)

// Backend is a generic in-memory backend. Safe for concurrent reads as long
// as the underlying items slice is not mutated during Apply.
type Backend[T any] struct {
	items  []T
	lookup Lookup[T]
}

// New constructs a Backend with an explicit field lookup. Prefer this in
// production code so the field→value mapping is obvious and reflection-free.
func New[T any](items []T, lookup Lookup[T]) *Backend[T] {
	return &Backend[T]{items: items, lookup: lookup}
}

// NewWithReflection constructs a Backend that resolves fields by struct
// json tag (e.g. `json:"created_at"`), falling back to lowercased struct
// field name. Convenient for prototypes; a Lookup is faster and clearer.
func NewWithReflection[T any](items []T) *Backend[T] {
	return New(items, ReflectLookup[T]())
}

// Apply implements queryhelper.Backend[T].
func (b *Backend[T]) Apply(_ context.Context, spec qh.Spec, cfg qh.Config) (qh.Page[T], error) {
	// 1. Filter
	filtered := make([]T, 0, len(b.items))
	for _, it := range b.items {
		if !b.matchesFilters(it, spec.Filters) {
			continue
		}
		if !b.matchesSearch(it, spec.Search, cfg.SearchableFields) {
			continue
		}
		filtered = append(filtered, it)
	}

	// 2. Order
	if len(spec.Order) > 0 {
		sort.SliceStable(filtered, func(i, j int) bool {
			for _, ord := range spec.Order {
				a, oka := b.lookup(filtered[i], ord.Field)
				bv, okb := b.lookup(filtered[j], ord.Field)
				if !oka || !okb {
					continue
				}
				c := compare(a, bv)
				if c == 0 {
					continue
				}
				if ord.Desc {
					return c > 0
				}
				return c < 0
			}
			return false
		})
	}

	// 3. Paginate
	total := len(filtered)
	start := (spec.Page - 1) * spec.PageSize
	if start > total {
		start = total
	}
	end := start + spec.PageSize
	if end > total {
		end = total
	}
	totalPages := 0
	if spec.PageSize > 0 {
		totalPages = (total + spec.PageSize - 1) / spec.PageSize
	}

	return qh.Page[T]{
		Items:      filtered[start:end],
		Total:      total,
		Page:       spec.Page,
		PageSize:   spec.PageSize,
		TotalPages: totalPages,
	}, nil
}

func (b *Backend[T]) matchesFilters(item T, filters map[string][]string) bool {
	for field, wanted := range filters {
		got, ok := b.lookup(item, field)
		if !ok {
			return false
		}
		gotStr := fmt.Sprint(got)
		hit := false
		for _, w := range wanted {
			if gotStr == w {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

func (b *Backend[T]) matchesSearch(item T, search string, fields []string) bool {
	if search == "" || len(fields) == 0 {
		return true
	}
	needle := strings.ToLower(search)
	for _, f := range fields {
		v, ok := b.lookup(item, f)
		if !ok {
			continue
		}
		if strings.Contains(strings.ToLower(fmt.Sprint(v)), needle) {
			return true
		}
	}
	return false
}

// compare returns -1, 0, or 1 for a typed pair, handling the values an HTTP
// list endpoint actually carries. Unknown types fall through to 0 so they
// don't reorder the slice — the OrderBy is effectively ignored for them.
func compare(a, b any) int {
	switch av := a.(type) {
	case string:
		bv, _ := b.(string)
		return strings.Compare(av, bv)
	case int:
		bv, _ := b.(int)
		switch {
		case av < bv:
			return -1
		case av > bv:
			return 1
		}
	case int64:
		bv, _ := b.(int64)
		switch {
		case av < bv:
			return -1
		case av > bv:
			return 1
		}
	case float64:
		bv, _ := b.(float64)
		switch {
		case av < bv:
			return -1
		case av > bv:
			return 1
		}
	case bool:
		bv, _ := b.(bool)
		switch {
		case !av && bv:
			return -1
		case av && !bv:
			return 1
		}
	case time.Time:
		bv, _ := b.(time.Time)
		return av.Compare(bv)
	}
	return 0
}

// ReflectLookup returns a Lookup that resolves fields by walking the struct
// type with reflection. For each request, it matches against the field's
// `json` tag first, then against the lowercased struct field name. Pointer
// values are dereferenced. Anything other than a struct returns ok=false.
//
// The reflect.Type is captured once per T (in a closure over a cache) so
// successive Apply calls don't re-walk the type graph from scratch.
func ReflectLookup[T any]() Lookup[T] {
	cache := map[string]int{} // field name -> struct field index
	var built bool

	build := func(t reflect.Type) {
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct {
			built = true
			return
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			if tag := f.Tag.Get("json"); tag != "" && tag != "-" {
				if comma := strings.IndexByte(tag, ','); comma >= 0 {
					tag = tag[:comma]
				}
				if tag != "" {
					cache[tag] = i
					continue
				}
			}
			cache[strings.ToLower(f.Name)] = i
		}
		built = true
	}

	return func(item T, field string) (any, bool) {
		v := reflect.ValueOf(item)
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return nil, false
			}
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			return nil, false
		}
		if !built {
			build(v.Type())
		}
		idx, ok := cache[field]
		if !ok {
			return nil, false
		}
		fv := v.Field(idx)
		if !fv.IsValid() {
			return nil, false
		}
		return fv.Interface(), true
	}
}

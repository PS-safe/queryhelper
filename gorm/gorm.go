// Package gormbk is a queryhelper.Backend backed by GORM.
//
// Caller passes a *gorm.DB already scoped to a model/table (e.g.
// `db.Model(&Task{})`) plus the Config that drives this resource. Apply
// translates the Spec into WHERE / LOWER(...) LIKE / ORDER BY / LIMIT /
// OFFSET, runs a COUNT(*) for total, and returns the typed Page[T].
//
// Identifiers in Spec are guaranteed allowlisted by queryhelper.Parse, so
// they're safe to interpolate into SQL fragments. Values always go through
// GORM's parameter binding.
package gormbk

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	qh "github.com/PS-safe/queryhelper"
)

// Backend applies queryhelper Specs over a GORM-managed table.
type Backend[T any] struct {
	db *gorm.DB
}

// New takes a *gorm.DB. The caller does NOT need to pre-scope it with
// .Model() — Apply does that with new(T). Pass the un-scoped DB and the
// backend will figure out the rest.
func New[T any](db *gorm.DB) *Backend[T] {
	return &Backend[T]{db: db}
}

// Apply implements queryhelper.Backend[T].
func (b *Backend[T]) Apply(ctx context.Context, spec qh.Spec, cfg qh.Config) (qh.Page[T], error) {
	q := b.db.WithContext(ctx).Model(new(T))

	for field, vals := range spec.Filters {
		switch len(vals) {
		case 0:
			continue
		case 1:
			q = q.Where(field+" = ?", vals[0])
		default:
			q = q.Where(field+" IN ?", vals)
		}
	}

	if spec.Search != "" && len(cfg.SearchableFields) > 0 {
		needle := "%" + strings.ToLower(spec.Search) + "%"
		clauses := make([]string, 0, len(cfg.SearchableFields))
		args := make([]any, 0, len(cfg.SearchableFields))
		for _, f := range cfg.SearchableFields {
			clauses = append(clauses, "LOWER("+f+") LIKE ?")
			args = append(args, needle)
		}
		q = q.Where(strings.Join(clauses, " OR "), args...)
	}

	// Count on a session that doesn't carry Order/Limit/Offset yet.
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return qh.Page[T]{}, err
	}

	for _, ord := range spec.Order {
		dir := "ASC"
		if ord.Desc {
			dir = "DESC"
		}
		q = q.Order(fmt.Sprintf("%s %s", ord.Field, dir))
	}

	offset := (spec.Page - 1) * spec.PageSize
	if offset < 0 {
		offset = 0
	}

	var items []T
	if err := q.Limit(spec.PageSize).Offset(offset).Find(&items).Error; err != nil {
		return qh.Page[T]{}, err
	}

	totalPages := 0
	if spec.PageSize > 0 {
		totalPages = int((total + int64(spec.PageSize) - 1) / int64(spec.PageSize))
	}

	return qh.Page[T]{
		Items:      items,
		Total:      int(total),
		Page:       spec.Page,
		PageSize:   spec.PageSize,
		TotalPages: totalPages,
	}, nil
}

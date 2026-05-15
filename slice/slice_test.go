package slice_test

import (
	"context"
	"testing"
	"time"

	qh "github.com/PS-safe/queryhelper"
	"github.com/PS-safe/queryhelper/slice"
)

type task struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Status    string    `json:"status"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func dataset(t *testing.T) []task {
	return []task{
		{ID: "1", Title: "apple", Body: "red fruit", Status: "active", AuthorID: "u1", CreatedAt: mustTime(t, "2026-01-01T00:00:00Z")},
		{ID: "2", Title: "banana", Body: "yellow", Status: "active", AuthorID: "u2", CreatedAt: mustTime(t, "2026-01-02T00:00:00Z")},
		{ID: "3", Title: "cherry", Body: "red small", Status: "archived", AuthorID: "u1", CreatedAt: mustTime(t, "2026-01-03T00:00:00Z")},
		{ID: "4", Title: "date", Body: "brown", Status: "active", AuthorID: "u3", CreatedAt: mustTime(t, "2026-01-04T00:00:00Z")},
		{ID: "5", Title: "elderberry", Body: "purple", Status: "pending", AuthorID: "u2", CreatedAt: mustTime(t, "2026-01-05T00:00:00Z")},
	}
}

func cfg() qh.Config {
	return qh.Config{
		SearchableFields: []string{"title", "body"},
		FilterableFields: []string{"status", "author_id"},
		OrderableFields:  []string{"created_at", "title"},
		DefaultPageSize:  20,
		MaxPageSize:      100,
	}
}

func newBackend(t *testing.T) qh.Backend[task] {
	t.Helper()
	return slice.NewWithReflection(dataset(t))
}

func TestPaginatesUnfilteredSet(t *testing.T) {
	b := newBackend(t)
	page, err := b.Apply(context.Background(), qh.Spec{Page: 1, PageSize: 2}, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Total != 5 || page.TotalPages != 3 {
		t.Errorf("page = %+v, want 2 items, total 5, totalPages 3", page)
	}
}

func TestFilterEqualMatch(t *testing.T) {
	b := newBackend(t)
	spec := qh.Spec{Page: 1, PageSize: 20, Filters: map[string][]string{"status": {"active"}}}
	page, _ := b.Apply(context.Background(), spec, cfg())
	if page.Total != 3 {
		t.Errorf("Total = %d, want 3 active tasks", page.Total)
	}
}

func TestFilterInMatch(t *testing.T) {
	b := newBackend(t)
	spec := qh.Spec{Page: 1, PageSize: 20, Filters: map[string][]string{"status": {"active", "pending"}}}
	page, _ := b.Apply(context.Background(), spec, cfg())
	if page.Total != 4 {
		t.Errorf("Total = %d, want 4 (3 active + 1 pending)", page.Total)
	}
}

func TestSearchAcrossFields(t *testing.T) {
	b := newBackend(t)
	// "red" matches the body of task 1 (apple) and task 3 (cherry).
	spec := qh.Spec{Page: 1, PageSize: 20, Search: "red"}
	page, _ := b.Apply(context.Background(), spec, cfg())
	if page.Total != 2 {
		t.Errorf("Total = %d, want 2 matches for 'red'", page.Total)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	b := newBackend(t)
	spec := qh.Spec{Page: 1, PageSize: 20, Search: "APPLE"}
	page, _ := b.Apply(context.Background(), spec, cfg())
	if page.Total != 1 || page.Items[0].ID != "1" {
		t.Errorf("Total/first = %d/%v, want 1 with id=1", page.Total, page.Items)
	}
}

func TestOrderAscending(t *testing.T) {
	b := newBackend(t)
	spec := qh.Spec{Page: 1, PageSize: 20, Order: []qh.OrderBy{{Field: "title"}}}
	page, _ := b.Apply(context.Background(), spec, cfg())
	want := []string{"apple", "banana", "cherry", "date", "elderberry"}
	for i, w := range want {
		if page.Items[i].Title != w {
			t.Errorf("Items[%d].Title = %q, want %q", i, page.Items[i].Title, w)
		}
	}
}

func TestOrderDescending(t *testing.T) {
	b := newBackend(t)
	spec := qh.Spec{Page: 1, PageSize: 20, Order: []qh.OrderBy{{Field: "created_at", Desc: true}}}
	page, _ := b.Apply(context.Background(), spec, cfg())
	if page.Items[0].ID != "5" || page.Items[4].ID != "1" {
		t.Errorf("desc by created_at wrong: first=%s last=%s", page.Items[0].ID, page.Items[4].ID)
	}
}

func TestPaginationOutOfRange(t *testing.T) {
	b := newBackend(t)
	spec := qh.Spec{Page: 99, PageSize: 2}
	page, _ := b.Apply(context.Background(), spec, cfg())
	if len(page.Items) != 0 || page.Total != 5 {
		t.Errorf("out-of-range page = %+v, want empty items and total 5", page)
	}
}

func TestExplicitLookupOverridesReflection(t *testing.T) {
	items := dataset(t)
	// Custom lookup that pretends the "title" column doesn't exist and
	// maps "story" to the body — verifies the lookup is fully under
	// caller control.
	custom := slice.New(items, func(it task, field string) (any, bool) {
		switch field {
		case "story":
			return it.Body, true
		}
		return nil, false
	})
	cfg2 := cfg()
	cfg2.SearchableFields = []string{"story"}
	cfg2.FilterableFields = nil
	cfg2.OrderableFields = nil
	page, err := custom.Apply(context.Background(), qh.Spec{Page: 1, PageSize: 20, Search: "yellow"}, cfg2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].ID != "2" {
		t.Errorf("custom lookup didn't find banana via story-field search: %+v", page)
	}
}

package queryhelper_test

import (
	"errors"
	"net/url"
	"testing"

	qh "github.com/PS-safe/queryhelper"
)

func testConfig() qh.Config {
	return qh.Config{
		SearchableFields: []string{"title", "body"},
		FilterableFields: []string{"status", "author_id"},
		OrderableFields:  []string{"created_at", "title"},
		DefaultPageSize:  20,
		MaxPageSize:      100,
		DefaultOrder:     []qh.OrderBy{{Field: "created_at", Desc: true}},
	}
}

func TestParseDefaultsApplied(t *testing.T) {
	cfg := testConfig()
	spec, err := qh.Parse(url.Values{}, cfg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if spec.Page != 1 || spec.PageSize != 20 {
		t.Errorf("defaults wrong: page=%d size=%d", spec.Page, spec.PageSize)
	}
	if len(spec.Order) != 1 || spec.Order[0].Field != "created_at" || !spec.Order[0].Desc {
		t.Errorf("default order wrong: %+v", spec.Order)
	}
}

func TestParsePagination(t *testing.T) {
	cfg := testConfig()
	v := url.Values{"page": {"3"}, "page_size": {"50"}}
	spec, err := qh.Parse(v, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Page != 3 || spec.PageSize != 50 {
		t.Errorf("got page=%d size=%d, want 3/50", spec.Page, spec.PageSize)
	}
}

func TestParsePageSizeClampedToMax(t *testing.T) {
	cfg := testConfig()
	v := url.Values{"page_size": {"99999"}}
	spec, _ := qh.Parse(v, cfg)
	if spec.PageSize != 100 {
		t.Errorf("page_size = %d, want clamped to 100", spec.PageSize)
	}
}

func TestParseRejectsNegativePage(t *testing.T) {
	cfg := testConfig()
	_, err := qh.Parse(url.Values{"page": {"-1"}}, cfg)
	if !errors.Is(err, qh.ErrInvalidValue) {
		t.Errorf("err = %v, want ErrInvalidValue", err)
	}
}

func TestParseOrderSingleAndMulti(t *testing.T) {
	cfg := testConfig()
	spec, err := qh.Parse(url.Values{"order": {"-title,created_at"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Order) != 2 ||
		spec.Order[0].Field != "title" || !spec.Order[0].Desc ||
		spec.Order[1].Field != "created_at" || spec.Order[1].Desc {
		t.Errorf("order parsed wrong: %+v", spec.Order)
	}
}

func TestParseRejectsUnknownOrder(t *testing.T) {
	cfg := testConfig()
	_, err := qh.Parse(url.Values{"order": {"password_hash"}}, cfg)
	if !errors.Is(err, qh.ErrUnknownField) {
		t.Errorf("err = %v, want ErrUnknownField", err)
	}
}

func TestParseRejectsUnknownFilter(t *testing.T) {
	cfg := testConfig()
	_, err := qh.Parse(url.Values{"password_hash": {"admin"}}, cfg)
	if !errors.Is(err, qh.ErrUnknownField) {
		t.Errorf("err = %v, want ErrUnknownField", err)
	}
}

func TestParseFiltersExpandCommas(t *testing.T) {
	cfg := testConfig()
	spec, err := qh.Parse(url.Values{"status": {"active,pending"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := spec.Filters["status"]
	if len(got) != 2 || got[0] != "active" || got[1] != "pending" {
		t.Errorf("filters wrong: %+v", got)
	}
}

func TestParseSearchIgnoredWhenNoSearchableFields(t *testing.T) {
	cfg := testConfig()
	cfg.SearchableFields = nil
	spec, err := qh.Parse(url.Values{"search": {"hello"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Search != "" {
		t.Errorf("search = %q, want empty when SearchableFields is empty", spec.Search)
	}
}

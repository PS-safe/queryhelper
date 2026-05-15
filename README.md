# queryhelper

A backend-agnostic filter / search / sort / paginate helper for Go list
endpoints — the kind of query a typical `GET /things?page=2&search=foo&status=active`
needs to satisfy. Inspired by Django REST Framework's list views: the
caller declares which fields are exposed, the library refuses anything
else, and the same `Spec` runs across an in-memory slice or a GORM table.

```go
import (
    qh "github.com/PS-safe/queryhelper"
    "github.com/PS-safe/queryhelper/slice"
)

cfg := qh.Config{
    SearchableFields: []string{"title", "body"},
    FilterableFields: []string{"status", "author_id"},
    OrderableFields:  []string{"created_at", "title"},
    DefaultPageSize:  20,
    MaxPageSize:      100,
    DefaultOrder:     []qh.OrderBy{{Field: "created_at", Desc: true}},
}

func listTasks(w http.ResponseWriter, r *http.Request) {
    spec, err := qh.Parse(r.URL.Query(), cfg)
    if err != nil { http.Error(w, err.Error(), 400); return }
    page, _ := slice.NewWithReflection(tasks).Apply(r.Context(), spec, cfg)
    json.NewEncoder(w).Encode(page)
}
```

That handler accepts everything in the table below — no extra wiring per
field.

## What it gets right

- **Allowlist by construction.** Field names from the query string are
  matched against `Config.SearchableFields` / `FilterableFields` /
  `OrderableFields`. Anything not declared is rejected with
  `ErrUnknownField` — a caller can't pivot the API into a column scan.
- **One `Spec`, many backends.** The `Spec` struct is plain data. Slice
  and GORM ship in v0; writing another backend (Mongo, Bun, raw SQL) is
  one method.
- **Generics carry the entity type end to end.** `Page[T]` and
  `Backend[T]` mean handlers don't cast back from `any`.
- **Pagination clamped, not rejected.** A request for `page_size=99999`
  silently caps at `MaxPageSize` (default 100) — UI bugs don't 4xx.
- **Multi-value filters from one or many.** `?status=active,pending`
  and `?status=active&status=pending` both produce the same `IN`-style
  match.
- **Page metadata is API-shape stable.** `{items, total, page,
  page_size, total_pages}` — no surprises across endpoints.

## API surface

```go
type Spec struct {
    Page     int
    PageSize int
    Search   string
    Filters  map[string][]string
    Order    []OrderBy
}

type Config struct {
    SearchableFields []string
    FilterableFields []string
    OrderableFields  []string
    DefaultPageSize  int
    MaxPageSize      int
    DefaultOrder     []OrderBy
}

type Page[T any] struct {
    Items      []T `json:"items"`
    Total      int `json:"total"`
    Page       int `json:"page"`
    PageSize   int `json:"page_size"`
    TotalPages int `json:"total_pages"`
}

type Backend[T any] interface {
    Apply(ctx, Spec, Config) (Page[T], error)
}

func Parse(v url.Values, cfg Config) (Spec, error)
```

## Query parameter cheat sheet

| Query | Meaning |
|---|---|
| `?page=2` | 1-based page index |
| `?page_size=50` | per-page count, clamped to `MaxPageSize` |
| `?search=red` | case-insensitive substring across `SearchableFields` (any-of) |
| `?status=active` | exact filter on a declared field |
| `?status=active,pending` | `IN`-style — matches either value |
| `?status=active&status=pending` | same as comma-separated, repeated keys |
| `?order=-created_at` | sort by one field, `-` flips to descending |
| `?order=-created_at,title` | comma-chained, priority left-to-right |

Anything that names an undeclared field returns `400` with
`queryhelper: unknown field: <name>`. Bad numerics return `400` with
`queryhelper: invalid value: ...`.

## Backends

| Backend | Import | Notes |
|---|---|---|
| `slice` | `queryhelper/slice` | In-memory; explicit `Lookup` or `NewWithReflection` for the json-tagged path |
| `gorm`  | `queryhelper/gorm`  | Translates Spec to `WHERE / LOWER(col) LIKE / ORDER BY / LIMIT / OFFSET` and runs `COUNT(*)` for total |

## cmd/server

Runnable demo over a fixed list of `Task` rows:

```bash
go run ./cmd/server
curl 'http://localhost:8080/tasks?status=active,pending&order=-created_at&page_size=3'
```

## Design decisions worth noting

- **Reflection is opt-in.** `slice.NewWithReflection` is convenient but
  walks the struct once and caches by json tag. Production code should
  prefer `slice.New(items, explicitLookup)` — clearer, faster, no
  magic.
- **No `__gte` / `__lte` lookups in v0.** Range and comparison
  operators are real but they widen the parser surface area; the v0
  Filter is exact-match. They're on the roadmap.
- **The GORM backend interpolates allowlisted column names directly.**
  Values always go through GORM's binding. Allowlist + binding is the
  same posture every ORM-backed REST API ships with.
- **`Search` does case-insensitive substring, not full-text.** Trades
  speed for portability — works on any RDBMS, no extensions. Swap in a
  custom Backend if you want tsvector or Meilisearch.
- **No "exclude" filter, no negation.** Same reason as the operators —
  parser surface area. A caller that wants negation can pre-filter the
  Spec or write a custom Backend.

## Future work

- [ ] Per-field lookup operators (`field__gte`, `field__lte`,
      `field__icontains`, `field__in`)
- [ ] Cursor / keyset pagination as an alternative to page+offset
- [ ] Mongo backend
- [ ] Raw `database/sql` backend (no ORM)
- [ ] HTTP middleware to write the `Page` envelope automatically
- [ ] sqlmock test for the gorm backend

## License

MIT

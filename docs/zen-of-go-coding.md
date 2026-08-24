# The Zen of Go Coding

> Inspired by [Go the right way](https://bitfieldconsulting.com/posts/go-right-way) (Bitfield Consulting)

A practical, opinionated set of principles for writing clean, reliable, idiomatic Go.

---

## 0. Setup: Use the Gopls Language Server and MCP Server

https://github.com/golang/tools/blob/master/gopls/README.md
(requires python and the mcp package)


## 1. Write packages, not programs

Focus on reusable, importable components. Keep `main` minimal - it wires things together and does almost no real work itself.

**Guidelines:**

- Return data from functions; let `main` decide how to print it
- Never call `panic` or `os.Exit` from library code
- Keep module structure flat to avoid import cycles

**Example:**

```go
// greeting/greeting.go
package greeting

func Hello(name string) string {
	return "Hello, " + name
}

// main.go
func main() {
	fmt.Println(greeting.Hello("Gopher"))
}
```

---

## 2. Test everything

Tests are a design tool, not a chore. Writing them makes you the first user of your own API.

**Guidelines:**

- Test through the public API
- Use table-driven tests for multiple cases
- Give tests descriptive, sentence-like names

**Example:**

```go
func TestHello_ReturnsGreeting(t *testing.T) {
	got := greeting.Hello("Gopher")
	want := "Hello, Gopher"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
```

---

## 3. Write code for reading

Clarity beats cleverness. Read your code with fresh eyes and refactor anything that makes you pause.

**Guidelines:**

- Prefer descriptive names over abbreviations
- Comment *why*, not *what*
- Keep naming consistent for similar concepts

**Example:**

```go
// Bad
func h(u []int) []int { ... }

// Good
func doubleValues(values []int) []int { ... }
```

---

## 4. Be safe by default

Design types so invalid values can't be created, and make the zero value useful.

**Guidelines:**

- Use constructor functions to enforce invariants
- Make the zero value meaningful where possible
- Use named constants instead of magic numbers

**Example:**

```go
type Account struct {
	balance int // cents; unexported to prevent invalid states
}

func NewAccount(initial int) (*Account, error) {
	if initial < 0 {
		return nil, errors.New("initial balance cannot be negative")
	}
	return &Account{balance: initial}, nil
}
```

---

## 5. Wrap errors, don't flatten them

Preserve the original error while adding context, and never match errors by string.

**Guidelines:**

- Define sentinel errors with `errors.New`
- Wrap with `fmt.Errorf` and `%w`
- Match with `errors.Is` / `errors.As`

**Example:**

```go
var ErrNotFound = errors.New("user not found")

func LoadUser(id string) (*User, error) {
	u, err := db.Find(id)
	if err != nil {
		return nil, fmt.Errorf("loading user %s: %w", id, ErrNotFound)
	}
	return u, nil
}

// caller
if errors.Is(err, ErrNotFound) { ... }
```

---

## 6. Avoid mutable global state

Package-level variables are a data race waiting to happen.

**Guidelines:**

- Avoid mutable package-level variables
- Guard shared state with `sync.Mutex` if you must have it
- Don't rely on globals like `http.DefaultClient`

**Example:**

```go
// Instead of:
var counter int

// Prefer a struct that owns its state:
type Counter struct {
	mu int
	n  int
}

func (c *Counter) Next() int {
	c.n++
	return c.n
}
```

---

## 7. Use (structured) concurrency sparingly

Add goroutines only when you need them, and keep them scoped to where they're created.

**Guidelines:**

- Confine goroutines/channels to the function that creates them
- Always give goroutines a way to terminate (`context`, `sync.WaitGroup`)
- Prefer `errgroup` for parallel work with error handling

**Example:**

```go
func FetchAll(ctx context.Context, urls []string) ([]string, error) {
	g, ctx := errgroup.WithContext(ctx)
	results := make([]string, len(urls))
	for i, url := range urls {
		i, url := i, url
		g.Go(func() error {
			body, err := fetch(ctx, url)
			results[i] = body
			return err
		})
	}
	return results, g.Wait()
}
```

---

## 8. Decouple code from the environment

Packages shouldn't know about env vars, flags, or the filesystem.

**Guidelines:**

- Read env vars and flags only in `main`
- Pass configuration explicitly
- Use `go:embed` for static assets instead of runtime file reads

**Example:**

```go
type Config struct {
	Port  int
	DBURL string
}

func main() {
	cfg := Config{
		Port:  envInt("PORT", 8080),
		DBURL: os.Getenv("DB_URL"),
	}
	run(cfg)
}
```

---

## 9. Design for errors

Check every error. Reserve `panic` for programmer bugs, never for expected failure.

**Guidelines:**

- Always check and handle returned errors
- Retry transient failures where it makes sense
- Give helpful guidance on misuse instead of a bare stack trace

**Example:**

```go
data, err := os.ReadFile(path)
if err != nil {
	return fmt.Errorf("reading config %s: %w", path, err)
}
```

---

## 10. Log only actionable information

Logs should help someone fix something, not scroll past noise.

**Guidelines:**

- Log only what requires action
- Use `slog` for structured JSON logs in production
- Never log secrets or personal data

**Example:**

```go
logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
logger.Error("payment failed", "order_id", orderID, "err", err)
```

## 11. Use Serializable Configuration Objects

Use configuration objects and properties that can be trivially serialized to and from 
json and yaml

**Guidelines:**

- Add `json` and `yaml` struct tags to every exported config field
- Use plain, marshalable types (strings, ints, durations as strings) instead of interfaces or channels
- Provide defaults via a constructor, not by relying on the zero value alone

**Example:**

```go
type Config struct {
	Port    int    `json:"port" yaml:"port"`
	DBURL   string `json:"db_url" yaml:"db_url"`
	Timeout string `json:"timeout" yaml:"timeout"`
}

data, err := os.ReadFile("config.yaml")
if err != nil {
	return err
}
var cfg Config
if err := yaml.Unmarshal(data, &cfg); err != nil {
	return err
}
```

---

## 12. Use the options pattern for optional config

When a constructor has many optional parameters, use functional options instead of a long parameter list or a config struct with many rarely-used fields. See [Understanding the Options Pattern in Go](https://dev.to/kittipat1413/understanding-the-options-pattern-in-go-390c).

**Guidelines:**

- Define an `Option` type as `func(*T)`
- Provide `WithX` functions that each return an `Option`
- Apply defaults first in the constructor, then let options override them

**Example:**

```go
type Server struct {
	port    int
	timeout time.Duration
}

type Option func(*Server)

func WithPort(port int) Option {
	return func(s *Server) { s.port = port }
}

func WithTimeout(d time.Duration) Option {
	return func(s *Server) { s.timeout = d }
}

func NewServer(opts ...Option) *Server {
	s := &Server{port: 8080, timeout: 30 * time.Second}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// caller
srv := NewServer(WithPort(9090))
```

## 13. Use the Fluent Interface Pattern

Use fluent methods when a type is meant to be configured or assembled step by step. Returning the receiver lets callers chain calls into a readable, declarative flow without introducing a separate builder API for every use case.

**Guidelines:**

- Return the receiver from setters or builder methods
- Keep each method focused on one mutation
- Use this for configuration and assembly, not for business logic

**Example:**

```go
type QueryBuilder struct {
	where []string
	limit int
	order string
}

func (q *QueryBuilder) Where(expr string) *QueryBuilder {
	q.where = append(q.where, expr)
	return q
}

func (q *QueryBuilder) Limit(n int) *QueryBuilder {
	q.limit = n
	return q
}

func (q *QueryBuilder) OrderBy(col string) *QueryBuilder {
	q.order = col
	return q
}

sql := (&QueryBuilder{}).
	Where("active = true").
	OrderBy("created_at").
	Limit(10).
	build()
```

See: https://gomcp.dev/patterns/fluent-interface/

---

## Summary

| # | Principle |
| --- | ----------- |
| 1 | Write packages, not programs |
| 2 | Test everything |
| 3 | Write code for reading |
| 4 | Be safe by default |
| 5 | Wrap errors, don't flatten them |
| 6 | Avoid mutable global state |
| 7 | Use (structured) concurrency sparingly |
| 8 | Decouple code from the environment |
| 9 | Design for errors |
| 10 | Log only actionable information |
| 11 | Use Serializable Configuration Objects |
| 12 | Use the options pattern for optional config |
| 13 | Use the Fluent Interface Pattern |

---

*Adapted from [Go the right way](https://bitfieldconsulting.com/posts/go-right-way) (Bitfield Consulting).*

# AI Coding Standards & Software Engineering Rules (`AGENTS.md`)

Before any Go coding, review, debugging, troubleshooting, or setup task, load the `samber/cc-skills-golang@golang-how-to` skill first — it routes to whichever other Go skills the task needs.

## Required Go skills

The following Go skills from `samber/cc-skills-golang` MUST always be applied when working on this project. Load them at the start of every Go-related task, regardless of whether the user explicitly mentions them.

- `samber/cc-skills-golang@golang-code-style`
- `samber/cc-skills-golang@golang-context`
- `samber/cc-skills-golang@golang-dependency-management`
- `samber/cc-skills-golang@golang-design-patterns`
- `samber/cc-skills-golang@golang-documentation`
- `samber/cc-skills-golang@golang-error-handling`
- `samber/cc-skills-golang@golang-lint`
- `samber/cc-skills-golang@golang-modernize`
- `samber/cc-skills-golang@golang-naming`
- `samber/cc-skills-golang@golang-observability`
- `samber/cc-skills-golang@golang-project-layout`
- `samber/cc-skills-golang@golang-safety`
- `samber/cc-skills-golang@golang-security`
- `samber/cc-skills-golang@golang-structs-interfaces`
- `samber/cc-skills-golang@golang-testing`
- `samber/cc-skills-golang@golang-troubleshooting`

---

Read this file **first**, then read [REQUIREMENTS.md](./REQUIREMENTS.md) before writing or modifying code. Keep `PRODUCT.md`, `REQUIREMENTS.md`, and `docs/*` synchronized with every code change.

---

## 1. Project Layout & Architecture (`golang-project-layout`, `golang-design-patterns`)

### 1.1 Right-Sized Directory Layout
Keep the layout idiomatic, flat where simple, and strictly layered where concerns separate:

```text
cmd/server/           # Minimal main(): load config, wire dependencies, run server, handle SIGTERM
internal/
  config/             # Typed env-var loading & presence flags (zero secret leakage)
  i18n/               # TR/EN catalog, query-param + cookie language resolution
  server/             # HTTP router (Go 1.22+ ServeMux), middleware chain (probes BEFORE auth)
  handler/            # Thin HTTP handlers (dashboard, chat, mail, app, sign-in, health, tracker, JSON API)
  account/            # Built-in accounts: sign-up, sign-in, sessions, PBKDF2 hashes, lockout (+ accounttest contract)
  tracker/            # Tracker domain, status rules, Service, Store interfaces (+ trackertest contract)
  store/memory/       # In-memory tracker and account Store
  store/postgres/     # pgx tracker and account Store + embedded SQL migrations
  service/            # Integration clients & logic behind consumer-defined interfaces (chat, mail, SSO, password sign-in)
web/
  templates/          # Embedded Go html/template files (//go:embed)
  static/             # Self-hosted Red Hat Display/Text fonts, CSS, JS, original SVGs (//go:embed)
.golangci.yml         # Single source of truth for linter configuration
Makefile              # build, test, race, vet, lint, fmt, vuln targets
Dockerfile            # Multi-stage golang:1.26-alpine -> alpine:3.21, USER 65532:65532
```

### 1.2 Module, Package & Wiring Rules
- **Go Directive:** Pin `go 1.26` in `go.mod` to match the `golang:1.26-alpine` Dockerfile builder. Never use Go 1.27+ APIs while targeting `go 1.26` (the `stdversion` vet check enforces this).
- **Module Name:** Lowercase, hyphenated, matching the repository URL (e.g., `github.com/<owner>/<repo>`).
- **Package Names:** Lowercase, singular, matching the directory name (`handler`, `service`, `config`, `i18n` — never `handlers`, `utils`, or `helpers`).
- **No `init()` and No Mutable Globals:** Initialize all dependencies explicitly via constructors in `cmd/server/main.go`. Never use `init()` for config, clients, or templates.
- **Manual Constructor Injection:** Prefer explicit constructor injection (and functional options `With*` returning errors if validation can fail) over heavy DI frameworks for this service size.
- **Stdlib-First & Ask Before `go get`:** Prefer Go stdlib (`net/http`, `html/template`, `embed`, `log/slog`, `context`, `slices`, `maps`, `cmp`). **Before running `go get` to add any new dependency, MUST ask the user for confirmation**, justifying why stdlib is insufficient, and check license/CVEs first. Always commit `go.sum` when present and run `go mod tidy` + `go mod verify`.
- **CLI Tooling:** If pinning dev tools in `go.mod` (Go 1.24+), use `tool` directives — never legacy `tools.go`.

---

## 2. Go Naming, Style & Type Design (`golang-naming`, `golang-code-style`, `golang-structs-interfaces`)

### 2.1 Naming Conventions
- **MixedCaps Only:** All identifiers MUST use `MixedCaps`/`mixedCaps` (no `ALL_CAPS` constants, no `snake_case` except filenames and `TestFunc_Case` names).
- **No Stuttering:** Do not repeat package names in symbols (`config.Load` not `config.LoadConfig`; `i18n.New` not `i18n.NewI18n` for single-type packages; `NewTypeName` only when a package has multiple constructible types).
- **Acronyms:** Keep acronyms consistent in casing (`URL`, `HTTPServer`, `LLMClient`, `xmlParser` — never `Url`, `Http`, `Llm`).
- **Getters & Booleans:** Omit `Get` on getters (`cfg.Port()`). Prefix boolean fields and predicates with `is`/`has`/`can` (`isConfigured`, `IsEnabled()`).
- **Receivers:** Use a consistent 1–2 letter abbreviation (`s *Server`, `h *Handler`) across all methods of a type; never use `this` or `self`. Consistent pointer vs value receivers per type.
- **Enums:** Start `iota` at `0` with an explicit `Unknown` sentinel (`LangUnknown`, `StatusUnknown`) so zero values never silently represent a valid state.
- **Errors:** Sentinel variables use `Err` prefix with package prefix in the message (`errors.New("chat: not configured")`); custom error types use `Error` suffix (`ValidationError`). Error strings MUST be **fully lowercase (including acronyms)** with no trailing punctuation.

### 2.2 Code Style & Control Flow
- Break lines longer than ~120 chars at semantic boundaries. Function calls with **4+ arguments MUST place one argument per line**.
- Use `var` for zero-value declarations and `:=` for non-zero values. Explicitly initialize slices and maps (never serialize `nil` slices to JSON `null`).
- Always use keyed field names in composite literals.
- Handle errors and edge cases first with early returns; drop unnecessary `else` after `return`/`break`/`continue`; use default-then-override + `switch` for mutually exclusive branches.
- Extract `if` conditions with 3+ operands into named booleans.
- Keep functions short (≤4 parameters; group larger sets into an options/input struct) with `ctx context.Context` always first.
- Order file declarations consistently: package doc comment → imports → constants → types → constructors → methods → helpers.
- Never use dot imports; restrict blank imports (`_ "pkg"`) to `main` and tests. Unexport aggressively.
- Modern Go idioms (Go 1.21–1.26): prefer `any` over `interface{}`, `min`/`max`, `cmp.Or`, `range n`, `slices`/`maps`, `strings.Cut`, `strings.Builder` in loops, `sync.WaitGroup.Go` (Go 1.25+), and `errors.AsType[T]` (Go 1.26+).

### 2.3 Structs & Interfaces
- **Keep Interfaces Small (1–3 methods)** and **define them where consumed** (e.g., `handler` defines `ChatClient` / `MailSender`), not in the implementor package.
- **Accept Interfaces, Return Structs:** Constructors return concrete types (`*Client`, `*Handler`). Do not introduce premature interfaces when only one implementation exists and no test seam is needed.
- **Compile-Time Interface Checks:** Place `var _ Interface = (*ConcreteType)(nil)` near implementations.
- **Struct Field Tags:** Tag all exported fields on JSON/serialized structs (`json:"..."`).
- **Precompile Regexps:** Compile any `regexp` once at package level via `regexp.MustCompile`.

---

## 3. Error Handling, Context & Observability (`golang-error-handling`, `golang-context`, `golang-observability`)

- **Check Every Error:** Never discard returned errors with `_`.
- **Single Handling Rule:** Errors MUST be **either logged OR returned — NEVER both**. Wrap with context as errors bubble up (`fmt.Errorf("sending mail: %w", err)`) and log once at the HTTP handler/top boundary.
- **Error Inspection:** Always use `errors.Is` for sentinels and `errors.AsType[T](err)` (Go 1.26+) for typed error inspection — never `==` or bare type assertions. Use `%w` internally and `%v` at system boundaries when hiding internal chains.
- **Panic vs Error:** Never `panic` for expected runtime, network, or input errors. Reserve `panic` strictly for impossible invariants or startup `Must*` helpers.
- **Context Propagation:**
  - Always propagate `r.Context()` through `handler → service → outbound HTTP` (`http.NewRequestWithContext`).
  - Never store `context.Context` in a struct and never create `context.Background()` mid-request.
  - Always `defer cancel()` on every `WithTimeout` / `WithCancel`.
  - Use unexported types for context value keys (never bare `string`).
- **Structured Logging (`log/slog`):**
  - Emit structured JSON logs to `stdout` using `slog.InfoContext` / `slog.WarnContext` / `slog.ErrorContext`.
  - Keep log messages low-cardinality and stable; attach variable data (`method`, `route`, `status`, `duration_ms`, `err`) as structured attributes.
  - Never log PII, API keys, tokens, cookies, or `.local.env` contents. Never expose internal error strings or stack traces to end users.

---

## 4. Safety & Security (`golang-safety`, `golang-security`)

### 4.1 Defensive Safety (Preventing Internal Bugs)
- **Typed-Nil Interface Trap:** Always return untyped `nil` (never a typed nil pointer) when returning an interface or `error`.
- **Safe Type Assertions:** Always use comma-ok (`v, ok := x.(T)`), never bare `x.(T)`.
- **Map & Slice Safety:** Initialize maps before writing; prevent `append` backing-array aliasing via full slice expressions (`s[:len(s):len(s)]`) or `slices.Clone`; return defensive copies from exported slice/map accessors.
- **Resource Lifecycle:** Call `defer close()` immediately after acquiring a resource (e.g., `defer resp.Body.Close()` right after checking `httpClient.Do` error). Never use `defer` inside a loop — extract the loop body into a helper function.
- **Numeric Bounds:** Check bounds before narrowing integer conversions and guard against division by zero.

### 4.2 Security by Design (Preventing External Threats)
- **Zero Secrets:** Never hardcode secrets in Go source, tests, templates, or `Dockerfile`. Never print tokens or `.local.env`.
- **Zero Secret Leakage on `/app`:** Detect `DATABASE_URL`, `REDIS_URL`, `RUSTFS_*` strictly by non-empty env var presence; never copy secret values into template structs or logs.
- **Probe Ordering:** Register `GET /healthz` and `GET /readyz` **before** any auth middleware (built-in accounts or SSO).
- **One Sign-In Path:** Pages and the JSON API MUST resolve the acting user through the same sign-in (`Handler.signIn()`). The shared `local` user may act only when `AUTH_MODE=off`, never for a request from a signed-in account.
- **XSS & Zero-CDN Defense:** Use `html/template` exclusively; never cast untrusted text (user prompts, form fields, LLM outputs) into `template.HTML`. Enforce `Content-Security-Policy: default-src 'self'` alongside `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: strict-origin-when-cross-origin`.
- **Request & Response Bounds:** Apply `http.MaxBytesReader` on `POST /chat` and `POST /mail`; cap upstream response reads with `io.LimitReader`; set explicit `http.Server` timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`).
- **Crypto & Redirects:** Use `crypto/rand` (never `math/rand`) for any session/CSRF tokens and `crypto/subtle.ConstantTimeCompare` for secret equality. Validate all `/login`, `/logout`, and `?lang=` redirect targets to allow safe relative local paths only.
- **Path Safety:** If filesystem access is ever added for user-supplied paths, use Go 1.24+ `os.Root` to prevent path traversal.
- **Security Scanning:** Run `govulncheck ./...` and security linters (`gosec`, `bodyclose`, `errcheck`, `nilerr`).

---

## 5. Testing & Linting Standards (`golang-testing`, `golang-lint`)

### 5.1 Test Organization & Patterns
- **1-to-1 File Mapping:** Name test files after the source file (`chat.go` → `chat_test.go`), never after individual functions. Order test functions to match the source file order.
- **Table-Driven Named Subtests:** Every multi-case test MUST use a table with a lowercase `name` field passed to `t.Run(tt.name, ...)`.
- **Isolation & Parallelism:** Tests MUST be order-independent and SHOULD call `t.Parallel()` where safe. Use `t.Context()` (Go 1.24+) and `testing/synctest.Test` (Go 1.25+, not deprecated `synctest.Run`) for deterministic timeout/shutdown tests.
- **Contract-Focused Assertions:** Assert observable HTTP/API behavior (status codes, rendered content, headers, cookies), not fragile internal implementation details.
- **Build Tags:** Tag any external-service integration tests with `//go:build integration`.
- **No Assert Scope Leaks:** If using `testify`, instantiate `assert.New(t)` / `require.New(t)` inside each `t.Run` closure using the subtest's `t` — never capture the parent `t`.

### 5.2 Mandatory Test Coverage for This Project
- `/healthz` and `/readyz` return `200` in every sign-in mode (`AUTH_MODE` = `password`, `sso` or `off`), without a session.
- Language switching: defaults to `tr`, switches via `?lang=en`, persists via cookie, falls back to `tr` on invalid input.
- Dashboard (`/`): renders one brief per active project of the signed-in user only: name and description, status sentence with a progress bar, members with their roles, the running sprint and the next steps (failed requirements with the failing step first); a user with no projects is invited to create one; signed-out browsers go to `/login`. No page or embedded asset carries university branding (the product is CEE Tracker).
- Zero-CDN invariant: rendered HTML and static CSS contain zero external CDN URLs.
- `/chat`: renders `"AI not configured"` without crashing when `VK_LLM_*` is unset; succeeds and handles upstream errors cleanly against an `httptest.Server` when configured.
- `/mail`: renders disabled state when `VK_MAIL_*` or `CONTACT_EMAIL` is unset; validates inputs and invokes a fake `MailSender` when configured; the mail gateway client is tested against an `httptest.Server`.
- `/app`: reports presence accurately for `DATABASE_URL`, `REDIS_URL`, `RUSTFS_*`, and **asserts that injected dummy secret strings never appear in the response body**.
- Sign-in (`AUTH_MODE=password`, the default, because the university's VibeHub has no SSO provider): `/signup`, `/login` and `POST /logout` work; wrong and unknown credentials get the same answer; 5 failures lock an email for 15 minutes; redirects after sign-in are safe against open redirects; forged session cookies and identity headers are rejected; cross-site posts get `403`; the JSON API acts as the signed-in account and never as the `local` user.
- SSO (`AUTH_MODE=sso`): `/login`, `/auth/callback` and `/logout` follow the VibeHub login proxy protocol, are safe against open redirects, and reject forged session cookies and identity headers. With `AUTH_MODE=off`, no sign-in is required.
- Graceful shutdown: server handles cancellation/SIGTERM cleanly within the 20-second budget without goroutine leaks.

### 5.3 Linting Rules (`.golangci.yml`)
- Maintain `.golangci.yml` (v2) enabling correctness, security, style, and modernize linters (`govet`, `staticcheck`, `errcheck`, `bodyclose`, `gosec`, `nilerr`, `revive`, `gocritic`, `nolintlint`, `modernize`, `thelper`, `paralleltest`).
- `//nolint` directives MUST name a specific linter and include a justification (`//nolint:errcheck // reason`). Never suppress `gosec` or `bodyclose` without strong documented justification.

---

## 6. Documentation Standards (`golang-documentation`)

- **Package & Exported Godoc:** Every package MUST have a `// Package <name> ...` doc comment. Every exported type, function, and method MUST have a doc comment explaining *why* it exists, constraints, and error conditions — never pure signature paraphrases.
- **Concise, Factual Docs:** Avoid marketing fluff (`seamlessly`, `robust`, `enterprise-grade`) and keep `PRODUCT.md`, `REQUIREMENTS.md`, `README.md`, and `docs/*` accurate and synchronized with code.

---

## 7. Container, Git & VibeHub Operational Gates

- **`.gitignore`:** MUST exclude `.env*` and `.local.env` (plus binaries/coverage).
- **`.dockerignore`:** MUST exclude `.git`, `.env*`, `.vibehub/samples/`, and `*.md`.
- **`.vibehub/samples/go-stdlib`:** Reference only — NEVER `COPY` from it in the `Dockerfile`.
- **Dockerfile:** Multi-stage `golang:1.26-alpine` → pinned `alpine:3.21`, copy `go.mod`/`go.sum` before source, static binary (`CGO_ENABLED=0`), non-root `USER 65532:65532` (`nonroot` user and group), `EXPOSE 8080`, `HEALTHCHECK` on `/healthz`.

### Mandatory Pre-Action Checklist (Before Any Commit, Push, Build, or Deploy)
1. Run static checks, race-enabled tests, and vulnerability scan:
   ```bash
   go vet ./...
   go test -race ./...
   # When installed:
   golangci-lint run ./...
   govulncheck ./...
   ```
2. Run locally, verify `/healthz` and `/readyz` return `200` via `curl`, then stop the server cleanly.
3. **Ask the user for explicit approval** before every commit, push, build, or deploy.
4. For VibeHub builds: use VibeHub MCP tools, poll until `data.phase` is terminal, review build logs for every **`FINDING`** line, fix any findings, and deploy only after user approval.
5. **Never print tokens or the contents of `.local.env`.**

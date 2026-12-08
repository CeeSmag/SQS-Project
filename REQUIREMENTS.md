# Software Requirements Specification (SRS)
## Istanbul Okan University Computer Engineering Department — "Faculty PCB Showcase"

**Technology Stack:** Go `1.26` web application (standard library first)  
**Target Platform:** VibeHub  
**Source Specification:** `teacher-docs/okan-uni-ceng413-main/Term Project/sample-prompt.md`

---

## 1. Project Overview

Build an unofficial student showcase web application for the **Istanbul Okan University Computer Engineering Department** (*İstanbul Okan Üniversitesi Bilgisayar Mühendisliği*) in Go, packaged as a stateless container for **VibeHub**.

### Mandatory Footer Disclaimer
Every rendered HTML page MUST include the footer note:
> `"Unofficial student demo. Not affiliated with Istanbul Okan University."`

---

## 2. Look, Feel & Frontend Requirements ("Faculty PCB Showcase")

| ID | Requirement | Acceptance Criteria |
|---|---|---|
| **UI-01** | **Bilingual Support (TR Default, EN Optional)** | Site renders in **Turkish (`tr`)** by default. Users can switch between `tr` and **English (`en`)** via a query parameter (`?lang=en` / `?lang=tr`) or cookie. Query parameter selection persists in a cookie for subsequent requests; invalid values fall back to `tr`. |
| **UI-02** | **Flat Navy Palette** | Visual design is anchored on navy `#144B8E` with steel `#7D9BC0`, mist `#D4DFEB`, and white `#FFFFFF` (light) and ink `#060C18`, panel `#111F36`, and void `#04070D` (dark). Neutral and status shades (muted green, amber, red) are derived from those anchors. Colors are flat and opaque: no smooth gradients, glows, soft shadows, blur, translucency, or `color-mix`. All text meets WCAG AA contrast (4.5:1). Every CSS color literal lives in the theme tokens (enforced by `web/embed_test.go`). The official university logo MAY be used if sourced cleanly and self-hosted; otherwise use original assets. |
| **UI-03** | **Navy Header & Responsive Breakpoint** | Header uses a navy background. Secondary navigation links MUST be hidden at viewport width `<= 1200px` (`@media (max-width: 1200px)`) so the header does not clip. |
| **UI-04** | **Official University Logo** | The self-hosted official university emblem (the same vector artwork used on okan.edu.tr, language-specific `okan-logo-tr.svg` / `okan-logo-en.svg`, class `okan-logo`) is the only logo on the site: in the header (`brand-logo`, 52px desktop / 44px phones) beside the university name, in the footer (`footer-logo`), and in the contact page aside (`aside-logo`). No secondary seal or emblem is shown. |
| **UI-05** | **Black Faculty Strip** | A full-width black faculty strip sits directly beneath the navy header displaying the faculty/department banner. |
| **UI-06** | **PCB-Style Hero Visual** | Landing page hero displays an original circuit-board (PCB) style image (original SVG or self-hosted raster image). A flat light and dark variant are served: the dark one when the visitor chose dark, or through `<picture>` and `prefers-color-scheme` when no theme is stored. |
| **UI-07** | **Fake Live Console Panel** | Landing page displays a simulated live console panel with scrolling status lines. |
| **UI-08** | **Self-Hosted Fonts & Zero CDNs** | Self-host **Red Hat Display** and **Red Hat Text** font files from local static assets via `@font-face`. External CDNs are strictly forbidden across all HTML, CSS, and JS assets. |
| **UI-09** | **Footer Disclaimer** | Every page renders `"Unofficial student demo. Not affiliated with Istanbul Okan University."` in the footer. |
| **UI-10** | **Responsive Navigation & Theming** | At `<= 880px` primary navigation collapses into an accessible popover menu without JavaScript. Surfaces follow `prefers-color-scheme` (light/dark) while keeping the navy header. A sun/moon switch beside the language switch lets visitors force light or dark via `?theme=light` / `?theme=dark`; the choice persists in a `theme` cookie, invalid values are ignored, and with no stored choice the OS preference applies. The switch works without JavaScript and the server renders `data-theme`, so there is no flash of the wrong theme. Motion (console feed, reveals, floating chips) is disabled under `prefers-reduced-motion: reduce`. |
| **UI-11** | **Localized Copy Only** | All visible labels (including ARIA labels, button states, and console controls) come from the `i18n` bundle; templates and JavaScript contain no hard-coded Turkish or English copy. Both bundles must be complete and the same shape (enforced by `TestGet_BundlesAreComplete`). |
| **UI-12** | **Cache-Safe Assets** | CSS, JS, and images are referenced with a content-hash query (`?v=<hash>`) so cached copies are replaced on every deploy that changes them. |

---

## 3. Functional Page & Route Requirements

All routes use Go 1.22+ method-aware `http.ServeMux` patterns (e.g., `GET /`, `POST /chat`) and return `405 Method Not Allowed` for unsupported methods.

### `FR-01` — Landing Page (`GET /`)
- Renders the Faculty PCB Showcase layout: navy header with the official university emblem, black faculty strip, PCB hero section, fake live console panel with scrolling status lines, a short introduction to the Istanbul Okan University Computer Engineering Department (localized in `tr` / `en`), and the disclaimer footer with the official university logo.

### `FR-02` — AI Chat (`GET /chat`, `POST /chat`)
- Integrates with the VibeHub AI gateway when `VK_LLM_BASE_URL` / `VK_LLM_API_KEY` are injected. The request goes to `<base>/v1/chat/completions`, and the model MUST come from `VK_AVAILABLE_LLM_MODELS` when that list is set (`LLM_MODEL` is honoured only if allowed).
- **Configured:** Validates non-empty bounded prompt input, forwards the request using `VK_LLM_*` with a bounded `context.Context` timeout, and renders the escaped response safely.
- **Unconfigured:** When required `VK_LLM_*` variables are missing, the page MUST NOT crash; it renders cleanly with `"AI not configured"` and disables or guards chat submission.

### `FR-03` — Contact Form (`GET /mail`, `POST /mail`)
- Provides a contact form sent through the VibeHub mail gateway (`POST $VK_MAIL_API_URL` with `Authorization: Bearer $VK_MAIL_TOKEN`) to the `CONTACT_EMAIL` inbox.
- **Configured:** Validates sender name, email address, subject, and message body with bounded lengths, posts `{to, subject, text}` (no `from`; the gateway picks the sender) with a request timeout, and returns clear status feedback without leaking internal errors, the token, or the gateway address.
- **Unconfigured:** When `VK_MAIL_API_URL`, `VK_MAIL_TOKEN` or `CONTACT_EMAIL` is missing, the page MUST NOT crash; it renders the contact form as disabled.

### `FR-04` — Linked Components Control Panel (`GET /app`)
- Lists linked platform components detected solely by environment variable **presence** (non-empty value):
  - `DATABASE_URL`
  - `REDIS_URL`
  - `RUSTFS_*`
  - *(Optional integration presence such as `VK_LLM_*`, `VK_MAIL_*`, `VK_AUTH_*` MAY also be shown as configured / not configured.)*
- **Zero Secret Disclosure:** Display only presence status (`Configured` / `Not configured`). NEVER render, partially mask, echo, or log secret values, URLs with credentials, or tokens.

### `FR-05` — Optional SSO Authentication (`GET /login`, `GET /auth/callback`, `GET /logout`, `POST /logout`)
- **Enabled:** Active **only** when both `VK_AUTH_URL` and `VK_AUTH_PATH` are set, following the VibeHub login proxy protocol:
  - `/login` redirects to `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/login?return_to=<VK_APP_URL>/auth/callback?next=<page route>`; `next` is reduced to an allowlisted page route (`/`, `/chat`, `/mail`, `/app`, `/tracker`; anything else becomes `/`), so the post-login redirect can never leave the site.
  - `/auth/callback` exchanges the one-time `?code=` at `…/token` and creates an HMAC-signed, HttpOnly, SameSite=Lax session cookie keyed on `user_key` (12-hour lifetime), then redirects to `next` without the code. A rejected code (400/410) restarts login; proxy failures answer 502.
  - Request headers such as `X-Forwarded-User` MUST NOT be trusted; only a valid signed session counts.
  - Unauthenticated page loads redirect to `/login`; other requests get `401`. Probes, `/static/` and the login routes stay open.
  - `/logout` clears the session and redirects to `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/logout?return_to=<VK_APP_URL>/`.
  - `SESSION_SECRET` (≥ 32 bytes) signs sessions so replicas share them; when unset, a random per-process key is used and a warning is logged.
- **Disabled (First Deploy):** When either `VK_AUTH_URL` or `VK_AUTH_PATH` is unset, skip auth middleware entirely so initial deployment works without blocking access.

### `FR-06` — Health & Readiness Probes (`GET /healthz`, `GET /readyz`)
- `/healthz` MUST always return HTTP `200 OK`. `/readyz` MUST return `200 OK` when the service can answer, and `503 Service Unavailable` (`{"status":"unavailable"}`) when the tracker database does not answer a ping within 800 ms. Without `DATABASE_URL`, `/readyz` always returns `200`.
- Both endpoints MUST be registered on the root mux **before** any authentication middleware so platform liveness and readiness probes always succeed regardless of SSO configuration.

### `FR-07` — Requirements, Sprint & Test Tracker (`/tracker/...`, `/api/v1/projects/...`)
The CENG413 term project tracker. Its features are being added milestone by milestone and will be renumbered to match the brief (FR-01…FR-24).
- **Users:** Tracker users are the VibeHub login identities. `/auth/callback` records `user_key`, email and name; a failure to record does not block sign-in. The tracker stores no passwords. With SSO disabled, every visitor acts as the single local user `local`.
- **Roles:** Each project member has exactly one role: project manager (`pm`), analyst (`analyst`) or QA (`qa`). Creating a project makes the creator its project manager. Every member may read everything in the project. Changes are allowed by role:

  | Change | pm | analyst | qa |
  |---|---|---|---|
  | Edit, archive or restore the project; add, re-role or remove members | ✓ | | |
  | Create, edit, archive or restore epics | ✓ | | |
  | Create, edit, archive or restore requirements | ✓ | ✓ | |
  | Test cases, steps, links and copies | ✓ | | ✓ |
  | Sprints, their states and their requirements | ✓ | | |
  | Start test runs and record step results | ✓ | | ✓ |

- **Projects:** The manager edits the name (≤ 120 characters) and description (≤ 2000), and archives or restores the project. An archived project stays readable; every change answers `409` until it is restored.
- **Members:** The manager adds a user who has signed in at least once, by email (case-insensitive) or `user_key`, with a role; changes a member's role; or removes a member. The last manager can be neither removed nor demoted.
- **Epics:** The manager writes epics (title ≤ 120, description ≤ 2000, priority `critical`/`high`/`medium`/`low`), numbered per project `EP-01`, `EP-02`, …, and edits, archives or restores them. New requirements cannot be filed under an archived epic.
- **Requirements:** Managers and analysts write functional requirements under an epic of the same project (title ≤ 200; description and acceptance criteria ≤ 4000 each; priority), numbered `REQ-01`, …, and edit, move between epics, archive or restore them. QA cannot archive a requirement (`403`). The list filters by epic, priority, derived status, text in code or title, and archived state; each requirement page shows its status and acceptance criteria.
- **Requirement detail:** Each requirement page also lists the test cases linked to it, with each test's latest status, and the sprints it is planned into.
- **Test cases:** Managers and QA write test cases (title ≤ 200; preconditions and test data ≤ 4000), numbered `TC-01`, …, and link each to any number of active requirements of the same project (a link to a requirement archived later is kept). A test case has ordered steps (action ≤ 2000 required, expected result ≤ 2000, at most 50 steps) that can be added, edited, deleted and moved up or down. A copy duplicates the steps and links under a new code with a chosen title (empty means the source title). Archiving a test case removes it from its requirements' status and blocks edits (`409`) until it is restored. The list filters by linked requirement, text in code or title, and archived state.
- **Sprints:** The manager creates sprints (name ≤ 120, goal ≤ 2000), numbered `SP-01`, …, and adds or removes active requirements. A sprint moves only forward: planned → active → closed, recording the start and close times; asking for the state it already has changes nothing, so a repeated post is harmless. A project has at most one active sprint (`422` otherwise; PostgreSQL enforces it with a partial unique index). A closed sprint cannot change (`409`).
- **Test runs:** Managers and QA start a run of an active test case that has at least one step. The run copies the steps, so later step edits never rewrite recorded results; runs are numbered per test case (`TC-01 #1`, `#2`, …). For each step QA records an outcome (`passed`, `failed`, or back to `not_run`) and a note (≤ 2000), stored with who recorded it and when. Only the newest run of a test case accepts results; older runs are read-only history (`409`).
- **Derived status:** A run's status follows the course rules: any failed step fails it, all passed steps pass it, otherwise it has not run. A test case's status is its newest run's status. A requirement's status comes from the newest status of each active linked test case: any failed test fails it, all passed tests verify it, otherwise it waits for tests. Status is computed on every read, so a recorded result shows everywhere at once.
- **Sprint board:** Each sprint has a board that groups its requirements into waiting, failed and verified columns; `/tracker/projects/{project}/board` opens the active sprint (or else the newest one). The page polls `GET /api/v1/projects/{project}/sprints/{sprint}/board` every 5 seconds and redraws the columns when anything changed, announcing moved requirements to screen readers. Without JavaScript the board still renders and updates on reload.
- **History:** Each test case lists its runs newest first with who started them, when, step counts and status; each requirement lists the runs of its linked test cases as its verification history; each run shows every step's result, note, recorder and time.
- **JSON API:** `GET /api/v1/projects/{project}/requirements` returns the filtered list (`{"requirements": [...]}`, never `null`); `DELETE /api/v1/projects/{project}/requirements/{requirement}` archives the requirement (`204`); `GET /api/v1/projects/{project}/sprints/{sprint}/board` returns the board (`{"sprint", "columns": [{"status", "label", "requirements"}], "total"}`, empty columns as `[]`). Errors are JSON `{"error": code, "message": text}` with the same statuses as the pages (`401`, `403`, `404`, `409`, `422`).
- **Access:** Pages list and show only projects the user belongs to. A non-member or an unknown project id gets `404`; a role that may not perform an action gets `403`; an unauthenticated request with SSO on gets `401`.
- **Validation:** Invalid input re-renders the page with `422`, the user's input, and a localized message next to the field. Successful form posts redirect with `303` (post/redirect/get).
- **Storage:** With `DATABASE_URL` set, data lives in PostgreSQL via `pgx/v5` (`pgxpool`, at most 10 connections). Numbered SQL migrations are embedded in the binary and applied at startup inside a transaction each, under a PostgreSQL advisory lock so concurrent replicas do not race; startup waits up to 60 s for the database. Without it, an in-memory store is used and `/app` says so. `DATABASE_URL` MUST never be logged or rendered.
- **CSRF:** State-changing requests pass through Go's `http.CrossOriginProtection`, which rejects cross-site form posts with `403`.

---

## 4. Non-Functional, Security & Platform Requirements

### 4.1 Runtime, Concurrency & Observability
- **Go Target Version:** `go.mod` MUST target **`go 1.26`** to match the `golang:1.26-alpine` container builder. Do not use APIs newer than Go 1.26.
- **Dependencies:** Standard library first. The only third-party module is `github.com/jackc/pgx/v5` (MIT) for PostgreSQL, with its transitive modules pinned in `go.sum`. Any further dependency needs the user's approval first.
- **Port:** Listen on `PORT` environment variable (default `8080`).
- **12-Factor Configuration:** All configuration comes from environment variables. No secrets in source code, templates, tests, or `Dockerfile`.
- **Stateless Execution:** Keep zero mutable state on container-local disk. Embed templates and static assets via `//go:embed` so the runtime image contains only the compiled binary.
- **Graceful Shutdown:** Handle `SIGTERM` (and `SIGINT`) via `signal.NotifyContext` and shut down `http.Server` cleanly within a **20-second timeout**.
- **Server & Client Timeouts:** Configure explicit `http.Server` timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`) and bounded request contexts on all outbound LLM/mail/SSO calls.
- **Structured Logging:** Emit structured JSON logs to `stdout` using `log/slog` (`InfoContext` / `ErrorContext`), capturing method, route pattern, status, and duration without logging PII, tokens, or secret values.

### 4.2 Security Boundaries (STRIDE)
- **Trust Boundaries:** Untrusted inputs enter via HTTP query parameters (`?lang`), cookies, `POST /chat`, `POST /mail` and `POST /tracker/*` form bodies, tracker path ids, and `/login` redirect targets. Tracker SQL MUST use parameterized queries only. Outbound integration URLs (`VK_LLM_*`, `VK_AUTH_URL`, `VK_MAIL_*`) MUST originate solely from trusted environment variables (prevent SSRF).
- **XSS & Content Security:** Render all HTML via `html/template` auto-escaping. Set security headers including `Content-Security-Policy: default-src 'self'` (also enforcing zero-CDN compliance), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: strict-origin-when-cross-origin`.
- **Input & Resource Limits:** Wrap `POST` request bodies with `http.MaxBytesReader`, bound outbound response reads with `io.LimitReader`, and validate redirect paths as relative local paths only.
- **Cookies & Crypto:** Set `HttpOnly` and `SameSite=Lax` (plus `Secure` over HTTPS) on auth/session cookies; use `crypto/rand` for any tokens/nonces and `crypto/subtle.ConstantTimeCompare` for secret comparisons.
- **Error Privacy:** Return generic, localized user-facing error messages; log technical details server-side once.

### 4.3 Repository Hygiene & Container Specification
- **VibeHub Sync:** Read `AGENTS.md` first and keep `PRODUCT.md`, `REQUIREMENTS.md`, and `docs/*` synchronized with code changes.
- **Reference-Only Samples:** Use `.vibehub/samples/go-stdlib` only as reference; NEVER `COPY` from it in the `Dockerfile`.
- **`.gitignore`:** MUST exclude `.env*`, `.local.env`, compiled binaries, and coverage files.
- **`.dockerignore`:** MUST exclude `.git`, `.env*`, `.vibehub/samples/`, and `*.md`.
- **Hardened Multi-Stage `Dockerfile`:**
  1. Builder stage: `golang:1.26-alpine`
  2. Runtime stage: pinned `alpine:3.21`, with `apk upgrade --no-cache` so 3.21 security fixes ship even before the base tag is refreshed (the VibeHub image scan blocks HIGH CVEs)
  3. Copy `go.mod` and `go.sum` (and run `go mod download`) **before** copying source files
  4. Compile static binary (`CGO_ENABLED=0`)
  5. Run as the dedicated non-root `nonroot` user and group (`USER 65532:65532`), never UID or GID `0`
  6. Declare `EXPOSE 8080`
  7. Define `HEALTHCHECK` probing `/healthz`

---

## 5. Verification & VibeHub Delivery Gates

Before any commit, push, build, or deploy:
1. Run `go vet ./...` and `go test -race ./...` (plus `golangci-lint run ./...` and `govulncheck ./...` when available) with zero failures.
2. Start the server locally, verify `GET /healthz` and `GET /readyz` return HTTP `200` via `curl`, then stop the server cleanly. PostgreSQL store changes also need `go test -tags=integration ./internal/store/postgres/...` against a disposable database (CI runs it).
3. Ask the user for explicit approval before every commit, push, build, or deploy.
4. Trigger VibeHub builds via VibeHub MCP tools, poll until `data.phase` is terminal, inspect build logs for all `FINDING` lines, resolve any findings, and deploy only after user approval.
5. Never print tokens or the contents of `.local.env`.
6. GitHub Actions (`.github/workflows/ci.yml`, `codeql.yml`) MUST stay green on `main`: race-enabled shuffled tests on Go `1.26` and stable, golangci-lint, govulncheck, PostgreSQL integration tests, a Docker build with `/healthz` and `/readyz` probes, and CodeQL. Actions are pinned by commit SHA with read-only default permissions.

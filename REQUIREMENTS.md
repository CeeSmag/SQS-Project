# Software Requirements Specification (SRS)
## CEE Tracker

**Technology Stack:** Go `1.26` web application (standard library first)  
**Target Platform:** VibeHub  
**Source Specifications:** the CENG413 term project brief `TermProject.pdf` in `teacher-docs/` (tracker, `FR-nn`) and `sample-prompt.md` (site shell, `SH-nn`)

---

## 1. Project Overview

CEE Tracker is a tracker for requirements, sprints and tests, built in Go and packaged as a stateless container for **VibeHub**. Project managers, analysts and QA share one live picture of what is verified: a requirement's status comes from the results of the tests linked to it. The home page at `/`, one brief per project, is the centre of the app; an AI assistant, a contact form and a system status page sit beside the tracker.

---

## 2. Look, Feel & Frontend Requirements

| ID | Requirement | Acceptance Criteria |
|---|---|---|
| **UI-01** | **Bilingual Support (TR Default, EN Optional)** | Site renders in **Turkish (`tr`)** by default. Users can switch between `tr` and **English (`en`)** via a query parameter (`?lang=en` / `?lang=tr`) or cookie. Query parameter selection persists in a cookie for subsequent requests; invalid values fall back to `tr`. |
| **UI-02** | **Neutral Palette, One Blue Accent** | Neutral grays with one blue accent (`#2563EB` light, `#336BE0` dark). Green, gray and red mean verified, waiting and failed; amber marks a warning or a missing configuration. Blue, violet and teal tints on the initials mark the three project roles, always beside the role's name. Colors are flat and opaque: no gradients, glows, soft shadows, blur, translucency, or `color-mix`. All text meets WCAG AA contrast (4.5:1). Every CSS color literal lives in the theme tokens (enforced by `web/embed_test.go`). |
| **UI-03** | **App Shell With Sidebar** | Signed-in pages show a left sidebar: the CEE Tracker mark, Home, "Your projects" (up to 8 active projects and a link to all), then AI assistant, Contact and System status, the language and theme switches, and the user's initials, name and a sign-out button. The open project lists its pages under its name (Overview, Requirements, Test cases, Sprints, Board, Members with the number of people, and Settings for the manager), and the user's role in it appears under their name. Sign-in and sign-up pages show no sidebar. |
| **UI-04** | **CEE Tracker Mark** | The only logo is the original CEE Tracker mark (`favicon.svg`, a blue tile with a check mark), used as favicon, in the sidebar and in the top bar. No university name, emblem or disclaimer appears anywhere (enforced by `TestAssets_NoUniversityBranding` and the dashboard test). |
| **UI-05** | **Home Page: One Brief per Project** | `/` shows every active project of the user as a brief that answers three questions: **what it is** (name, description), **how it stands** (a sentence such as "Needs work: 1 requirement failed", a three-colour bar, the counts in words, the running sprint with a link to its board) and **who works on it** (number of members, each with their role), plus **what to do next**: up to 3 steps, each a failed requirement with its failing step, a requirement without a test case, a test that never ran, or a run left unfinished. Projects with a failure come first. A user with no projects sees "Create your first project". The project overview shows the same brief with up to 6 steps and the epics. |
| **UI-06** | **Sign-in Intro** | The sign-in and sign-up pages put the form beside a short CEE Tracker intro with three points: requirements, tests and sprints; status from test results; the live board and roles. |
| **UI-07** | **Progress Bars Without Inline Styles** | Sprint progress bars are SVGs whose segment widths are attributes, so the strict CSP (`style-src 'self'`) needs no exception. |
| **UI-08** | **Self-Hosted Fonts & Zero CDNs** | Self-host **Red Hat Display** and **Red Hat Text** font files from local static assets via `@font-face`. External CDNs are strictly forbidden across all HTML, CSS, and JS assets. |
| **UI-09** | **Quiet Footer** | Every page ends with one line: the product name and its stack. |
| **UI-10** | **Responsive Navigation & Theming** | At `<= 880px` the sidebar folds into a menu button that opens the same links in a native `popover`, without JavaScript. Surfaces follow `prefers-color-scheme` (light/dark). A sun/moon switch beside the language switch lets visitors force light or dark via `?theme=light` / `?theme=dark`; the choice persists in a `theme` cookie, invalid values are ignored, and with no stored choice the OS preference applies. The switch works without JavaScript and the server renders `data-theme`, so there is no flash of the wrong theme. Transitions are disabled under `prefers-reduced-motion: reduce`. |
| **UI-11** | **Localized Copy Only** | All visible labels (including ARIA labels and button states) come from the `i18n` bundle; templates and JavaScript contain no hard-coded Turkish or English copy. Both bundles must be complete and the same shape (enforced by `TestGet_BundlesAreComplete`). |
| **UI-12** | **Cache-Safe Assets** | CSS, JS, and images are referenced with a content-hash query (`?v=<hash>`) so cached copies are replaced on every deploy that changes them. |
| **UI-13** | **Members Page** | `/tracker/projects/{project}/members` is open to every member. It groups people by role, says in one sentence what each role may do, and shows a role nobody has yet. The manager adds people, changes roles and removes them there; the last manager cannot be changed or removed, and the page says why. |
| **UI-14** | **Feedback and Confirmations** | Every successful change is confirmed by a one-time message on the next page. Removing or archiving asks first, in place. A rejected form reopens with the typed text and the focus on the faulty field. Leaving a page with unsaved text asks first (JavaScript only). Error pages say what happened and link back. |

---

## 3. Functional Requirements

All routes use Go 1.22+ method-aware `http.ServeMux` patterns (e.g., `GET /`, `POST /chat`) and return `405 Method Not Allowed` for unsupported methods.

### 3.1 Tracker: required features (`FR-01` … `FR-24`)
The CENG413 term project (`TermProject.pdf`) is a tracker for requirements, sprints and tests under `/tracker/...`, with a JSON API under `/api/v1/projects/...`. The brief groups its 24 required features into five blocks; each block below lists them in the brief's order. Traceability runs epic → requirement → test case → step → result.

#### Project and epic (`FR-01` … `FR-04`)
| ID | Feature | Acceptance Criteria |
|---|---|---|
| **FR-01** | **Create a project** | Any signed-in user creates a project (name ≤ 120 characters, description ≤ 2000) and becomes its project manager. |
| **FR-02** | **Edit a project** | The manager edits the name and description. |
| **FR-03** | **Archive a project** | The manager archives or restores the project. An archived project stays readable; every change answers `409` until it is restored. |
| **FR-04** | **Epics with priority** | The manager writes epics (title ≤ 120, description ≤ 2000, priority `critical`/`high`/`medium`/`low`), numbered per project `EP-01`, `EP-02`, …, and edits, archives or restores them. New requirements cannot be filed under an archived epic. |

#### Requirements (`FR-05` … `FR-08`)
| ID | Feature | Acceptance Criteria |
|---|---|---|
| **FR-05** | **Create a requirement** | Managers and analysts write functional requirements under an active epic of the same project (title ≤ 200; description and acceptance criteria ≤ 4000 each; priority), numbered `REQ-01`, `REQ-02`, …. |
| **FR-06** | **Edit a requirement** | Managers and analysts edit a requirement, move it to another epic, and archive or restore it. |
| **FR-07** | **Filter requirements** | The list filters by epic, priority, derived status, text in code or title, and archived state. |
| **FR-08** | **See linked tests** | Each requirement page shows its acceptance criteria, its derived status, the test cases linked to it with each test's latest status, and the sprints it is planned into. |

#### Test cases (`FR-09` … `FR-13`)
| ID | Feature | Acceptance Criteria |
|---|---|---|
| **FR-09** | **Create a test case** | Managers and QA write test cases (title ≤ 200; preconditions and test data ≤ 4000 each), numbered `TC-01`, `TC-02`, …, and edit, archive or restore them. Archiving removes the test case from its requirements' status and blocks edits (`409`) until it is restored. The list filters by linked requirement, text in code or title, and archived state. |
| **FR-10** | **Link to requirements** | A test case links to any number of active requirements of the same project. A link to a requirement archived later is kept. |
| **FR-11** | **Ordered steps** | A test case has ordered steps (action ≤ 2000 and required, expected result ≤ 2000, at most 50 steps) that can be added, edited and deleted. |
| **FR-12** | **Reorder steps** | A step moves up or down; positions stay contiguous from 1. |
| **FR-13** | **Copy a test case** | A copy duplicates the steps and links under a new code with a chosen title (empty means the source title). |

#### Sprint (`FR-14` … `FR-17`)
| ID | Feature | Acceptance Criteria |
|---|---|---|
| **FR-14** | **Create a sprint** | The manager creates sprints (name ≤ 120, goal ≤ 2000), numbered `SP-01`, `SP-02`, …, and edits them. |
| **FR-15** | **Add requirements** | The manager adds active requirements of the same project to a sprint. |
| **FR-16** | **Remove requirements** | The manager removes requirements from a sprint. |
| **FR-17** | **Sprint states** | A sprint moves only forward: planned → active → closed, recording the start and close times. Asking for the state it already has changes nothing, so a repeated post is harmless. A project has at most one active sprint (`422` otherwise; PostgreSQL enforces it with a partial unique index). A closed sprint cannot change (`409`). |

#### Execution and live status (`FR-18` … `FR-24`)
| ID | Feature | Acceptance Criteria |
|---|---|---|
| **FR-18** | **Start a test run** | Managers and QA start a run of an active test case that has at least one step. The run copies the steps, so later step edits never rewrite recorded results. Runs are numbered per test case (`TC-01 #1`, `#2`, …). |
| **FR-19** | **Record step results** | For each step QA records an outcome (`passed`, `failed`, or back to `not_run`) and a note (≤ 2000), stored with who recorded it and when. Only the newest run of a test case accepts results; older runs are read-only history (`409`). |
| **FR-20** | **Derived test status** | A run fails when any step failed, passes when all steps passed, and has otherwise not run. A test case's status is its newest run's status. |
| **FR-21** | **Derived requirement status** | A requirement's status comes from the newest status of each active linked test case: any failed test fails it, all passed tests verify it, otherwise it waits for tests. Status is computed on every read, so a recorded result shows everywhere at once. |
| **FR-22** | **Sprint board** | Each sprint has a board that groups its requirements into waiting, failed and verified columns. `/tracker/projects/{project}/board` opens the active sprint, or else the newest one. Without JavaScript the board still renders and updates on reload. |
| **FR-23** | **Live board** | The board page polls `GET /api/v1/projects/{project}/sprints/{sprint}/board` every 5 seconds, redraws the columns only when something changed, and announces moved requirements to screen readers. It pauses while the tab is hidden and backs off, then stops, after repeated errors. |
| **FR-24** | **History** | Each test case lists its runs newest first with who started them, when, step counts and status. Each requirement lists the runs of its linked test cases as its verification history. Each run shows every step's result, note, recorder and time. |

### 3.2 Tracker: optional features
| ID | Feature | State | Acceptance Criteria |
|---|---|---|---|
| **OPT-01** | **Roles and permissions** | Implemented | Sign-in with the app's own accounts (email and password, `SH-05`) and one role per project member (see the matrix below). A QA analyst cannot archive (delete) a requirement: the page and the API answer `403`. |
| **OPT-02** | **Evidence attachments** | Not implemented | — |
| **OPT-03** | **AI features** | Not implemented | — |

- **Users:** Anyone can create an account at `/signup` with a name, email and password; a new account sees no project until a manager adds it, or until it creates its own. Each account gets a random `user_key` (`acct-…`). With VibeHub SSO instead, `/auth/callback` records the SSO `user_key`, email and name. With `AUTH_MODE=off` (local development only), every visitor acts as the single local user `local`.
- **Members:** The manager adds a user who has an account (or has signed in through SSO once), by email (case-insensitive) or `user_key`, with a role; changes a member's role; or removes a member. The last manager can be neither removed nor demoted.
- **Roles:** Each project member has exactly one role: project manager (`pm`), analyst (`analyst`) or QA (`qa`). Every member may read everything in the project. Changes are allowed by role:

  | Change | pm | analyst | qa |
  |---|---|---|---|
  | Edit, archive or restore the project; add, re-role or remove members (FR-02, FR-03) | ✓ | | |
  | Create, edit, archive or restore epics (FR-04) | ✓ | | |
  | Create, edit, archive or restore requirements (FR-05, FR-06) | ✓ | ✓ | |
  | Test cases, steps, links and copies (FR-09 … FR-13) | ✓ | | ✓ |
  | Sprints, their states and their requirements (FR-14 … FR-17) | ✓ | | |
  | Start test runs and record step results (FR-18, FR-19) | ✓ | | ✓ |

### 3.3 Tracker: rules for every feature
- **Access:** Pages list and show only projects the user belongs to. A non-member or an unknown project id gets `404`; a role that may not perform an action gets `403`; an unauthenticated request with sign-in on gets `401` (page loads go to `/login`).
- **Validation:** Invalid input re-renders the page with `422`, the user's input, and a localized message next to the field. Successful form posts redirect with `303` (post/redirect/get).
- **JSON API:** `GET /api/v1/projects/{project}/requirements` returns the filtered list (`{"requirements": [...]}`, never `null`); `DELETE /api/v1/projects/{project}/requirements/{requirement}` archives the requirement (`204`); `GET /api/v1/projects/{project}/sprints/{sprint}/board` returns the board (`{"sprint", "columns": [{"status", "label", "requirements"}], "total"}`, empty columns as `[]`). Errors are JSON `{"error": code, "message": text}` with the same statuses as the pages (`401`, `403`, `404`, `409`, `422`).
- **Storage:** With `DATABASE_URL` set, data lives in PostgreSQL via `pgx/v5` (`pgxpool`, at most 10 connections). Numbered SQL migrations are embedded in the binary and applied at startup inside a transaction each, under a PostgreSQL advisory lock so concurrent replicas do not race; startup waits up to 60 s for the database. Without it, an in-memory store is used and `/app` says so. `DATABASE_URL` MUST never be logged or rendered.
- **CSRF:** State-changing requests pass through Go's `http.CrossOriginProtection`, which rejects cross-site form posts with `403`.
- **Times:** Pages show times in Istanbul time (`Europe/Istanbul`), whatever the server clock's zone; `<time datetime>` attributes and the JSON API stay in UTC. Counts read naturally in each language ("1 test", "2 tests"; Turkish "1 test", "2 test").

### 3.4 App routes around the tracker (`SH-01` … `SH-06`)
The site shell around the tracker, from `sample-prompt.md`.

#### `SH-01` — Home (`GET /`)
- Signed in: renders the home page (UI-05) from `tracker.Service.Dashboard`. Signed out: browsers are redirected to `/login?next=/`; other clients get `401`. Any other unmatched path answers `404`. After sign-up and by default after sign-in, users land here.

#### `SH-02` — AI Chat (`GET /chat`, `POST /chat`)
- Integrates with the VibeHub AI gateway when `VK_LLM_BASE_URL` / `VK_LLM_API_KEY` are injected. The request goes to `<base>/v1/chat/completions`, and the model MUST come from `VK_AVAILABLE_LLM_MODELS` when that list is set (`LLM_MODEL` is honoured only if allowed).
- **Configured:** Validates non-empty bounded prompt input, forwards the request using `VK_LLM_*` with a bounded `context.Context` timeout, and renders the escaped response safely.
- **Unconfigured:** When required `VK_LLM_*` variables are missing, the page MUST NOT crash; it renders cleanly with `"AI not configured"` and disables or guards chat submission.

#### `SH-03` — Contact Form (`GET /mail`, `POST /mail`)
- Provides a contact form sent through the VibeHub mail gateway (`POST $VK_MAIL_API_URL` with `Authorization: Bearer $VK_MAIL_TOKEN`) to the `CONTACT_EMAIL` inbox.
- **Configured:** Validates sender name, email address, subject, and message body with bounded lengths, posts `{to, subject, text}` (no `from`; the gateway picks the sender) with a request timeout, and returns clear status feedback without leaking internal errors, the token, or the gateway address.
- **Unconfigured:** When `VK_MAIL_API_URL`, `VK_MAIL_TOKEN` or `CONTACT_EMAIL` is missing, the page MUST NOT crash; it renders the contact form as disabled.

#### `SH-04` — System Status (`GET /app`)
- Lists linked platform components detected solely by environment variable **presence** (non-empty value):
  - `DATABASE_URL`
  - `REDIS_URL`
  - `RUSTFS_*`
  - *(Optional integration presence such as `VK_LLM_*`, `VK_MAIL_*`, `VK_AUTH_*` MAY also be shown as configured / not configured.)*
- **Zero Secret Disclosure:** Display only presence status (`Configured` / `Not configured`). NEVER render, partially mask, echo, or log secret values, URLs with credentials, or tokens.

#### `SH-05` — Sign-in (`GET`/`POST /login`, `GET`/`POST /signup`, `GET /auth/callback`, `POST /logout`)
The university's VibeHub setup has no SSO provider, so the app has its own accounts. `AUTH_MODE` picks the mode: `password` (the default), `sso` (the default when `VK_AUTH_URL` and `VK_AUTH_PATH` are injected), or `off`. Any other value stops startup.

- **Built-in accounts (`AUTH_MODE=password`, default):**
  - `/signup` takes a name (1–80 characters), an email (a plain address, at most 254 bytes, stored lower-case, one account per email) and a password (8–128 characters), then signs the browser in and opens `/tracker`. Invalid input re-renders the form with `400` and a localized message; a registered email answers `409`.
  - `/login` takes email and password and returns to the allowlisted `next` page. A wrong password and an unknown email give the same `401` message and take the same time. After 5 failures for one email within 15 minutes, that email is refused with `429` until the window ends (counted in process memory; the service runs one replica).
  - Passwords are stored only as salted PBKDF2-HMAC-SHA256 hashes (600,000 iterations, standard library `crypto/pbkdf2`) and compared in constant time.
  - A session is a random 256-bit token in an HttpOnly, SameSite=Lax cookie (`tracker_session`, Secure over HTTPS, 12-hour lifetime). The database stores only its SHA-256, so sessions survive restarts and redeploys and need no signing secret. `POST /logout` deletes the session; `GET /logout` signs nobody out, so other sites cannot end a session.
  - The sign-in and sign-up posts pass the same cross-site check as every other form.
- **VibeHub SSO (`AUTH_MODE=sso`), following the VibeHub login proxy protocol:**
  - `/login` redirects to `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/login?return_to=<VK_APP_URL>/auth/callback?next=<page route>`; `next` is reduced to an allowlisted page route (`/`, `/chat`, `/mail`, `/app`, `/tracker`; anything else becomes `/`), so the post-login redirect can never leave the site.
  - `/auth/callback` exchanges the one-time `?code=` at `…/token` and creates an HMAC-signed, HttpOnly, SameSite=Lax session cookie keyed on `user_key` (12-hour lifetime), then redirects to `next` without the code. A rejected code (400/410) restarts login; proxy failures answer 502.
  - Request headers such as `X-Forwarded-User` MUST NOT be trusted; only a valid signed session counts.
  - Unauthenticated page loads redirect to `/login`; other requests get `401`. Probes, `/static/` and the login routes stay open.
  - `/logout` clears the session and redirects to `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/logout?return_to=<VK_APP_URL>/`.
  - `SESSION_SECRET` (≥ 32 bytes) signs sessions so replicas share them; when unset, a random per-process key is used and a warning is logged.
- **Off (`AUTH_MODE=off`, local development only):** no auth middleware; `/login` and `/logout` redirect to `/`, and `/signup` answers `404`.
- **Every mode:** Unauthenticated page loads redirect to `/login?next=…`; other requests get `401`. Probes, `/static/` and the sign-in routes stay open. Request headers are never proof of identity.

#### `SH-06` — Health & Readiness Probes (`GET /healthz`, `GET /readyz`)
- `/healthz` MUST always return HTTP `200 OK`. `/readyz` MUST return `200 OK` when the service can answer, and `503 Service Unavailable` (`{"status":"unavailable"}`) when the tracker database does not answer a ping within 800 ms. Without `DATABASE_URL`, `/readyz` always returns `200`.
- Both endpoints MUST be registered on the root mux **before** any authentication middleware so platform liveness and readiness probes always succeed regardless of the sign-in mode.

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
- **Trust Boundaries:** Untrusted inputs enter via HTTP query parameters (`?lang`), cookies, `POST /chat`, `POST /mail`, `POST /login`, `POST /signup` and `POST /tracker/*` form bodies, tracker path ids, and `/login` redirect targets. Tracker SQL MUST use parameterized queries only. Outbound integration URLs (`VK_LLM_*`, `VK_AUTH_URL`, `VK_MAIL_*`) MUST originate solely from trusted environment variables (prevent SSRF).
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
- **Resource Limits:** The VibeHub service MUST run with CPU and memory limits. They are set on the platform; the current values are in [docs/architecture.md](./docs/architecture.md#stateless-container-design).

---

## 5. Verification & VibeHub Delivery Gates

Before any commit, push, build, or deploy:
1. Run `go vet ./...` and `go test -race ./...` (plus `golangci-lint run ./...` and `govulncheck ./...` when available) with zero failures.
2. Start the server locally, verify `GET /healthz` and `GET /readyz` return HTTP `200` via `curl`, then stop the server cleanly. PostgreSQL store changes also need `go test -tags=integration ./internal/store/postgres/...` against a disposable database (CI runs it).
3. Ask the user for explicit approval before every commit, push, build, or deploy.
4. Trigger VibeHub builds via VibeHub MCP tools, poll until `data.phase` is terminal, inspect build logs for all `FINDING` lines, resolve any findings, and deploy only after user approval.
5. Never print tokens or the contents of `.local.env`.
6. GitHub Actions (`.github/workflows/ci.yml`, `codeql.yml`, `secrets.yml`) MUST stay green on `main`: race-enabled shuffled tests on Go `1.26` and stable, golangci-lint, govulncheck, PostgreSQL integration tests, a Docker build with `/healthz` and `/readyz` probes, CodeQL, and a gitleaks secret scan of every commit in the history. Actions are pinned by commit SHA with read-only default permissions.

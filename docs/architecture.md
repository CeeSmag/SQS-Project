# Architecture Overview

## Layered Package Structure

```text
cmd/server/         -> Composition root: config load, slog JSON logger, DI wiring, SIGTERM (20s) shutdown
internal/config/    -> Typed env-var loading & presence-only Component status (zero secret retention in UI)
internal/i18n/      -> Turkish (default) and English catalog, query/cookie resolution
internal/theme/     -> light/dark choice from ?theme= or the theme cookie (unset = follow the OS)
internal/account/   -> Built-in sign-in: accounts, PBKDF2 password hashes, database sessions, failed-sign-in lockout, Store interfaces
internal/account/accounttest/ -> Account store contract tests shared by both stores
internal/service/   -> VibeHub integrations: ChatService (AI gateway, VK_LLM_*), MailService (mail gateway, VK_MAIL_*), AuthService (login proxy, VK_AUTH_*); PasswordAuth (session cookie for the built-in accounts)
internal/tracker/   -> Tracker domain: types, roles, validation, status rules, Service (permission checks), Store interfaces
internal/tracker/trackertest/ -> Store contract tests shared by every Store implementation
internal/store/memory/   -> In-memory tracker and account Store (tests, and local runs without DATABASE_URL)
internal/store/postgres/ -> pgxpool tracker and account Store, embedded numbered SQL migrations applied at startup
internal/handler/   -> Thin HTTP handlers consuming small interfaces (ChatClient, MailSender, AuthProvider, AccountProvider, Tracker, ReadinessChecker)
internal/server/    -> Go 1.22+ ServeMux routing, security headers, logging, panic recovery, sign-in middleware (AuthGate)
web/                -> Embedded html/template views and self-hosted fonts/CSS/JS/SVGs (//go:embed)
```

## Request Pipeline & Probe Ordering

```text
Incoming HTTP Request
  └─▶ recoverMiddleware (catches panics, logs once, returns 500)
        └─▶ loggingMiddleware (structured JSON slog with method/path/status/duration_ms)
              └─▶ securityHeadersMiddleware (CSP default-src 'self', nosniff, DENY, Referrer-Policy)
                    └─▶ http.CrossOriginProtection (cross-site POST/PUT/DELETE → 403; GET/HEAD pass)
                    └─▶ root http.ServeMux
                          ├── GET /healthz         ──▶ 200 OK (bypasses auth)
                          ├── GET /readyz          ──▶ 200, or 503 when the tracker database does not answer (bypasses auth)
                          ├── GET /static/*        ──▶ embedded self-hosted assets
                          ├── GET/POST /login, /signup, POST /logout ──▶ sign-in routes
                          ├── GET /auth/callback   ──▶ SSO only: one-time code → signed session cookie
                          └── /                    ──▶ authMiddleware unless AUTH_MODE=off
                                                        (AuthGate.Authenticate once per request;
                                                        page loads → /login, other requests → 401)
                                                        └── appMux (/, /chat, /mail, /app, /tracker…)
```

## Tracker

- `tracker.Service` is the only way handlers reach tracker data. Every call takes an `Actor` (the signed-in `user_key`, or `tracker.LocalUserKey` when login is off) and checks membership first: a non-member gets `ErrNotFound`, so project ids do not reveal which projects exist; a member whose role may not act gets `ErrForbidden`. Handlers map these to `404` and `403`, `ValidationError` to `422`, and anything else to a logged `503`.
- The status rules live in `tracker/status.go` as pure functions: any failed step fails a test, all passed steps pass it, otherwise it has not run; any failed test fails a requirement, all passed tests verify it, otherwise it is waiting.
- `tracker.Store` is defined next to its consumer. `store/memory` and `store/postgres` both pass the same contract suite (`trackertest.StoreContract`); the postgres run needs `-tags=integration` and `TEST_DATABASE_URL`, and uses a throwaway schema per test.
- `store/postgres` embeds `migrations/NNNN_label.up.sql`. At startup `postgres.Open` waits up to 60 s for the database, takes a PostgreSQL advisory lock, and applies each missing version in its own transaction, recording it in `schema_migrations`. Queries are parameterized; `pgx.ErrNoRows` becomes `tracker.ErrNotFound`.
- `cmd/server` picks the store: PostgreSQL when `DATABASE_URL` is set, otherwise memory with a startup warning. The database URL is never logged; a parse failure reports only `ErrInvalidURL`.
- The role matrix lives in `tracker.Role.Permissions`; `Service` checks it on every change, and pages use the same value only to hide forms a role cannot use. Archived projects and test cases refuse changes with `ErrArchived` (`409`); closed sprints refuse them with `ErrClosed`, and superseded runs with `ErrSuperseded` (both `409`).
- Per-project codes (`EP-01`, `REQ-01`, `TC-01`, `SP-01`) come from a `seq` column. PostgreSQL hands it out inside a transaction that first locks the project row (`SELECT … FOR UPDATE`), so concurrent creates never share a number. Composite foreign keys on `project_id` keep a requirement inside its epic's project, and keep both ends of every test case link and sprint item inside one project.
- A test case, its steps and its links are written in one transaction. Steps are stored as positions 1..n; every step edit rewrites the whole list (at most 50 rows) after locking the test case row, so concurrent edits cannot leave gaps. One active sprint per project is enforced twice: the service checks first for a clear message, and a partial unique index (`sprints_one_active_idx`) catches a race, which the store maps to the same `ValidationError`.
- Requirement status is derived on read (`service_status.go`): each active linked test contributes its newest run's status (`DeriveTestStatus` over the run's steps), then `DeriveRequirementStatus` applies; a test that never ran counts as not run. Nothing caches a status, so a result QA records shows on the next read of any page or the board.
- A test run copies its test case's steps into `run_steps` when it starts, so results always refer to the steps QA actually executed. Run numbers come from `max(seq)+1` per test case under the project row lock. Only the newest run accepts results (`ErrSuperseded`, `409`).
- The sprint board is server-rendered, then `web/static/js/board.js` polls the board JSON every 5 seconds (backing off after errors, pausing while the tab is hidden, stopping on `401`/`403`/`404`). It redraws only when the JSON changed and builds cards with `textContent`, so titles cannot inject markup; the script is same-origin, so the `default-src 'self'` CSP stays unchanged. Polling keeps the app stateless: no open connections or server-side subscriptions to share between replicas.
- The dashboard (`service_dashboard.go`, `Service.Dashboard`) walks the actor's active projects and reuses the same helpers as the pages (`requirementItems`, `runSummaries`), so its counts follow the same status rules as the lists and the board. It adds no store method and no SQL: about a dozen store calls per project, which is fine at course scale. A future store method such as `RecentRuns(userKey, limit)` would be the first optimisation.
- Stores return whole project lists and the service filters and joins in Go. Project sizes in this course are small, and it keeps both stores simple and identical.
- `handler.RegisterTrackerRoutes` owns the tracker route table, so handler tests drive the real routes. Form actions are POSTs that answer `303` on success; a `ValidationError` re-renders the page with `422`, keeping the input (`formState`). The JSON API under `/api/v1/` reuses the same service calls and status mapping and answers errors as `{"error","message"}`.
- Times are stored in UTC and the container clock runs on UTC. Templates print them through `localTime` / `localDate` in `handler.Deps.Location`, which `cmd/server` sets to `Europe/Istanbul`; the zone database is embedded with `time/tzdata` because the Alpine runtime image has no zoneinfo files. The board's "updated" clock is drawn by `board.js` in the browser's own zone.
- Users are rows of the `users` table. Built-in accounts are created there at sign-up with a password hash, so a manager can add them by email at once. With SSO, `AuthService.CompleteLogin` returns the identity and the callback upserts it; a failed upsert is logged and does not block sign-in.

### Feature map

| Block (REQUIREMENTS.md) | Service (`internal/tracker`) | Handlers (`internal/handler`) | Tests |
|---|---|---|---|
| Project and epic, `FR-01` … `FR-04` | `service.go`, `service_requirements.go` | `tracker.go`, `tracker_requirements.go` | `service_test.go`, `service_requirements_test.go`, `tracker_test.go`, `tracker_requirements_test.go` |
| Requirements, `FR-05` … `FR-08` | `service_requirements.go`, `service_status.go` | `tracker_requirements.go`, `tracker_api.go` | `service_requirements_test.go`, `tracker_requirements_test.go`, `tracker_api_test.go` |
| Test cases, `FR-09` … `FR-13` | `service_testcases.go` | `tracker_testcases.go` | `service_testcases_test.go`, `tracker_testcases_test.go` |
| Sprint, `FR-14` … `FR-17` | `service_sprints.go` | `tracker_sprints.go` | `service_sprints_test.go`, `tracker_sprints_test.go` |
| Execution and live status, `FR-18` … `FR-24` | `service_runs.go`, `status.go`, `service_status.go`, `service_board.go` | `tracker_runs.go`, `tracker_board.go`, `web/static/js/board.js` | `status_test.go`, `service_runs_test.go`, `service_board_test.go`, `tracker_runs_test.go`, `tracker_board_test.go` |
| Dashboard, `UI-05` | `service_dashboard.go` | `dashboard.go` | `service_dashboard_test.go`, `TestHandler_Dashboard` |
| Roles, `OPT-01` | `tracker.go` (`Role.Permissions`) | every handler, through the service | `tracker_test.go` (`TestRole_Permissions`), `TestHandler_APIArchiveRequirement` |

Both stores pass the contract suite in `internal/tracker/trackertest`; `TestHandler_trackerDemoPath` drives the demo from the brief end to end (project → requirement → test → sprint → run → failed step → board).

## Sign-in

- `AUTH_MODE` (`config.AuthMode`) picks the sign-in: `password` (default), `sso` (default when `VK_AUTH_*` is injected) or `off`. `cmd/server` builds the one that is active and hands it to the server as an `AuthGate` and to the handler as `Accounts` or `Auth`.
- Built-in accounts (`internal/account`): `Service` validates sign-up input, hashes passwords with standard-library PBKDF2-HMAC-SHA256 (600,000 iterations, 16-byte salt, encoded with its work factor so it can be raised later) and compares in constant time. An unknown email is checked against a dummy hash so it takes as long as a wrong password, and both give `ErrInvalidCredentials`. Five failures for one email within 15 minutes lock it (`ErrTooManyAttempts`); the count lives in process memory, which matches the single replica.
- Sessions are random 32-byte tokens. The cookie (`tracker_session`, HttpOnly, SameSite=Lax, Secure over HTTPS) holds the token; the `sessions` table (migration `0005`) holds only its SHA-256, the user and the expiry, so a copy of the table cannot sign anyone in. Sessions survive restarts, need no secret, and `POST /logout` deletes the row. Expired rows are deleted at each sign-in.
- `service.PasswordAuth` adapts this to HTTP. The middleware calls `Authenticate` once per request and puts the user key in the request context, so later lookups in the same request do not query the database again.
- The handler finds the acting user in one place, `Handler.signIn()`: built-in accounts when configured, else enabled SSO, else nobody (then the shared `local` user acts). Page handlers (`trackerActor`) and the JSON API (`apiProject`) both go through it. Until 2026-12-12 the API read only the SSO sign-in, so with accounts it acted as `local`; `TestHandler_APIUsesAccountSignIn` now guards this.
- `store/memory` and `store/postgres` both pass `accounttest.StoreContract`. A partial unique index keeps one password account per email (`lower(email)`), and the store maps a duplicate to `ErrEmailTaken`.

### VibeHub SSO sessions

- The VibeHub edge does not authenticate requests for the app, so the app owns the session. After the login proxy returns `?code=`, `AuthService.CompleteLogin` posts it to `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/token` and stores only `user_key` and an expiry in a cookie signed with HMAC-SHA256.
- Signed cookies need no shared store: every replica with the same `SESSION_SECRET` verifies them, which keeps the service stateless. No request header is ever treated as proof of identity.
- After login the browser returns only to an allowlisted page route (`/`, `/chat`, `/mail`, `/app`, `/tracker`). `SanitizeNext` returns a constant from that list, never request text, so the redirect cannot be steered off-site; a router test keeps the list in step with the registered pages.

## Stateless Container Design

- The only state is the optional PostgreSQL database behind `DATABASE_URL`; nothing is written to container disk.
- All HTML templates, self-hosted `Red Hat Display` & `Red Hat Text` WOFF2 fonts, CSS, JS, and original SVG artwork are compiled into the Go binary via `//go:embed`.
- Multi-stage `Dockerfile` (`golang:1.26-alpine` → pinned `alpine:3.21`, packages upgraded at build time so the VibeHub image scan sees current 3.21 fixes) runs as the non-root `nonroot` user and group (`USER 65532:65532`), exposes `8080`, and probes `/healthz`.
- On VibeHub the service runs as one replica with resource limits set on the platform, not in this repository: CPU 10m requested and 300m at most, memory 175 MiB requested and 350 MiB at most (read from the running pod on 2026-12-13). VibeHub probes liveness on `/healthz` and readiness on `/readyz` every 10 seconds, each with a 1-second timeout and 3 failures allowed; the 800 ms database ping in `/readyz` fits inside that timeout.
- `SIGTERM` triggers `http.Server.Shutdown` with a 20-second deadline to drain active requests cleanly.

## Continuous Integration

- `ci.yml` mirrors the local gates (`go vet`, `go test -race`, golangci-lint, govulncheck) and adds a container check: it builds the `Dockerfile`, runs the image, and requires `200` from `/healthz` and `/readyz` and a non-zero UID. An `integration` job runs the PostgreSQL store tests against a `postgres:16-alpine` service container.
- gosec runs inside golangci-lint. Test files are excluded only for G101 (dummy secrets that prove `/app` never leaks them) and G124 (hand-built request cookies). Production suppressions are inline `//nolint:gosec` with the reason: cookie `Secure` follows the request scheme, and the SSO redirect host comes from `VK_AUTH_URL` while `next` is reduced by `SanitizeNext` to a fixed allowlist of page routes (`/`, `/chat`, `/mail`, `/app`, `/tracker`).
- `secrets.yml` scans every commit of the pushed branch with gitleaks, because a secret that was deleted later is still in the history. The binary is pinned by version and SHA-256, and `--redact` keeps a finding out of the public log. `.gitleaks.toml` adds the VibeHub token format to the default rules; `.gitleaksignore` lists two checked false positives by commit. `make secrets` runs the same scan locally.
- `codeql.yml` uploads CodeQL results to code scanning; `dependabot.yml` keeps modules, actions, and base images current, but ignores minor and major `golang`/`alpine` image bumps so the pinned `1.26` and `3.21` lines only move by a deliberate change.

## Front-End Structure

- `web/templates/layout.html` holds the app shell: a sidebar (`sidebar-body`, reused by the phone `popover` menu), a top bar used on phones and signed-out pages, and a one-line footer. The language and theme switches sit at the foot of the sidebar. Sign-in and sign-up pages, where nobody is signed in yet, get the shell without the sidebar. It also defines `brand-mark` (the CEE Tracker logo, `favicon.svg`) and an `icon` sub-template: inline 24px stroke SVGs that inherit `currentColor`. Component keys from `config` (`database`, `redis`, `rustfs`, `llm`, `mail`, `auth`) double as icon names.
- `web/static/css/main.css` uses cascade layers (`reset, base, theme, layout, components, utilities`). Design tokens live in the `theme` layer and are the only place color literals appear; light values come first; dark values apply on `:root[data-theme="dark"]` (an explicit choice rendered by the server) and, inside `prefers-color-scheme: dark`, on `:root:not([data-theme="light"])`. Both dark lists must match, which `TestAssets_DarkTokensStayInSync` checks. Components reference semantic tokens (`--surface`, `--text-muted`, `--ok-*`, `--warn-*`, `--err-*`, `--accent-soft`). Styling is flat: no smooth gradients, glows, blur, translucency, or `color-mix` (the chat dot grid is a hard-edged 1px pattern). `web/embed_test.go` enforces this: CSS colors outside the tokens, colors hard-coded in templates or JS, translucent hex, and SVG gradients, filters, or opacity all fail the build.
- JavaScript is progressive enhancement only. `board.js` polls the sprint board; `forms.js` adds accessible validation feedback, character counters, suggested chat prompts, and a busy state that blocks double submits; `ui.js` handles opened forms (focus, unsaved text, one open action at a time), closes the one-time messages, and shows a role's Save button only after the choice changes. Pages work without JavaScript.
- CSP compatibility: no inline `<script>`, no `style=""` attributes, and all dynamic text goes through `textContent`.
- Cache busting: `handler.New` hashes the embedded CSS, JS, and images (`assetVersion`) and templates append `?v=<hash>` to asset URLs.
- `brief.html` holds the parts of a project brief (status, people, next steps) that the home page and the project overview share. `tracker.Service.Dashboard` and `ProjectBrief` build the data from store calls that already existed, with the status rules of the board, so the two pages cannot disagree.
- Members and settings are pages of their own (`tracker_members.go`, `TrackerSettings`). Every member can open Members; only the manager gets its forms and the Settings page, and the service checks the role again on each post.
- One-time messages (`notice.go`) travel in a short-lived cookie that holds only the code of a known message, so the page never repeats text from the request.
- Progress bars are SVGs: the handler (`progressBars`) turns the counts into segment widths out of 100, so no `style=""` is needed under the CSP.
- The sidebar's user name and project list come from `baseView` (`fillSidebar`): one `ProjectsForUser` query and one user lookup per signed-in page. A failed lookup is logged and leaves the sidebar empty instead of failing the page.
- `TestAssets_NoUniversityBranding` fails the build if any embedded template, stylesheet, script or image names the university the course belongs to.
- Theme switch: `layout.html` renders two links (`?theme=dark` with a moon icon, `?theme=light` with a sun icon); CSS shows only the one leading away from the active theme, including the OS theme when no cookie exists. No JavaScript is involved.

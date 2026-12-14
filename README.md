# CEE Tracker

[![CI](https://github.com/CeeSmag/SQS-Project/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/CeeSmag/SQS-Project/actions/workflows/ci.yml) [![Secret scan](https://github.com/CeeSmag/SQS-Project/actions/workflows/secrets.yml/badge.svg?branch=main)](https://github.com/CeeSmag/SQS-Project/actions/workflows/secrets.yml) [![CodeQL](https://github.com/CeeSmag/SQS-Project/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/CeeSmag/SQS-Project/actions/workflows/codeql.yml)

CENG413 Software Quality term project.

CEE Tracker is a requirements, sprint and test tracker: a requirement's status comes from the results of the tests linked to it, and the home page shows where every project stands, who works on it and what to do next. It is built with the Go `1.26` standard library plus [`pgx`](https://github.com/jackc/pgx) for PostgreSQL, for stateless deployment on **VibeHub**, and also has an AI assistant, a contact form and a system status page.

## Getting Started

### Prerequisites
- Go `1.26` or newer
- Docker (optional, for containerized builds)

### Run Locally

```bash
go run ./cmd/server
```

Verify health probes in another terminal:

```bash
curl -i http://localhost:8080/healthz
curl -i http://localhost:8080/readyz
```

### Run with Docker

Start the Docker daemon first (`sudo systemctl start docker` on Linux).

```bash
docker build -t cee-tracker .
docker run -d --name cee -p 8080:8080 cee-tracker
```

Open <http://localhost:8080/> (if port 8080 is taken, use `-p 18080:8080` and that port instead). Optional features use the same variables as [Configuration](#configuration-environment-variables), passed with `-e`, e.g. `-e CONTACT_EMAIL=...`.

Checks:

```bash
curl -i http://localhost:8080/healthz
curl -i http://localhost:8080/readyz
docker inspect cee --format '{{.State.Health.Status}}'
docker exec cee id
```

Expect `200` from both probes, `healthy` after a few seconds, and `uid=65532(nonroot) gid=65532(nonroot)` (no root user or group).

Stop and remove (graceful shutdown on `SIGTERM`):

```bash
docker stop cee && docker rm cee
```

### Frontend UI Test (Local)

Requires Go `1.26`+. Clone, then start the server:

```bash
git clone https://github.com/CeeSmag/SQS-Project.git
cd SQS-Project
go run ./cmd/server
```

Open in a browser:

- Sign up: <http://localhost:8080/signup> (without `DATABASE_URL` accounts and data live in memory and are lost on restart)
- Home: <http://localhost:8080/> (English: <http://localhost:8080/?lang=en>)
- Projects: <http://localhost:8080/tracker>
- AI assistant: <http://localhost:8080/chat>
- Contact: <http://localhost:8080/mail>
- System status: <http://localhost:8080/app>

To skip sign-in while developing, start with `AUTH_MODE=off`: every visitor then acts as one local user.

```bash
AUTH_MODE=off go run ./cmd/server
```

To see the "Configured" states on `/app`, restart with dummy values (presence only; the values are never displayed):

```bash
REDIS_URL=dummy RUSTFS_ENDPOINT=dummy go run ./cmd/server
```

`DATABASE_URL` must point at a real PostgreSQL server, because the tracker connects to it at startup. To try the PostgreSQL store locally:

```bash
docker run --rm -d --name tracker-db -e POSTGRES_HOST_AUTH_METHOD=trust -p 5432:5432 postgres:16-alpine
DATABASE_URL='postgres://postgres@localhost:5432/postgres?sslmode=disable' go run ./cmd/server
```

Use the sun/moon switch next to `TR | EN` to test both themes (or open <http://localhost:8080/?theme=dark> / <http://localhost:8080/?theme=light>). Stop the server with `Ctrl+C`.

### Tracker Demo (Term Project)

The tracker covers the brief's 24 required features (`FR-01` … `FR-24` in [REQUIREMENTS.md](./REQUIREMENTS.md#31-tracker-required-features-fr-01--fr-24)) plus roles and permissions. You are the project manager of every project you create, so one account can walk the whole demo:

1. Open <http://localhost:8080/signup> and create an account. The home page that opens invites you to create your first project.
2. On the project page, add an epic (`EP-01`).
3. Open **Requirements** and write a requirement under `EP-01` with acceptance criteria (`REQ-01`).
4. Open **Test cases**, write a test case linked to `REQ-01` (`TC-01`), and add two steps.
5. Open **Sprints**, create a sprint (`SP-01`), add `REQ-01`, and start the sprint.
6. Open **Board** in a second window: `REQ-01` waits for tests.
7. On `TC-01`, start a run, mark step 1 passed and step 2 failed. Within 5 seconds `REQ-01` moves to **Failed** on the board, and the home page lists it under **What to do next** with the failed step; mark step 2 passed and it moves to **Verified**.

To try the roles, create a second account in a private window; the project manager adds it by email as analyst or QA on the **Members** page. Analysts write requirements; QA write and run tests; QA cannot archive a requirement (`403` on the page and on `DELETE /api/v1/projects/{project}/requirements/{requirement}`).

On VibeHub, add a PostgreSQL component and link it to the service: VibeHub injects `DATABASE_URL`, and the app applies its migrations at startup. Without it the tracker runs on the in-memory store and loses its data on every restart.

### Preview in the Claude desktop app

`.claude/launch.json` defines a `cee-tracker` configuration (`go run ./cmd/server` on port `8080`) so the built-in browser pane can start and preview the app.

### Verify Quality Gates

```bash
go vet ./...
go test -race ./...
golangci-lint run ./...
govulncheck ./...
```

The PostgreSQL store tests are tagged `integration` and need a disposable database (each test creates and drops its own schema):

```bash
TEST_DATABASE_URL='postgres://postgres@localhost:5432/postgres?sslmode=disable' go test -race -count=1 -tags=integration ./internal/store/postgres/...
```

### Continuous Integration

GitHub Actions runs on every push to `main` and every pull request:

| Workflow | Checks |
| --- | --- |
| [`ci.yml`](./.github/workflows/ci.yml) | `go mod verify`, tidy and `gofmt` checks, `go vet`, `go test -race -shuffle=on` on Go `1.26` and latest stable (coverage in the job summary), golangci-lint `v2.15.0`, govulncheck, PostgreSQL store integration tests against a `postgres:16-alpine` service, and a Docker build whose container must answer `/healthz` and `/readyz` as a non-root user |
| [`secrets.yml`](./.github/workflows/secrets.yml) | [gitleaks](https://github.com/gitleaks/gitleaks) over the whole commit history, on every push to any branch; run it locally with `make secrets` |
| [`codeql.yml`](./.github/workflows/codeql.yml) | CodeQL `security-extended` for Go and for the workflows themselves, also weekly; results under **Security → Code scanning** |

[`dependabot.yml`](./.github/dependabot.yml) opens weekly update PRs for Go modules, the pinned actions, and the Docker base images. Actions are pinned by commit SHA. Dependabot skips minor and major bumps of `golang` and `alpine` images, because the `1.26` and `3.21` lines are pinned on purpose.

## Configuration (Environment Variables)

All runtime configuration is supplied via environment variables. Never commit `.env*` or `.local.env`.

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `VK_LLM_BASE_URL` (or `VK_LLM_URL` / `VK_LLM_ENDPOINT`) | unset | Enables `/chat`. *Injected by the VibeHub AI gateway.* `/v1/chat/completions` is added unless the URL already ends in `/v1` or `/chat/completions` |
| `VK_LLM_API_KEY` (or `VK_LLM_KEY`) | unset | Bearer key for the AI gateway. *Injected* |
| `VK_AVAILABLE_LLM_MODELS` | unset | JSON list of allowed models, e.g. `["claude-sonnet"]`. *Injected* |
| `LLM_MODEL` | first allowed model, else `gpt-4o-mini` | Preferred model; ignored when it is not in the allowed list |
| `VK_MAIL_API_URL` + `VK_MAIL_TOKEN` | unset | VibeHub mail gateway. *Injected when mail is enabled for the service* |
| `CONTACT_EMAIL` | unset | Inbox that receives contact-form messages. `/mail` is enabled only when this and the mail gateway are set |
| `AUTH_MODE` | `password` (`sso` when `VK_AUTH_*` is set) | How people sign in: `password` = the app's own accounts (email and password, sessions in the database); `sso` = VibeHub login proxy; `off` = no sign-in, everyone is one local user (local development only). Any other value stops startup |
| `VK_AUTH_URL` + `VK_AUTH_PATH` | unset | VibeHub login proxy for `AUTH_MODE=sso`. *Injected when "Require authentication" is on; the university setup has no SSO provider* |
| `VK_APP_URL` | request origin | Public address used to build the SSO `return_to`. *Injected* |
| `SESSION_SECRET` | random per process | SSO only: 32+ byte key that signs SSO sessions. Built-in accounts need no secret |
| `DATABASE_URL` | unset | PostgreSQL store for `/tracker` (migrations run at startup; `/readyz` answers `503` while the database is unreachable). Unset = in-memory store that is lost on restart. The value is never logged or displayed |
| `REDIS_URL` | unset | Presence-only status shown on `/app` |
| `RUSTFS_*` | unset | Presence-only status shown on `/app` |

## AI Use Log

The course allows AI assistants under four rules: explain every line, keep this log, no secrets in the chat or the repo, and AI code passes the same gate. Every change below went through the same gates as hand-written code: `go vet`, `go test -race -shuffle=on`, golangci-lint, govulncheck, PostgreSQL integration tests, a Docker probe check, then CI and CodeQL on GitHub and the VibeHub build scans. Keys and `.env*` files never entered the chat or the repository.

| Date | Tool | Task | What we changed or decided | A mistake it made, and how it was caught |
|---|---|---|---|---|
| 2026-12-07 | Claude Code (Anthropic) | Showcase shell: Go server, TR/EN pages, chat, mail and login clients (`800606b` … `6e81320`) | Checked each integration against the VibeHub gateway contracts and rewrote login to the login proxy protocol (`147473f`) | The first login trusted `X-Forwarded-User` and any non-empty session cookie, so anyone could skip sign-in. Found by comparing with the VibeHub login contract. |
| 2026-12-07 | Claude Code | Dockerfile, CI, CodeQL, Dependabot (`64b646b`, `4f9313d`) | Dedicated `nonroot` user and group; CI now fails if the container runs with uid or gid `0` | `USER 65532` alone left the process in the root group. Found while checking `docker exec … id`. |
| 2026-12-07 | Claude Code | Login redirect hardening (`55b4f0a`, `327aa1e`) | Replaced the path check with a fixed allowlist of page routes | The return-path check let `/<TAB>/evil.example` through, an open redirect. Caught by CodeQL. |
| 2026-12-08 | Claude Code | VibeHub build fixes (`8b34ae8`, `5e5bb8b`) | Test fixtures built at run time; `apk upgrade` in the runtime stage | Test files held 32-character hex literals that the VibeHub secret scan flagged as API keys. Caught by the VibeHub build. |
| 2026-12-08 | Claude Code | Tracker foundation: domain, status rules, memory and PostgreSQL stores, migrations (`bdd4d52`, `8ca2fa1`) | We chose `pgx` as the one new dependency, the scope (24 required features plus roles) and VibeHub login as the user source | Inner `err` variables shadowed outer ones. Caught by govet in CI. |
| 2026-12-08 | Claude Code | Projects, epics, requirements, members, test cases, steps, sprints (`01cd6c3`, `dca507c`) | Asked for every gate per milestone before each push; checked the board scope against the brief, not `sample-prompt.md` | The demo test posted the member form field as `member` instead of `user`. Caught by the failing test. |
| 2026-12-08 | Claude Code | Test runs, derived status, live board, history (`8577d7f`) | Kept polling (5 s) instead of server push so the app stays stateless | The run page showed the run's starter as the person who recorded each step, and showed the raw key `local` instead of the local user's name. Caught in a browser check of the demo path; a regression test now covers the name. |
| 2026-12-08 | Claude Code | Requirement renumbering (`FR-01` … `FR-24`, showcase `SH-nn`), README run steps and this log | Reviewed the feature split per block against the brief | — |
| 2026-12-09 | Claude Code | Built-in sign-in: accounts, password hashing, database sessions, sign-in and sign-up pages | We asked VibeHub for SSO; the university has no SSO provider, so we chose the app's own accounts, open sign-up, standard-library PBKDF2 instead of a new dependency, and sessions in the database instead of a signing secret | A startup test allowed 2 s, but the new password hash at startup took longer under `-race` on GitHub runners. Caught by CI; the limit is now 15 s (`89ba994`). |
| 2026-12-12 | Claude Code | Demo rehearsal on the live site, and a fix for the JSON API's sign-in | We ran the brief's demo end to end and asked for a regression test that fails on the old code | When adding built-in sign-in, the AI missed one call site: the JSON API still read only the SSO sign-in, so with accounts it acted as the old local user. The live board stopped updating (404), and a signed-in account could reach the local user's projects through the API. Found in the rehearsal, not by the tests. |
| 2026-12-12 | Claude Code | Redesign as CEE Tracker: dashboard at `/`, sidebar layout, sign-in intro, university branding removed | We decided the tracker should be the centre of the app, chose the name, the sidebar and the neutral + blue style from a preview, and kept the AI assistant, contact form and system status | New sidebar icons were added to the wrong branch of the icon template and rendered as empty circles; the tests passed because they do not look at icons. Caught in the screenshot review. |
| 2026-12-13 | Claude Code | Home page and project pages rebuilt around project briefs, Members and Settings pages, messages and confirmations, gitleaks secret scan in CI | We found the old dashboard chaotic and could not tell who worked on a project, so we compared three new designs and chose the one with a brief per project | The new dark blue for buttons left white text at 4.3:1 contrast, below the 4.5:1 rule. Caught by a contrast check over all colour pairs. |

## Documentation

- [docs/CEE-Tracker-Presentation.pptx](./docs/CEE-Tracker-Presentation.pptx) — Project presentation, 8 slides
- [WEB-TOUR.md](./WEB-TOUR.md) — Screenshot tour of every page
- [REQUIREMENTS.md](./REQUIREMENTS.md) — Tracker features `FR-01` … `FR-24`, app routes `SH-nn`, UI, security, and platform requirements
- [AGENTS.md](./AGENTS.md) — Go coding standards and AI engineering rules
- [PRODUCT.md](./PRODUCT.md) — Product feature summary
- [docs/architecture.md](./docs/architecture.md) — Layered architecture and security boundaries

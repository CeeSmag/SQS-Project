# Faculty PCB Showcase — Istanbul Okan University Computer Engineering

[![CI](https://github.com/CeeSmag/SQS-Project/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/CeeSmag/SQS-Project/actions/workflows/ci.yml) [![CodeQL](https://github.com/CeeSmag/SQS-Project/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/CeeSmag/SQS-Project/actions/workflows/codeql.yml)

Unofficial student showcase Go web application for the **Istanbul Okan University Computer Engineering Department** (*İstanbul Okan Üniversitesi Bilgisayar Mühendisliği*), built with the Go `1.26` standard library for stateless deployment on **VibeHub**.

> Unofficial student demo. Not affiliated with Istanbul Okan University.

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
docker build -t faculty-pcb-showcase .
docker run -d --name pcb -p 8080:8080 faculty-pcb-showcase
```

Open <http://localhost:8080/> (if port 8080 is taken, use `-p 18080:8080` and that port instead). Optional features use the same variables as [Configuration](#configuration-environment-variables), passed with `-e`, e.g. `-e VK_LLM_API_KEY=...`.

Checks:

```bash
curl -i http://localhost:8080/healthz
curl -i http://localhost:8080/readyz
docker inspect pcb --format '{{.State.Health.Status}}'
docker exec pcb id
```

Expect `200` from both probes, `healthy` after a few seconds, and `uid=65532(nonroot) gid=65532(nonroot)` (no root user or group).

Stop and remove (graceful shutdown on `SIGTERM`):

```bash
docker stop pcb && docker rm pcb
```

### Frontend UI Test (Local)

Requires Go `1.26`+. Clone, then start the server:

```bash
git clone https://github.com/CeeSmag/SQS-Project.git
cd SQS-Project
go run ./cmd/server
```

Open in a browser:

- Home: <http://localhost:8080/> (English: <http://localhost:8080/?lang=en>)
- AI Chat: <http://localhost:8080/chat>
- Contact: <http://localhost:8080/mail>
- Control Panel: <http://localhost:8080/app>

To see the "Configured" states on `/app`, restart with dummy values (presence only; the values are never displayed):

```bash
DATABASE_URL=dummy REDIS_URL=dummy go run ./cmd/server
```

Use the sun/moon switch next to `TR | EN` to test both themes (or open <http://localhost:8080/?theme=dark> / <http://localhost:8080/?theme=light>). Stop the server with `Ctrl+C`.

### Preview in the Claude desktop app

`.claude/launch.json` defines a `pcb-showcase` configuration (`go run ./cmd/server` on port `8080`) so the built-in browser pane can start and preview the app.

### Verify Quality Gates

```bash
go vet ./...
go test -race ./...
golangci-lint run ./...
govulncheck ./...
```

### Continuous Integration

GitHub Actions runs on every push to `main` and every pull request:

| Workflow | Checks |
| --- | --- |
| [`ci.yml`](./.github/workflows/ci.yml) | `go mod verify`, tidy and `gofmt` checks, `go vet`, `go test -race -shuffle=on` on Go `1.26` and latest stable (coverage in the job summary), golangci-lint `v2.15.0`, govulncheck, and a Docker build whose container must answer `/healthz` and `/readyz` as a non-root user |
| [`codeql.yml`](./.github/workflows/codeql.yml) | CodeQL `security-extended` for Go and for the workflows themselves, also weekly; results under **Security → Code scanning** |

[`dependabot.yml`](./.github/dependabot.yml) opens weekly update PRs for Go modules, the pinned actions, and the Docker base images. Actions are pinned by commit SHA. Dependabot skips minor and major bumps of `golang` and `alpine` images, because the `1.26` and `3.21` lines are pinned on purpose.

## Configuration (Environment Variables)

All runtime configuration is supplied via environment variables. Never commit `.env*` or `.local.env`.

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `VK_LLM_URL` (or `VK_LLM_BASE_URL` / `VK_LLM_ENDPOINT`) | unset | Enables `/chat` OpenAI-compatible endpoint |
| `VK_LLM_API_KEY` (or `VK_LLM_KEY`) | unset | Bearer token for LLM endpoint |
| `VK_LLM_MODEL` | `gpt-4o-mini` | Model identifier sent to LLM endpoint |
| `VK_MAIL_HOST` (or `VK_MAIL_SMTP_HOST`) | unset | Enables `/mail` SMTP delivery |
| `VK_MAIL_PORT` | `587` | SMTP port |
| `VK_MAIL_USER` / `VK_MAIL_PASS` | unset | Optional SMTP credentials |
| `VK_MAIL_FROM` / `VK_MAIL_TO` | unset | Sender and recipient addresses |
| `VK_AUTH_URL` + `VK_AUTH_PATH` | unset | Enables `/login`, `/logout`, and SSO middleware when both are set |
| `DATABASE_URL` | unset | Presence-only status shown on `/app` |
| `REDIS_URL` | unset | Presence-only status shown on `/app` |
| `RUSTFS_*` | unset | Presence-only status shown on `/app` |

## Documentation

- [WEB-TOUR.md](./WEB-TOUR.md) — Screenshot tour of every page
- [REQUIREMENTS.md](./REQUIREMENTS.md) — Functional, UI, security, and platform requirements
- [AGENTS.md](./AGENTS.md) — Go coding standards and AI engineering rules
- [PRODUCT.md](./PRODUCT.md) — Product feature summary
- [docs/architecture.md](./docs/architecture.md) — Layered architecture and security boundaries

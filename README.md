# Faculty PCB Showcase — Okan University Computer Engineering

Unofficial student showcase Go web application for the **Okan University Computer Engineering Department** (*Okan Üniversitesi Bilgisayar Mühendisliği*), built with the Go `1.26` standard library for stateless deployment on **VibeHub**.

> Unofficial student demo. Not affiliated with Okan University.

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

### Preview in the Claude desktop app

`.claude/launch.json` defines a `pcb-showcase` configuration (`go run ./cmd/server` on port `8080`) so the built-in browser pane can start and preview the app.

### Verify Quality Gates

```bash
go vet ./...
go test -race ./...
```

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

- [REQUIREMENTS.md](./REQUIREMENTS.md) — Functional, UI, security, and platform requirements
- [AGENTS.md](./AGENTS.md) — Go coding standards and AI engineering rules
- [PRODUCT.md](./PRODUCT.md) — Product feature summary
- [docs/architecture.md](./docs/architecture.md) — Layered architecture and security boundaries

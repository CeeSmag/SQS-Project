# Architecture Overview

## Layered Package Structure

```text
cmd/server/         -> Composition root: config load, slog JSON logger, DI wiring, SIGTERM (20s) shutdown
internal/config/    -> Typed env-var loading & presence-only Component status (zero secret retention in UI)
internal/i18n/      -> Turkish (default) and English catalog, query/cookie resolution
internal/theme/     -> light/dark choice from ?theme= or the theme cookie (unset = follow the OS)
internal/service/   -> VibeHub integrations: ChatService (AI gateway, VK_LLM_*), MailService (mail gateway, VK_MAIL_*), AuthService (login proxy, VK_AUTH_*)
internal/handler/   -> Thin HTTP handlers consuming small interfaces (ChatClient, MailSender, AuthProvider)
internal/server/    -> Go 1.22+ ServeMux routing, security headers, logging, panic recovery, optional SSO middleware
web/                -> Embedded html/template views and self-hosted fonts/CSS/JS/SVGs (//go:embed)
```

## Request Pipeline & Probe Ordering

```text
Incoming HTTP Request
  └─▶ recoverMiddleware (catches panics, logs once, returns 500)
        └─▶ loggingMiddleware (structured JSON slog with method/path/status/duration_ms)
              └─▶ securityHeadersMiddleware (CSP default-src 'self', nosniff, DENY, Referrer-Policy)
                    └─▶ root http.ServeMux
                          ├── GET /healthz         ──▶ 200 OK (bypasses auth)
                          ├── GET /readyz          ──▶ 200 OK (bypasses auth)
                          ├── GET /static/*        ──▶ embedded self-hosted assets
                          ├── GET /login, /logout  ──▶ SSO flow routes
                          ├── GET /auth/callback   ──▶ one-time code → signed session cookie
                          └── /                    ──▶ optional authMiddleware (only if VK_AUTH_URL & VK_AUTH_PATH set;
                                                        page loads → /login, other requests → 401)
                                                        └── appMux (/, /chat, /mail, /app)
```

## Login Sessions

- The VibeHub edge does not authenticate requests for the app, so the app owns the session. After the login proxy returns `?code=`, `AuthService.CompleteLogin` posts it to `{VK_AUTH_URL}/auth/{VK_AUTH_PATH}/token` and stores only `user_key` and an expiry in a cookie signed with HMAC-SHA256.
- Signed cookies need no shared store: every replica with the same `SESSION_SECRET` verifies them, which keeps the service stateless. No request header is ever treated as proof of identity.
- After login the browser returns only to an allowlisted page route (`/`, `/chat`, `/mail`, `/app`). `SanitizeNext` returns a constant from that list, never request text, so the redirect cannot be steered off-site; a router test keeps the list in step with the registered pages.

## Stateless Container Design

- All HTML templates, self-hosted `Red Hat Display` & `Red Hat Text` WOFF2 fonts, CSS, JS, and original SVG artwork are compiled into the Go binary via `//go:embed`.
- Multi-stage `Dockerfile` (`golang:1.26-alpine` → pinned `alpine:3.21`, packages upgraded at build time so the VibeHub image scan sees current 3.21 fixes) runs as the non-root `nonroot` user and group (`USER 65532:65532`), exposes `8080`, and probes `/healthz`.
- `SIGTERM` triggers `http.Server.Shutdown` with a 20-second deadline to drain active requests cleanly.

## Continuous Integration

- `ci.yml` mirrors the local gates (`go vet`, `go test -race`, golangci-lint, govulncheck) and adds a container check: it builds the `Dockerfile`, runs the image, and requires `200` from `/healthz` and `/readyz` and a non-zero UID.
- gosec runs inside golangci-lint. Test files are excluded only for G101 (dummy secrets that prove `/app` never leaks them) and G124 (hand-built request cookies). Production suppressions are inline `//nolint:gosec` with the reason: cookie `Secure` follows the request scheme, and the SSO redirect host comes from `VK_AUTH_URL` while `next` is reduced by `SanitizeNext` to a fixed allowlist of page routes (`/`, `/chat`, `/mail`, `/app`).
- `codeql.yml` uploads CodeQL results to code scanning; `dependabot.yml` keeps modules, actions, and base images current, but ignores minor and major `golang`/`alpine` image bumps so the pinned `1.26` and `3.21` lines only move by a deliberate change.

## Front-End Structure

- `web/templates/layout.html` holds the shared shell (sticky header, popover mobile menu, faculty strip, footer) and an `icon` sub-template: inline 24px stroke SVGs that inherit `currentColor`. Component keys from `config` (`database`, `redis`, `rustfs`, `llm`, `mail`, `auth`) double as icon names.
- `web/static/css/main.css` uses cascade layers (`reset, base, theme, layout, components, utilities`). Design tokens live in the `theme` layer and are the only place color literals appear; light values come first; dark values apply on `:root[data-theme="dark"]` (an explicit choice rendered by the server) and, inside `prefers-color-scheme: dark`, on `:root:not([data-theme="light"])`. Both dark lists must match, which `TestAssets_DarkTokensStayInSync` checks. Components reference semantic tokens (`--surface`, `--text-muted`, `--ok-*`, `--warn-*`, `--err-*`, `--deep-*`). Styling is flat: no smooth gradients, glows, blur, translucency, or `color-mix` (the hero dot grid is a hard-edged 1px pattern). `web/embed_test.go` enforces this: CSS colors outside the tokens, colors hard-coded in templates or JS, translucent hex, and SVG gradients, filters, or opacity all fail the build.
- JavaScript is progressive enhancement only. `console.js` color-codes the server-rendered log lines and appends simulated ones. `forms.js` adds accessible validation feedback, character counters, suggested chat prompts, and a busy state that blocks double submits. Pages work without JavaScript.
- CSP compatibility: no inline `<script>`, no `style=""` attributes, and all dynamic text goes through `textContent`.
- Cache busting: `handler.New` hashes the embedded CSS, JS, and images (`assetVersion`) and templates append `?v=<hash>` to asset URLs.
- The PCB hero ships as `pcb-hero.svg` (light) and `pcb-hero-dark.svg` (dark), selected by a `<picture>` source with `media="(prefers-color-scheme: dark)"` when no theme is stored, or rendered directly when the visitor chose one.
- Theme switch: `layout.html` renders two links (`?theme=dark` with a sun knob, `?theme=light` with a moon knob); CSS shows only the one leading away from the active theme, including the OS theme when no cookie exists. No JavaScript is involved.

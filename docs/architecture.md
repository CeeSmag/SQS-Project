# Architecture Overview

## Layered Package Structure

```text
cmd/server/         -> Composition root: config load, slog JSON logger, DI wiring, SIGTERM (20s) shutdown
internal/config/    -> Typed env-var loading & presence-only Component status (zero secret retention in UI)
internal/i18n/      -> Turkish (default) and English catalog, query/cookie resolution
internal/service/   -> Outbound integrations: ChatService (VK_LLM_*), MailService (VK_MAIL_*), AuthService (VK_AUTH_*)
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
                          └── /                    ──▶ optional authMiddleware (only if VK_AUTH_URL & VK_AUTH_PATH set)
                                                        └── appMux (/, /chat, /mail, /app)
```

## Stateless Container Design

- All HTML templates, self-hosted `Red Hat Display` & `Red Hat Text` WOFF2 fonts, CSS, JS, and original SVG artwork are compiled into the Go binary via `//go:embed`.
- Multi-stage `Dockerfile` (`golang:1.26-alpine` → pinned `alpine:3.21`) runs as non-root `USER 65532`, exposes `8080`, and probes `/healthz`.
- `SIGTERM` triggers `http.Server.Shutdown` with a 20-second deadline to drain active requests cleanly.

## Front-End Structure

- `web/templates/layout.html` holds the shared shell (sticky header, popover mobile menu, faculty strip, footer) and an `icon` sub-template: inline 24px stroke SVGs that inherit `currentColor`. Component keys from `config` (`database`, `redis`, `rustfs`, `llm`, `mail`, `auth`) double as icon names.
- `web/static/css/main.css` uses cascade layers (`reset, base, theme, layout, components, utilities`). Design tokens live in the `theme` layer; light values come first and `light-dark()` switches them for dark mode where supported.
- JavaScript is progressive enhancement only. `console.js` color-codes the server-rendered log lines and appends simulated ones. `forms.js` adds accessible validation feedback, character counters, suggested chat prompts, and a busy state that blocks double submits. Pages work without JavaScript.
- CSP compatibility: no inline `<script>`, no `style=""` attributes, and all dynamic text goes through `textContent`.
- Cache busting: `handler.New` hashes the embedded CSS/JS (`assetVersion`) and templates append `?v=<hash>` to asset URLs.

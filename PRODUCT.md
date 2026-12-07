# Product Overview — Faculty PCB Showcase

An unofficial student showcase web application for the **Istanbul Okan University Computer Engineering Department** (*İstanbul Okan Üniversitesi Bilgisayar Mühendisliği*), built in Go (`1.26`, standard library only) for stateless deployment on **VibeHub**.

> Unofficial student demo. Not affiliated with Istanbul Okan University.

## Implemented Capabilities

- **Look & Feel ("Faculty PCB Showcase"):**
  - Turkish (`tr`) default language with English (`en`) switch via `?lang=en`/`?lang=tr` query param and persistent `lang` cookie.
  - Flat navy palette (`#144B8E` anchor with steel, mist, and white in light mode; ink, panel, and void in dark mode) plus muted green, amber, and red for status. Light/dark theme follows `prefers-color-scheme` until the visitor uses the sun/moon switch next to `TR | EN`, which persists the choice in a `theme` cookie (`?theme=light` / `?theme=dark`); the navy header stays navy in both themes. No gradients, glows, blur, or translucency.
  - Sticky solid navy header: self-hosted official Istanbul Okan University emblem (vector, 52px) beside the university name — the only logo on the site, also used in the footer and the contact aside, pill-style primary navigation, a `TR | EN` segmented language switch, and secondary links hidden at `<= 1200px`. At `<= 880px` the primary links move into a no-JavaScript popover menu (`popover` attribute).
  - Single-line black faculty strip, PCB hero (flat light and dark artwork) with headline figures and status chips, and a simulated live telemetry console that color-codes log tags.
  - Landing sections: department intro with three pillar cards and an "Explore the Platform" grid linking to chat, contact, and the control panel.
  - Inner pages share a navy page header with breadcrumbs and a configured / not-configured status pill. `/chat` is a messenger-style window with suggested prompts; `/mail` pairs the form with a privacy side panel; `/app` shows summary tiles and component cards.
  - Self-hosted variable `Red Hat Display` and `Red Hat Text` WOFF2 fonts (latin + latin-ext) embedded in the binary — zero external CDNs. Icons are inline SVG; no style attributes, so the strict CSP holds.
  - Content-hashed asset URLs (`/static/css/main.css?v=<hash>`, also on JS and images) so a deploy never pairs new HTML with a stale cached stylesheet or image.
- **Routes:**
  - `GET /`: Landing page with PCB hero, live console panel, and department overview.
  - `GET / POST /chat`: AI chat through the VibeHub AI gateway (`VK_LLM_*`), using a model from `VK_AVAILABLE_LLM_MODELS`; displays `"AI not configured"` without crashing when unset.
  - `GET / POST /mail`: Contact form sent through the VibeHub mail gateway (`VK_MAIL_API_URL` + `VK_MAIL_TOKEN`) to `CONTACT_EMAIL`; renders as disabled when either is unset.
  - `GET /app`: Linked components control panel checking env var presence (`DATABASE_URL`, `REDIS_URL`, `RUSTFS_*`, `VK_*`) without displaying secret values.
  - `GET /login`, `GET /auth/callback`, `GET / POST /logout`: Optional VibeHub SSO, enabled only when both `VK_AUTH_URL` and `VK_AUTH_PATH` are set. The callback exchanges the one-time code for a signed 12-hour session cookie keyed on `user_key`; skipped otherwise.
  - `GET /healthz`, `GET /readyz`: Return HTTP `200 OK`, registered before auth middleware.

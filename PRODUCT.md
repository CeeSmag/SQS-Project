# Product Overview — Faculty PCB Showcase

An unofficial student showcase web application for the **Istanbul Okan University Computer Engineering Department** (*İstanbul Okan Üniversitesi Bilgisayar Mühendisliği*), built in Go (`1.26`, standard library plus `github.com/jackc/pgx/v5` for PostgreSQL) for stateless deployment on **VibeHub**. It also hosts the CENG413 term project, a requirements, sprint and test tracker. The tracker implements the brief's 24 required features (`FR-01` … `FR-24` in [REQUIREMENTS.md](./REQUIREMENTS.md)) and the optional roles and permissions; evidence attachments and AI features are not implemented.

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
  - `GET / POST /login`, `GET / POST /signup`, `POST /logout`: The app's own sign-in, on by default (`AUTH_MODE=password`) because the university's VibeHub setup has no SSO provider. Anyone can create an account with name, email and password; passwords are stored as salted PBKDF2 hashes and sessions (12 hours) live in the database, so they survive redeploys. VibeHub SSO (`AUTH_MODE=sso`, `GET /auth/callback`) is still supported, and `AUTH_MODE=off` opens the site for local development.
  - `/tracker`: Requirements, sprint and test tracker. Lists the signed-in user's projects and creates a project (the creator becomes its project manager). With `AUTH_MODE=off`, everyone acts as one local user. Forms are protected against cross-site posts. Non-members get `404`, role violations `403`.
    - `/tracker/projects/{project}`: overview with epics, members (add by email, change role, remove) and settings (rename, archive, restore).
    - `/tracker/projects/{project}/epics/{epic}`: an epic with its requirements; the manager edits or archives it.
    - `/tracker/projects/{project}/requirements`: requirement list filtered by epic, priority, status, text and archived state, plus the new requirement form for managers and analysts.
    - `/tracker/projects/{project}/requirements/{requirement}`: a requirement with its acceptance criteria, status, linked test cases and sprints; managers and analysts edit or archive it.
    - `/tracker/projects/{project}/tests`: test case list filtered by linked requirement, text and archived state, plus the new test case form for managers and QA.
    - `/tracker/projects/{project}/tests/{test}`: a test case with its linked requirements and ordered steps; managers and QA edit it, add, edit, move or delete steps, copy it, or archive it.
    - `/tracker/projects/{project}/sprints` and `/sprints/{sprint}`: sprint list and a sprint with its requirements; the manager creates, renames, starts and closes sprints and adds or removes requirements.
    - `/tracker/projects/{project}/runs/{run}`: a test run started from a test case page; managers and QA record each step as passed or failed with a note. Test case and requirement pages show the run history.
    - `/tracker/projects/{project}/board` and `/sprints/{sprint}/board`: the live sprint board, requirements grouped as waiting, failed and verified, refreshed every 5 seconds.
  - `GET /api/v1/projects/{project}/requirements`, `DELETE /api/v1/projects/{project}/requirements/{requirement}`: JSON list and archive; QA gets `403` from DELETE.
  - `GET /api/v1/projects/{project}/sprints/{sprint}/board`: JSON sprint board polled by the board page.
  - `GET /healthz`, `GET /readyz`: Registered before auth middleware. `/healthz` always returns `200`; `/readyz` returns `200`, or `503` while the tracker database is unreachable.
- **Tracker storage:** PostgreSQL when `DATABASE_URL` is set (embedded SQL migrations applied at startup under an advisory lock); otherwise an in-memory store that is lost on restart. `/app` shows which store is active. Users are the app's own accounts (random `user_key`, email, name, password hash), or VibeHub SSO identities when SSO is used.

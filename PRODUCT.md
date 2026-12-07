# Product Overview — Faculty PCB Showcase

An unofficial student showcase web application for the **Okan University Computer Engineering Department** (*Okan Üniversitesi Bilgisayar Mühendisliği*), built in Go (`1.26`, standard library only) for stateless deployment on **VibeHub**.

> Unofficial student demo. Not affiliated with Okan University.

## Implemented Capabilities

- **Look & Feel ("Faculty PCB Showcase"):**
  - Turkish (`tr`) default language with English (`en`) switch via `?lang=en`/`?lang=tr` query param and persistent `lang` cookie.
  - Navy and crimson palette, navy header hiding secondary navigation at `<= 1200px`, original circular three-column SVG seal, black faculty strip, original PCB hero SVG, and simulated live telemetry console panel.
  - Self-hosted variable `Red Hat Display` and `Red Hat Text` WOFF2 fonts (latin + latin-ext) embedded in the binary — zero external CDNs.
- **Routes:**
  - `GET /`: Landing page with PCB hero, live console panel, and department overview.
  - `GET / POST /chat`: AI chat backed by `VK_LLM_*`; displays `"AI not configured"` without crashing when unset.
  - `GET / POST /mail`: Contact form backed by `VK_MAIL_*`; renders as disabled when unset.
  - `GET /app`: Linked components control panel checking env var presence (`DATABASE_URL`, `REDIS_URL`, `RUSTFS_*`, `VK_*`) without displaying secret values.
  - `GET /login`, `GET / POST /logout`: Optional SSO enabled only when both `VK_AUTH_URL` and `VK_AUTH_PATH` are set; skipped otherwise.
  - `GET /healthz`, `GET /readyz`: Return HTTP `200 OK`, registered before auth middleware.

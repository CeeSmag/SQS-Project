# Web Tour — CEE Tracker

A page-by-page look at the site, with what you would not notice just by looking. Every page except the health probes, static files and the sign-in pages needs an account.

The screenshots come from a local server with example data: an English page, the light theme, and two fictional accounts (the manager Ayşe and the QA analyst Mehmet).

## 1. Sign in — `/login`

![Sign-in page with the CEE Tracker intro](docs/web-tour/01-sign-in.png)

The form sits beside a short intro to what CEE Tracker does, since this is the first page a signed-out visitor sees: opening `/` without a session redirects here, and signing in returns to the page that was asked for. The university's VibeHub has no SSO provider, so the app has its own accounts. A wrong password and an unknown email get the same message, and take the same time to answer: unknown emails are checked against a dummy hash. After 5 failed attempts for one email within 15 minutes, that email is locked for the rest of the 15 minutes. The session cookie is `HttpOnly`, `SameSite=Lax` and `Secure` over HTTPS, and lasts 12 hours. The database stores only the SHA-256 of the session token, so a database leak does not hand out working sessions. Sessions survive redeploys, and Logout deletes the session on the server.

## 2. Create an account — `/signup`

![Sign-up page](docs/web-tour/02-sign-up.png)

Anyone can sign up with a name (1–80 characters), an email and a password (8–128 characters). An email can hold one account, whatever its letter case. Passwords are stored as salted PBKDF2-SHA256 hashes with 600,000 iterations, from Go's standard library, so no extra dependency was needed. After sign-up the account lands on the dashboard. A new account sees no projects until a manager adds it by email, or until it creates its own project: until then the dashboard invites it to create one.

## 3. Dashboard — `/`

![Dashboard with totals, active sprints, a failed requirement and recent runs](docs/web-tour/03-dashboard.png)

The dashboard is the home page and covers every active project the account belongs to: here Ayşe manages two. The four tiles count requirements by status, plus the test runs started in the last 7 days. Each active sprint gets a card with a bar in three colours (verified, failed, waiting) and a link to its board. **Needs attention** lists every failed requirement with the run that failed it and its first failed step, so the reason is one click away. **Recent test runs** shows the latest eight runs across projects.

The numbers come from the same status rules as the requirement pages and the board, worked out on each page load; nothing is cached. The bars are SVG rectangles because the `Content-Security-Policy` forbids inline styles. Archived projects are left out here but still appear under Projects. The sidebar lists up to eight active projects, and on phones it folds into a menu (section 16).

## 4. Projects — `/tracker`

![Project list with the new project form](docs/web-tour/04-projects.png)

The list shows only the projects the signed-in account belongs to, with its role in each. Whoever creates a project becomes its project manager. Every form on the site is protected against cross-site posts by Go's `http.CrossOriginProtection`. A successful post redirects (post/redirect/get), so reloading a page never submits a form twice.

## 5. Project overview — `/tracker/projects/{id}`

![Project overview with epics and members](docs/web-tour/05-project.png)

Epics are the main requirements, written by the manager. A member is added by email and must have an account already. Each member has one role: Project Manager, Business Analyst or QA Analyst. The last manager can be neither removed nor demoted. Archiving a project deletes nothing: the project becomes read-only and can be restored. Someone who is not a member gets `404`, not `403`, so a stranger cannot even learn that a project id exists.

## 6. Requirements — `/tracker/projects/{id}/requirements`

![Requirement list with filters](docs/web-tour/06-requirements.png)

The filters (epic, priority, status, text, archived) are a plain `GET` form, so a filtered list can be bookmarked or shared. Nobody sets a requirement's status by hand. It is worked out from the latest run of each linked test:
- any failed test makes it **Failed**;
- all tests passed makes it **Verified**;
- otherwise it is **Waiting for tests**.

## 7. A requirement — `/tracker/projects/{id}/requirements/{id}`

![Requirement with acceptance criteria and linked tests](docs/web-tour/07-requirement.png)

Acceptance criteria are entered one per line, and tests are written against them. The page lists the linked test cases with their latest result, the sprints the requirement is in, and a verification history of every run. Managers and analysts can edit or archive the requirement; a QA analyst can only read it. The JSON API enforces the same rule: `DELETE /api/v1/projects/{id}/requirements/{id}` answers `403` for QA.

## 8. A test case — `/tracker/projects/{id}/tests/{id}`

![Test case with ordered steps](docs/web-tour/08-test-case.png)

Each step has an action and an expected result. Steps can be edited, moved up or down, or removed, and a test needs at least one step before it can run. **Copy** makes a new test case, with a new `TC-` code, that keeps the steps and requirement links. Managers and QA analysts change test cases; analysts only read them.

## 9. A test run — `/tracker/projects/{id}/runs/{id}`

![Test run with one failed step](docs/web-tour/09-test-run.png)

**Run test** starts a numbered run. Each step is recorded as Passed, Failed or Not run, with an optional note: what actually happened, or a link to evidence. The result comes from the steps: any failed step fails the run, and all passed steps pass it. Each step shows who recorded it and when, in Istanbul time whatever the server's clock zone. Old runs stay in the history, and only the latest run counts towards the requirement's status.

## 10. Sprint board — `/tracker/projects/{id}/sprints/{id}/board`

![Sprint board with one requirement in each column](docs/web-tour/10-board.png)

The board groups the sprint's requirements into Waiting for tests, Failed and Verified. Every 5 seconds `board.js` fetches `GET /api/v1/projects/{id}/sprints/{id}/board` and redraws only when the answer has changed, so a result recorded in another window moves the card without a reload. Text is set with `textContent` only, so a requirement title cannot inject markup. A screen reader announces each move, such as "REQ-01: Verified".

When the polling fails, the board backs off. It stops with "Live updates stopped; reload the page" after 5 network errors, or at once on `401`, `403` or `404`. Without JavaScript, the server-rendered board still works; it just needs a reload.

## 11. AI assistant — `/chat`

![AI assistant page without an AI backend](docs/web-tour/11-chat.png)

The assistant is told to help write requirements, acceptance criteria and test steps. With no `VK_LLM_*` settings the page still loads normally and shows "AI not configured" instead of failing. The suggested-question chips appear only when an AI backend is configured *and* JavaScript is running. The server caps a prompt at 2,000 characters, the request at 64 KiB and the AI's reply at 1 MiB, and gives up on the AI after 15 s.

## 12. Contact — `/mail`

![Contact page with the form disabled](docs/web-tour/12-contact.png)

Without the VibeHub mail gateway (`VK_MAIL_*`) or a `CONTACT_EMAIL` inbox, the fields are disabled (dashed outline), not hidden, so the layout you see is the real one. The server checks every field again on submit: name ≤ 120, subject ≤ 200, message ≤ 4,000 characters. If sending fails, the visitor gets a generic error. Tests make sure a gateway error never reaches the page, and that the gateway token and its internal address never appear in errors or logs.

## 13. System status — `/app`

![System status with three components configured](docs/web-tour/13-system-status.png)

A component counts as "Configured" when its environment variable is non-empty; the value itself is never read into the page. `RUSTFS_*` matches any variable with that prefix. The "Tracker data" line says which store is active: PostgreSQL when `DATABASE_URL` is set, otherwise memory, which is lost on restart.

This screenshot comes from a server started with `REDIS_URL=dummy-redis RUSTFS_ENDPOINT=dummy-rustfs`. The third configured card is sign-in, which is on unless `AUTH_MODE=off`. A test injects fake secrets and fails if any of them appears in the HTML.

## 14. Phone, dark mode — the board

![Sprint board on a phone in dark mode](docs/web-tour/14-board-mobile-dark.png)

The sun/moon switch saves a `theme` cookie, and the server writes `data-theme` into the HTML. So the theme works without JavaScript and never flashes the wrong one on load. Until someone uses the switch, the site follows the OS setting. On a phone the board's three columns stack.

## 15. Phone, dark mode — the dashboard

![Dashboard on a phone in dark mode](docs/web-tour/15-dashboard-mobile-dark.png)

At 880 px and below the sidebar is hidden and the tiles go two to a row. Dark mode uses its own set of colour values, chosen so text keeps at least 4.5:1 contrast; a test checks that both dark-mode lists in the stylesheet stay identical.

## 16. Phone menu

![Sidebar opened as a menu on a phone](docs/web-tour/16-menu-mobile-dark.png)

The menu button opens the same sidebar as a panel, using the HTML `popover` attribute, so it needs no JavaScript. It closes with Escape or a tap outside.

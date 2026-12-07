# Web Tour — Faculty PCB Showcase

A page-by-page look at the site, with what you would not notice just by looking.

## 1. Home — `/`

![Home page in light mode](docs/web-tour/01-home.png)

The live console is simulated. The server renders the first eight lines, so the page reads fine without JavaScript. Then `console.js` adds a line every 2.4 s from the same list. It starts paused for visitors who prefer reduced motion and stops while the tab is hidden. The circuit board is two hand-made SVGs, one per theme. The page makes no requests to outside servers: fonts, icons and images are all embedded in the Go binary.

## 2. AI Chat — `/chat`

![AI Chat page without an AI backend](docs/web-tour/02-chat.png)

With no `VK_LLM_*` settings the page still loads normally and shows "AI not configured" instead of failing. The suggested-question chips appear only when an AI backend is configured *and* JavaScript is running. The server caps a prompt at 2,000 characters, the request at 64 KiB and the AI's reply at 1 MiB, and gives up on the AI after 15 s.

## 3. Contact — `/mail`

![Contact page with the form disabled](docs/web-tour/03-contact.png)

Without the VibeHub mail gateway (`VK_MAIL_*`) or a `CONTACT_EMAIL` inbox, the fields are disabled (dashed outline), not hidden, so the layout you see is the real one. The server checks every field again on submit: name ≤ 120, subject ≤ 200, message ≤ 4,000 characters. If sending fails, the visitor gets a generic error. Tests make sure a gateway error never reaches the page and that the gateway token and its internal address never appear in errors or logs.

## 4. Control Panel — `/app`

![Control Panel with two components configured](docs/web-tour/04-control-panel.png)

A component counts as "Configured" when its environment variable is non-empty. The value itself is never read into the page. `RUSTFS_*` matches any variable with that prefix. This screenshot comes from a server started with `DATABASE_URL=dummy-db REDIS_URL=dummy-redis`, hence 2/6. A test injects fake secrets and fails if any of them appears in the HTML.

## 5. Bonus — phone, dark mode

![Home page on a phone in dark mode](docs/web-tour/05-home-mobile-dark.png)

The sun/moon switch saves a `theme` cookie, and the server writes `data-theme` into the HTML. So it works without JavaScript and never flashes the wrong theme on load. Until someone uses the switch, the site follows the OS setting. Below 460 px the university name disappears from view, but screen readers still read it as the name of the home link.

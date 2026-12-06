# Browser end-to-end tests

A Playwright suite that drives the real application over HTTP with headless
Chromium. It covers the class of regression the Go suite and the Vitest suite
are both blind to: a drawer that does not open, a button that does nothing, a
dialog whose primary action sits below the fold.

```sh
task test-e2e-deps   # once — downloads the Chromium build
task test-e2e        # runs the suite
```

`task test-e2e` needs `task css` and `task js` first: `src/assets/assets.go`
embeds the `css/` directory, so the Go build cannot compile without a compiled
`main.css`, and the gitignored `bootstrap.bundle.min.js`, `chart.umd.min.js`
and `html5-qrcode.min.js` are what the pages load — without them every drawer
and dialog stays closed and the dashboard paints no chart. The harness preflight
says so rather than surfacing a Go error, a dialog timeout or an empty canvas.

`task test-e2e-deps` downloads the browser, not the system libraries Chromium
links against — `task test-e2e-system-deps` is a separate step, and the
`e2e` CI job runs it. Playwright supports Debian and Ubuntu only, and that
command shells out to `apt-get`, so on other distributions the libraries have to
be installed by hand.

## What it runs against

Each test boots **its own** `proviant` process against **its own** freshly
seeded SQLite database:

1. `globalSetup` builds the Go binary and the seeder once per run and seeds a
   template database once; the cleanup function it returns removes both.
2. Every test copies that template into a fresh temp directory, picks a free
   ephemeral port, spawns the server there, and tears both down afterwards.

So the sign-in flow runs against a database no other flow has touched, and no
flow can observe another flow's rows. Nothing outside the temp directory is
written: `src/data/`, `src/config.yaml` and an already-running dev server are
never touched.

### Configuration

The server is configured from the **tracked** `src/config.yaml.sqlite.tmpl`,
copied verbatim into the temp directory and overridden by `PROVIANT_*`
environment variables. The gitignored `src/config.yaml` is deliberately **not**
read: a local copy can enable TOTP, the multi-gigabyte Open Food Facts dump
import or a real SMTP host, which would make a local run exercise a different
server than CI does.

### No outbound network

The suite is hermetic. Three things would otherwise reach the internet, and
each is closed:

| Source | Closed by |
|---|---|
| The pack-size backfill looks every product without a pack size up against the live Open Food Facts API on boot (`controllers/packsize_controller.go`) | Every seeded product carries a non-empty `PackSize`, and `openfoodfacts.url` points at a dead loopback port |
| `GET /api/v1/products/openfoodfacts/:barcode` during the manual-add flow | Stubbed in the fixture. Without a 200 the handler wipes the barcode field and the add button refuses |
| `GET /api/v1/recipes` when the meal plan page loads | Stubbed in the fixture |

Sign-in also validates the password against the Have I Been Pwned range API
unless `password_check_breached` is off; the harness turns it off.

## The flows

| Spec | Flow |
|---|---|
| `auth.spec.mjs` | Sign in, and a wrong password is refused |
| `products.spec.mjs` | Add a product by typing its barcode; mark a product consumed |
| `shopping-list.spec.mjs` | Add a shopping-list item and check it off |
| `dashboard.spec.mjs` | The dashboard renders its tiles and charts |
| `navigation.spec.mjs` | The mobile "more" sheet opens and its link navigates |

## Camera flows are excluded

Three flows need a real camera and are **not** part of this suite:

| Flow | Why it cannot be tested |
|---|---|
| `/web/products/scan` — barcode scan | `html5-qrcode` needs a real `getUserMedia` device. A Chromium fake-media device produces a synthetic video stream, not a decodable barcode — it buys nothing and would make the test pass for the wrong reason. |
| `/web/products/scan-receipt` — receipt OCR | The photo goes to an external vision endpoint and then to tesseract. The photo is the input. |
| `#btnScanExpiry` — expiry photo | Same: a photo is the input. |

The `<dialog>` these flows open is covered indirectly: the add-product flow
asserts on `#addProductModal` opening, stepping to its form and reaching its
success step.

## Determinism

- `retries: 0`. The issue is explicit that a flaky browser test in the default
  gate is worse than no test, and a retry hides exactly that.
- `locale: 'en-US'` and `timezoneId: 'UTC'`, so date and number assertions hold
  on a laptop and on a runner alike.
- `serviceWorkers: 'block'` — the service worker serves
  `/assets/css/main.css` cache-first, so a stale stylesheet from a previous run
  would silently break a flow.
- Fixed barcodes and names in the seed, and a fixed expiry date
  (`2099-12-31`) as the one date a flow types. The seeded products' own expiry
  dates are relative to the run, because the flows assert on shapes rather than
  on a calendar day. Nothing derives a test *input* from `Date.now()`.
- A fresh database per test, so there is no ordering dependency between flows.
- Assertions that need a user-visible string read it out of the page's own
  injected catalog (`window.proviantI18n`) instead of pinning English.

## Layout

```
tests/e2e/
├── README.md
├── playwright.config.mjs   # chromium only, retries: 0
├── global-setup.mjs        # the globalSetup hook server.mjs owns
├── server.mjs              # preflight, build+seed, spawn, teardown
├── fixtures.mjs            # the `app` fixture, the stubs, the helpers
├── seed/main.go            # the deterministic fixture database
└── specs/                  # one file per flow
```

`tests/e2e/seed/main.go` sits outside `src/`, which is the module root, so it is
built by file path from `src/` — the same way the demo seeder at the repository
root is. That also keeps it invisible to `go test ./...`, `task vet`,
`task check` and `task modernize`.

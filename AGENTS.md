# Agent Guidelines for Proviant

Agent coding guidelines for Proviant codebase.

**Keep accurate.** Cite symbols not line numbers (`AutoMigrate` in `proviant.go`, not "line 188") — they rot. Cite durable code + docs not issue numbers — `#123` closes, means nothing later; state rule. Exception: underivable exact facts — pinned digests, advisory IDs, version strings — live in script they govern, not here.

## Overview

Proviant: household food-expiry tracking web app. Go (Gin router, GORM over SQLite or MariaDB) backend under `src/`, Bootstrap 6 alpha frontend compiled from `src/templates/scss/` into `src/assets/`. JWT auth with PAT support, multi-household scoping, notifications via SMTP, Web Push, Ntfy and Telegram, barcode and receipt scanning, i18n catalogs in `src/i18n/catalogs/{en,de}/`. `CLAUDE.md` in the repo root imports this file (`@AGENTS.md`) and holds nothing else; change this file, not `CLAUDE.md`.

## Search order (mandatory)

1. Architecture, relationships, "what calls this", blast radius, onboarding: search the codebase before reading, and never guess at call relationships.
2. Finding an implementation or a name you don't know: search for it, then read the returned file and lines. When a feature exists in more than one place, look for the similar code elsewhere.
3. `grep` only for exhaustive literal occurrences (rename, config key, flag) or after 1–2 failed searches. `glob` only for path patterns.

## Workflow

1. Locate code with search before reading; read a full file only when the located excerpt lacks context.
2. Library/API/config questions: Context7 MCP (`resolve-library-id` + `query-docs`), automatically, no asking.

## Build, Lint, and Test Commands

**Prefer `task` wrappers** over vanilla `npm`/`go`/`podman`. The Taskfile centralizes flags, paths, and side-effects (cache dirs, font/icon copy, container mounts) so the same task behaves identically across machines.

| Task | Use when… |
|------|-----------|
| `task init` | First-time setup, or after `package.json`/`go.mod` change. |
| `task css` | `.scss` under `src/templates/scss/` edited (compiles to `src/assets/css/`). |
| `task js` | New/changed frontend npm dep (bootstrap, chart.js, html5-qrcode) copied into `src/assets/js/`. |
| `task icons` / `task fonts` | `res/icons/` or font files changed (`fonts` runs as a dep of `css`). |
| `task lint` (`-css`/`-js`/`-html`) | Before frontend commits. |
| `task vet` / `task tidy` | Quick `go vet`; before Go commits (`go fmt` + `go mod tidy`). |
| `task modernize` / `task modernize-fix` | Report/apply the Go modernizations `go fix` would make. |
| `task test` / `task test-js` | Go suite `-race`; Vitest suite in `tests/js/`. |
| `task test-e2e` / `task test-e2e-deps` / `task test-e2e-system-deps` | Playwright browser flows (Chromium) in `tests/e2e/`; `test-e2e-deps` downloads the browser once, `test-e2e-system-deps` installs the system libraries it links against (Debian/Ubuntu only). |
| `task test-perf` | Wall-clock budget test on a clean build (the race detector inflates it past usefulness). |
| `task check` / `task check-changed` | Go lint via the golangci-lint container; only files changed vs `HEAD`. |
| `task check-dependabot` | Dependency-pinning invariants (Dependabot config, SHA pins, trivy digest, Go toolchain, Node toolchain). |
| `task check-workflows` | The GitHub Actions workflow files parse and name their jobs and steps. |
| `task doc` | After adding/changing exported Go symbols or Swagger annotations. |
| `task configdoc` | After adding/changing a configuration key — regenerates `docs/configuration.md`. |
| `task configdoc-check` | Checks the configuration reference against the configuration (uncached — the reference lives outside the module). |
| `task run` | Local dev server; builds the CSS and vendors the JavaScript first (`deps: [css, js]`), so it needs `node_modules`. |
| `task containerimage` / `task runcontainer` / `task runcontainerdebug` | Build/run containerized app. |
| `task vuln` / `task vuln-go` / `task vuln-npm` | Security audits (Go + npm). |
| `task vuln-image` | Scan container image (needs podman/docker; excluded from `task vuln`). |
| `task seed` / `task seed-reset` | Populate / wipe demo products. |
| `task backup-drill` | Restore the newest backup into a throwaway database and report whether it still matches. |

**Never call the underlying tools directly — always the task**: `npm install` / `npm test` / `npm run *` → `task init` / `test` / `css` / `js` / `lint` (`npm run test-js` → `task test-js`); `node scripts/check-dependabot.mjs` → `task check-dependabot`; `podman`/`docker build` → `task containerimage`; `golangci-lint run` → `task check`; `go run` for the dev server → `task run`; `go fix` → `task modernize` (report) / `task modernize-fix` (apply). Single test: `cd src && go test -race -vet=off ./path/to/package [-run TestName]`.

## Dependency Auditing

`npm audit` gates **production deps only** (`--omit=dev`); dev findings are reported but never fail. The policy lives once in `scripts/npm-audit.sh` — never inline `npm audit` into a workflow or the Taskfile. That script's header documents how the current dev advisories are closed and what to do with a new one; never reintroduce `npm audit fix --force` and never a `braces` `overrides` entry.

## Dependency Updates

Dependabot proposes the Go module (`src/go.mod`), the npm packages, the container base images and the SHA-pinned GitHub Actions weekly (`.github/dependabot.yml`). Every proposal opens a pull request against `main` that runs the CI, so an update is testable before it lands — except the `image-scan` job, which a Dependabot pull request cannot run (read-only token). `scripts/check-dependabot.mjs` (`task check-dependabot`) gates the configuration and the invariants below; CI runs it in the `ops-check` job.

**Who merges / merge gate.** The maintainer merges — never automatically. A proposal is merged when the CI on the pull request is green: the `check` job (golangci-lint, `go test -race`, the 70 % coverage gate), the `frontend-check` job (the three frontend linters, the class-selector check, the vitest suite) and the `ops-check` job (the dependency-pinning invariants). `ops-check` has to be a required status check in the branch protection rules — without it the merge gate is advisory. A red proposal is closed, not force-merged. The proposal lands on `main` — or is carried onto the milestone branch that is currently open, since a dependency commit is self-contained.

**Review checklist per ecosystem.**

- *gomod* — read the `go.mod`/`go.sum` diff; a major bump is an API change (the compile step in `check` catches it). `task tidy` before merging if the module graph looks untidy. A proposal that raises the `go` directive off the minor floor of the pinned toolchain fails `task check-dependabot` — `go mod tidy` raises it on its own when a dependency asks for a newer Go. `govulncheck` runs in CI.
- *npm* — a bump changes the **compiled** assets, not just the manifest. The compiled CSS and the vendored JavaScript are gitignored (`src/assets/css/` and the vendor bundles in `src/assets/js/` are built by the image and by CI), so `task css` and `task js` only prove that the sources still compile and copy; the only tracked artefacts are the `task fonts` woff2 files — commit those. When the CSS output changed, bump `CACHE_NAME` in `src/assets/js/sw.js`; the service worker serves CSS cache-first, so a forgotten bump leaves every browser on the previous stylesheet. Then `task lint` and `task test-js`.
- *docker* — two base images move: the Go toolchain (`golang:<version>-alpine`, build stage in `Dockerfile` and `Dockerfile.demo`, plus the demo seeder stage) and the runtime (`alpine:<version>`). The Go version moves together with `GO_VERSION` in `.github/workflows/ci.yml`, `.github/workflows/weekly-vuln-scan.yml` and `.github/workflows/weekly-backup-drill.yml` — `task check-dependabot` fails otherwise, because an image built with a different compiler than CI tests with is a silent divergence. An `alpine` bump changes the OS packages, and the image scan does not run on the proposal — verify it locally with `task vuln-image` before merging, and let the `image-scan` job on `main` confirm it afterwards. The build stage takes Node from Alpine's `nodejs` package under the constraint `nodejs=~24`, so an `alpine` bump that moves the package to the next major fails the build instead of silently moving the toolchain. The `alpine:<version>` pin is the runtime only — the build stage installs from the `golang` image's own Alpine branch, so the two stages can sit on different minors and `nodejs=~24` is checked against the build stage's branch. The Node major moves together with `engines.node` in `package.json`, `.nvmrc` and `NODE_VERSION` in the three workflows — `task check-dependabot` fails until they all name the same major, because an image built with a different Node than CI tests with is the same silent divergence the Go version is guarded against.
- *github-actions* — the proposal keeps the SHA pin and updates the version comment; check both. A new major of an action may need a workflow change (a new Node runtime, a renamed input).

**Dev advisories.** `scripts/npm-audit.sh` stays the single source of truth. A dev advisory with a fixed upstream version is closed with an `overrides` entry in `package.json`: the tree is pinned to the fixed version even when the direct dependency asks for an older major (`glob` → `^14.0.6` for `htmlhint`, `minimatch@>=7.0.0` → `^11.0.8` for `eslint`; the `minimatch` pin is scoped so `npm-run-all` keeps the 3.x API). A dev advisory without a fixed version is documented in that script's header with the reason it is unreachable at runtime, and never fails the run. `npm audit fix --force` is never the answer — it resolves a dev advisory by downgrading the linters (`eslint` 10 → 9, `htmlhint` 1.9 → 1.7) and breaks the toolchain; `task check-dependabot` fails on it. The `braces` advisory (GHSA-vfj7-8cjw-p6xm) that this policy used to carry was withdrawn upstream on 2026-10-23 — there is nothing to fix, and a `braces` override stays forbidden.

**Alpha dependencies (Bootstrap 6).** `bootstrap` is excluded from the automated npm updates; the manual procedure is: read the Bootstrap 6 documentation via Context7 (`/websites/getbootstrap`), bump `package.json`, run `task css` + `task js`, bump `CACHE_NAME` in `src/assets/js/sw.js`, record the departures in `design-system/deviations.md`, run `task lint` + `task test-js`. A security advisory on `bootstrap` is handled by hand — an ignore by dependency name covers version and security updates alike, so Dependabot raises no pull request for it; the advisory itself still shows up in the Dependabot alerts and in the weekly npm audit.

**Container image digest.** The trivy image stays pinned by digest and is not managed by Dependabot — it is not a Dockerfile base image, so no ecosystem touches it. A bump touches **both** `scripts/image-scan.sh` (the `TRIVY_IMAGE` default) and the `Taskfile.yml` `TRIVY_IMAGE` variable, then `task vuln-image` verifies it. Promotion stays digest-based (`docker buildx imagetools create`).

**Dependabot pull requests and the image gate.** A Dependabot-triggered `pull_request` workflow gets a read-only `GITHUB_TOKEN`, so the `image-scan` job is skipped for those pull requests; the gate is enforced after the merge.

## Container Image Scanning

`trivy` scans the prod image (base `alpine` + tesseract OS packages — invisible to `govulncheck`/`npm audit`). Gate flags live in `scripts/image-scan.sh`: `--scanners vuln --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1`; unfixed findings never fail the build (no maintainer action — fix by bumping the base image). Never inline `trivy` flags into a workflow or the Taskfile; edit the script. Run local via `task vuln-image`. CI wiring, digest promotion, and cache-key rationale are documented in the workflow comments (`.github/workflows/ci.yml`, `release.yml`, `weekly-vuln-scan.yml`).

Rules that must not regress:

- **Digest pin, never a version tag** (`$TRIVY_IMAGE`) for the container path — mutable tags were poisoned in the March 2026 trivy supply-chain compromise (`GHSA-69fq-xp46-6x23`). Bump the pin in **both** `scripts/image-scan.sh` and the Taskfile `TRIVY_IMAGE`, then verify `task vuln-image`; registry tags are unprefixed (`0.75.0`, not `v0.75.0`).
- **Promotion stays digest-based** (`docker buildx imagetools create`). Never `pull` + `tag` + `push` — that copy carries neither attestations nor the link to the scanned report.
- **Fork PRs run no image scan**; the gate is enforced by branch protection on `main`/`develop`, not PR CI.

## Backup Restore Drill

`proviant backup-drill` restores the newest backup document of every household into a throwaway database and compares the restored rows with the rows the document says it carries. It never opens the live database — the restore lands in a scratch file whose path is asserted to differ from the live one, and the scratch file is removed on success and on failure. `task backup-drill` wraps it; the operator reference is `docs/backup-drill.md`.

Rules that must not regress:

- **The drill exercises the real restore.** `RestoreHouseholdBackup` is the code path the user-facing restore uses; a re-implementation in the drill would prove nothing.
- **The document name is the record of the backup.** `util.BackupDocumentName` writes the household and the write time into the name, and `util.ParseBackupDocumentName` reads both back. The drill selects the newest document per household from that name — never from a lexicographic sort of the file names, which orders `household-10-` above `household-1-`.
- **The exit codes are the contract a scheduled job reads.** `0` restores, `1` is a broken backup, `2` is a moved schema, `3` is nothing to drill, `4` is a backup that stopped being written, `5` is a drill that ran out of time. A broken backup outranks the rest — a restore that ran out of time was never shown to be broken.
- **The staleness bound follows the backup interval** — twice `backup.intervalHours`, overridable with `--max-age`. A backup that is never written again restores perfectly well, so a restore check alone cannot see that the job stopped.
- **The timeout is per household, not per run.** `util.DefaultBackupDrillTimeoutMinutes` bounds one restore; the run is bounded by the sum of its per-household bounds plus one. A document the drill cannot open is a broken backup, never a file that silently drops out of the report — and it never takes the households behind it down with it.

## Code Style Guidelines

### Imports
- Group: stdlib → internal (`github.com/Isotop7/proviant/…`) → external.
- Side-effect imports use `_` and a one-line why.

### Formatting
- `task tidy` before commits (`go fmt` + `go mod tidy`); tabs; ~120 chars max (unenforced).

### Modern Go Idioms

The codebase is kept modernized: `go fix` (Go 1.27 registers 26 analyzers — `any`, `atomictypes`, `buildtag`, `embedlit`, `errorsastype`, `forvar`, `hostport`, `inline`, `mapsloop`, `minmax`, `newexpr`, `omitzero`, `plusbuild`, `rangeint`, `reflecttypefor`, `slicesbackward`, `slicescontains`, `slicessort`, `stditerators`, `stringsbuilder`, `stringscut`, `stringscutprefix`, `stringsseq`, `testingcontext`, `unsafefuncs`, `waitgroupgo`) reports nothing.

- **Write the modern form the first time.** `for i := range n` over `for i := 0; i < n; i++`; `slices.Contains` over a hand-rolled search loop; `min`/`max` over an `if` guard; `strings.Cut` over `strings.SplitN`/`strings.Index`; `strings.SplitSeq` over `strings.Split` when only the elements are used; `maps.Copy` over a `m[k] = v` loop; `sync.WaitGroup.Go` over `wg.Add(1)` + `go func()`; `t.Context()` over `context.WithCancel` in tests; `any` over `interface{}`; `new(expr)` over a `&v` helper; `atomic.Int32` over a `int32` plus `atomic.AddInt32`; `errors.AsType[T]` over `errors.As`; `slices.Backward` over a descending index loop; `for b.Loop()` over `for i := 0; i < b.N; i++`.
- **`embedlit` leaves a shadowed field alone.** It rewrites `Outer{Inner: Inner{ID: 1}}` into `Outer{ID: 1}` only when the promoted field is unambiguous and unshadowed, so a `Model: gorm.Model{ID: …}` literal on a type that declares its own `ID` (`authentication.User`) stays as it is.
- **`task modernize`** reports what is missing (read-only, exits non-zero when anything is pending) and covers the test files `task check` skips; **`task modernize-fix`** applies it. Run `task modernize` before committing Go changes — `task check` (golangci-lint, `modernize` linter enabled) gates the production code, CI gates everything via `scripts/check-modernize.sh`.
- **`go fix` and golangci-lint's `modernize` are two implementations.** The linter flagged a `strings.CutLast` that `go fix` leaves alone. A green `task modernize` is therefore not a green `task check` — run both.
- **The `go` directive stays at the minor floor.** `src/go.mod` names the minor of the pinned toolchain and never its patch: the directive is the minimum Go the module asks for, so a patch there forces every contributor onto that exact patch, and a minor below it locks out an API the code uses (`strings.CutLast`). The patch lives in `GO_VERSION` alone, and `task check-dependabot` fails a directive that carries it — `go mod tidy` raises the directive on its own when a dependency asks for a newer Go. golangci-lint compares language versions only, so it accepts a directive whose patch is above its own build and refuses a build whose minor is below the directive: check `golangci-lint --version` when bumping `GOLANGCI_VERSION`.
- **The policy lives once in `scripts/check-modernize.sh`** — never inline `go fix` into a workflow or the Taskfile; edit that script. It fails (rather than reporting "clean") when the tree does not compile: a package that fails to typecheck aborts the whole `go fix` run and yields an empty patch, which would otherwise read as "no modernizations pending". The check needs the compiled assets — on a fresh clone run `task css` (or `task init`) first.
- **One `go fix` pass can expose the next fix** (a nested `min`/`max` only collapses after the inner one landed) — `task modernize-fix` iterates until the diff stays empty.
- **A rewrite that changes behaviour is not a modernization.** Keep the loop when `range` is not equivalent: a counter mutated inside the body (the placeholder scanner in `i18n/i18n.go`), a step other than one (the batch inserts in `product_repository.go`), a compound bound (`i < len(counts) && i < limit`), or a loop without a post statement (`backup_controller.go`).
- **`rangeint` skips a `b.N` limit on purpose** (it is reserved for the `bloop` analyzer, which `go fix` does not ship), so benchmark loops are `for b.Loop()` — `b.Loop()` resets the timer itself, so the explicit `b.ResetTimer()` goes away with it. `b.Loop()` also runs the setup once instead of once per calibration round, so a recorded benchmark baseline has to be re-taken.
- **A wall clock is not a portable regression gate.** The race detector inflates a row scan ~6x and the multiplier differs per machine and per load, so a `-race` budget either flakes on a slow runner or has to be so loose it catches nothing. `TestProductListPerformance10k` therefore asserts its budget only on a clean build (`task test-perf`); under `-race` it skips the assertion and keeps the correctness check.

### Comments

Comments are a last resort — reach for **a better name** → **a helper** → **the test name** → **the issue/PR description** first. Only then write one line, and never repeat the identifier.

Allowed (complete list): godoc on exported symbols; Swagger on handlers; one intent comment above a test; one line on a side-effect import; a constraint a reader cannot infer (wire-format contract, silent-failure coupling, values that must change together).

Everything else is discouraged — restating what code does, narrating steps, explaining a workaround. A paragraph means the code is wrong: split it or find the name that deletes it.

```go
// WRONG: 4-line rationale above obvious code → logProbeOutcome(ctx, err)
// CORRECT: the name carries it, no comment → logClientAbandonedProbe(ctx, err)
```

### Naming
- Exported symbols PascalCase (`GetProduct`); unexported camelCase (`setupConfig`); packages lowercase single words (`database`).
- Constants PascalCase (`PreferredTimeFormat`); interfaces PascalCase functional (`Authorizator`).
- Error vars carry an `Err` prefix (`ErrInvalidUserID`) and live in `src/errors/errors.go` — custom errors only, no generic strings.
- Variables fully descriptive, never abbreviated (`storageLocationRepo`, `householdID` — not `slRepo`, `hID`).

### Types and Structs
- Embed `gorm.Model` (ID, CreatedAt, UpdatedAt, DeletedAt); GORM tags `gorm:"index, not null"`; JSON `json:"fieldName"`; `json:"-"` hides sensitive fields.
- Barcode is EAN-13 (13 alphanumeric digits).

### Error Handling
- Return errors (no `panic` in normal flow).
- **Early returns over nested ifs** — check and return first, keep main logic at base indentation.

```go
if !ok { return }
if tokenErr != nil { return }
// main logic here
```

### Database Operations
- GORM for all queries. Multi-step work in a transaction: `tx := db.Begin()` → `tx.Commit()` / `tx.Rollback()`.
- Soft delete via `DeletedAt`; `.Unscoped()` for a hard delete. Not-found: `if err.Error != gorm.ErrRecordNotFound`.

### API Handlers (Gin)
- `logger, _ := ctx.MustGet("logger").(*zerolog.Logger)`; `dbHandle, dbErr := ctx.MustGet("dbHandle").(*gorm.DB)`; `claims := jwt.ExtractClaims(ctx)`.
- Use proper HTTP codes (`ctx.JSON(http.StatusBadRequest, api.APIResponse{...})`); handle the `!ok` return from `ctx.MustGet`.

### Logging
- zerolog logger from the Gin context — never create a new one. Chain a level and terminate with `.Msg()` / `.Msgf()` (`logger.Warn().Msg(err.Error())`).

| Level | When to use | Examples |
|-------|-------------|----------|
| **Trace** | SQL tracing, extreme debug detail | GORM adapter SQL tracing |
| **Debug** | Dev-time info | migration steps, cache hit/miss, event processing |
| **Info** | Normal production-worthy events | startup, user created, config loaded, cleanup counts, notification sent |
| **Warn** | Recoverable, expected, user-caused — no immediate action | invalid input (4xx), requested-not-found, background task failure, cache errors, file close errors |
| **Error** | Unexpected server-side failure needing attention | DB/external-API failures, missing required context, 5xx, internal logic errors |
| **Fatal** | Immediate startup termination | cannot bind port, cannot set trusted proxies |

### Testing

Helpers in `src/testutil/`: `SetupTestDB(t)` (in-memory SQLite, all migrations), `SetupGinContext(db)` (Gin context + logger + db), `MockJWTClaims(ctx, userID)` / `MockJWTClaimsWithKey(ctx, userID, key)`, `CreateTestUser(db, householdID)`, `CreateTestHousehold(db, adminID)`, `CreateTestProduct(db, householdID)`, `CreateTestStorageLocation(db, householdID)`.

- `t.Run()` all subtests; cover success **and** error paths.
- Plain Go assertions (`if got != want { t.Errorf(...) }`) preferred; testify/assert also fine.
- DB setup lives in the helpers, not per test file.
- One doc comment above each test stating intent; no comments inside test bodies.

### Frontend Tests

Vitest + jsdom, specs in `tests/js/`, run via `task test-js` (wired into the `frontend-check` CI job). Shipped JS is classic `<script src>` bundles — **no file in `src/assets/js` contains `export`**, with one exception: `src/assets/js/bootstrap-globals.js` is an ES module (see *Bootstrap 6* below) and no test loads it. So `tests/js/helpers/loadScript.js` injects the file as a `<script>` and returns the requested identifiers:

```js
const { exports: { proviant }, realm } = loadClassicScript("proviant.js", ["proviant"], {
  globals: { fetch: fetchStub, navigator: { onLine: true } },
  prelude: "localStorage.clear(); document.body.innerHTML = '';",
});
```

Four constraints, each verified empirically (not assumed):

- Return `realm`, not the test's `window` — the injected script runs in jsdom's own realm and only `document` is shared.
- Stub globals **before** load, via `globals` (source captures globals at load time).
- Reset realm state per test — the realm (and its `localStorage`/`document.body`) persists for the whole file.
- Delegation tests need their own file — each load adds a click listener, so N loads fire N times per click.

`vitest.config.mjs` pins `TZ=UTC` (date assertions drift laptop↔CI otherwise). **No coverage task, by design** — injected scripts run outside the coverage inspector, so every file reports 0%.

### Browser E2E Tests

Playwright + headless Chromium, specs in `tests/e2e/specs/`, run via `task test-e2e` (wired into the `e2e` CI job). `task test-e2e-deps` downloads the browser once; CI caches `~/.cache/ms-playwright` keyed on `package-lock.json`. It is a **separate suite from `task test-js`** — vitest's `include` is `tests/js/**/*.test.js`, so the two never see each other.

It drives the real server over HTTP, never Go internals. `tests/e2e/server.mjs` builds the Go binary and the seeder **once per run** in `globalSetup` (and seeds a template database there), and then **per test** copies that template into a fresh temp directory, picks a free ephemeral port, spawns `proviant` there and tears both down. So the sign-in flow runs against a database no other flow has touched, and `src/data/`, `src/config.yaml` and a running dev server are never touched. The build is deliberately not in a fixture: a cold Go build cache would otherwise eat the first test's timeout.

Rules that must not regress:

- **The config source is the tracked `src/config.yaml.sqlite.tmpl`, never `src/config.yaml`.** The gitignored local copy can enable TOTP, the multi-gigabyte Open Food Facts dump import or a real SMTP host, which would make a local run exercise a different server than CI.
- **The `e2e` job vendors the gitignored JavaScript before it runs the suite** — `npm run js` copies the five vendor files (`bootstrap.bundle.min.js` and its map, `html5-qrcode.min.js`, `chart.umd.min.js` and its map) into `src/assets/js/`, and `globalSetup` builds the binary that embeds that directory. Without the step a fresh checkout serves no `window.bootstrap` and no `Chart`, which surfaces as two unrelated 15 s timeouts and an empty canvas rather than a missing asset; `assertVendoredBundles` in the harness preflight checks the three runtime bundles and fails on a missing one instead.
- **No outbound network.** The pack-size backfill looks every product without a pack size up against the live Open Food Facts API on boot, and `openfoodfacts.cacheEnabled: false` does *not* gate it — so every seeded product carries a non-empty `PackSize`, and `openfoodfacts.url` points at a dead loopback port. The Open Food Facts lookup and `GET /api/v1/recipes` are stubbed in the fixture. Sign-in's Have I Been Pwned check is switched off.
- **`retries: 0`.** A flaky browser test in the default gate is worse than no test, and a retry hides exactly that.
- **`serviceWorkers: 'block'`** — the service worker serves `/assets/css/main.css` cache-first, so a stale stylesheet would silently break a flow.
- **Assertions that need a user-visible string read it from `window.proviantI18n`**, not from a hard-coded English literal.
- **The `context` fixture is not overridden** — replacing it breaks `test.use({ viewport })` and the locale/timezone pinning. The fixture hands out absolute URLs instead.
- **`tests/e2e/seed/main.go` is built by file path from `src/`** (it sits outside the module root, like the demo seeder), so `go test ./...`, `task vet`, `task check` and `task modernize` never see it. It migrates through `migrations.AutoMigrateAll`, not a private model list.
- **Every `uses:` in the `e2e` job is SHA-pinned and `node-version` is `${{ env.NODE_VERSION }}`** — `tests/js/checkDependabot.test.js` runs the dependabot gate over the workflows, `scripts/`, `package.json` and `Taskfile.yml` inside `task test-js`.

**Camera flows are excluded** and documented as such in `tests/e2e/README.md`: `/web/products/scan` needs a real `getUserMedia` device (a Chromium fake-media device yields a synthetic stream, not a decodable barcode — it would pass for the wrong reason), and `/web/products/scan-receipt` and `#btnScanExpiry` take a photo as their input. The `<dialog>` they open is covered indirectly by the add-product flow.

### Frontend / Assets

- SCSS in `src/templates/scss/` compiles to `src/assets/css/`; **run `task css` after any `.scss` change** or the served CSS is stale. JS lives in `src/assets/js/`.
- The vendor bundles in `src/assets/js/` (`bootstrap.bundle.min.js`, `html5-qrcode.min.js`, `chart.umd.min.js` and their maps) are gitignored and produced by `task js` / `npm run js` — anything that serves the app has to run it, or the page loads without `window.bootstrap` and `Chart`.
- **Bootstrap 6** for layout/styling and **Bootstrap Icons**. **Consult Context7 before any HTML/CSS/template work** — no memorized patterns: `/websites/getbootstrap` (components, grid, utilities, `data-bs-*` JS plugin options) and `/twbs/icons` (icon names, SVG/font usage). Then implement the documented pattern.
- **No inline `style="…"` in templates** — use classes in `src/templates/scss/main.scss` (inline only for truly dynamic values, e.g. a template-computed `width`).
- **Event delegation always**: `document.addEventListener("click", …)` + `event.target.closest()`, and query the DOM inside the handler. Never capture element refs at script load — they go stale after navigation/DOM updates.
- After a `.scss`/font/icon change: `task css` **and** bump `CACHE_NAME` in `src/assets/js/sw.js`. The service worker caches CSS + non-JS `/assets/` cache-first; JS is network-first (no bump needed). A forgotten bump leaves every browser on the previous stylesheet — the symptom is "the fix is in the repo but the screen did not change".
- **Node.js 24** builds the assets. `package.json` declares `engines.node` and `.npmrc` sets `engine-strict`, so an out-of-range Node fails the install instead of warning; `.nvmrc` pins the major for nvm/fnm/asdf. `task check-dependabot` fails when the manifest, `.nvmrc`, the workflows and the Dockerfiles name different majors.

### Bootstrap 6

Bootstrap 6 (currently `6.0.0-alpha.1`) renames whole component families and drops the `--bs-` prefix from every custom property it emits. Four things differ from v5 and bite in practice:

- **The bundle is ESM-only.** `src/assets/js/bootstrap-globals.js` is the single ES module in `src/assets/js`: it imports `bootstrap.bundle.min.js` and assigns `window.bootstrap`, so the classic scripts keep reaching for `bootstrap.Dialog`, `bootstrap.Menu`, `bootstrap.Toast`. The layouts load it with `<script type="module">`. Module scripts are deferred, so it runs before `DOMContentLoaded` — every Bootstrap call in the app happens from an event handler or a `DOMContentLoaded` listener, both of which see the global.
- **Renamed components**: Modal → `Dialog` (a native `<dialog>`, no `.modal-dialog`/`.modal-content` wrappers, `data-bs-toggle="dialog"`), Offcanvas → `Drawer` (also a native `<dialog>`), Dropdown → `Menu` (no `.dropdown` wrapper, no `.dropdown-toggle`, the list flattens to plain children), Accordion → native `<details>`/`<summary>`. The JS names follow: `bootstrap.Dialog`, `bootstrap.Menu`, and the events `shown.bs.dialog` / `hidden.bs.dialog`.
- **Unprefixed custom properties.** Bootstrap 6 emits `--fg-*`, `--bg-*`, `--border-*`; the `--bs-` prefix only exists in the prebuilt dist CSS. `src/templates/scss/main.scss` configures Bootstrap's token maps (`$theme-colors`, `$theme-bgs`, `$theme-fgs`, `$root-tokens`) from the design system's Sass variables, so both layers read one source. The five names that collide with the design system are aligned by hand — see `design-system/deviations.md` #38–#40.
- **New utility spellings**: `btn-primary` → `btn-solid theme-primary`, `text-body-secondary` → `fg-secondary`, `d-md-flex` → `md:d-flex`, `col-md-6` → `md:col-6`, `form-select` → `form-control` on the `<select>`, `form-check-input` → `check`/`radio` (switches keep a `.switch` wrapper), `needs-validation` → `data-bs-validate` on the `<form>`.
- **Utilities lost their `!important`.** v5 emitted every utility with `!important`; v6 dropped that and moved the utilities into the `utilities` cascade layer, while this app's stylesheet stays unlayered — so an app rule now beats a utility of the same specificity (`.btn`'s own `display: inline-flex` beats `.d-none`, and the button stays visible). The app relies on the v5 precedence in a few dozen places, so `src/templates/scss/_bootstrap-utilities.scss` generates the utilities with `important: true` instead of pulling in `bootstrap/scss/utilities/api`. Do not switch back to the upstream API without re-checking every display utility.
- **`.card-header` and `.card-body` are flex columns.** A card header that carries a title and a button needs an explicit `flex-row`; a card body that the app spaces with its own utilities stays a block (see `deviations.md` #42).

`task lint-selectors` (`scripts/check-js-class-selectors.py`) checks that every class the JavaScript queries still exists in a template, a stylesheet or Bootstrap itself. A stale selector does not fail loudly — `querySelector` returns null and the code path quietly stops working. Run it after renaming anything in the markup.

### Documentation
- godoc per the Comments policy; Swagger annotations (`@Summary`, `@Description`, `@Tags`, `@Router`) on **every** API and web handler — add the comment in `src/router/router.go` the moment you add the handler.
- Run `task doc` to regenerate docs before committing (never hand-edit `src/docs/`).
- `docs/configuration.md` is generated from the configuration struct by `task configdoc` (never hand-edit it). A new key needs a `mapstructure` tag in `src/models/configuration/configuration.go` and an entry in the documentation table of `src/models/configuration/reference.go` — the test suite fails when one of the two is missing. Add the key to both shipped config templates when it should be settable out of the box, and say so in its Effect when the server does not read it yet.

### Performance
- `strings.Builder` (pre-size the buffer when known) over loop concatenation; `strings.SplitSeq`; avoid `fmt.Sprintf` for simple string building in hot paths.

## Repository Structure
`src/api/` handlers · `src/controllers/` business logic · `src/errors/` custom errors · `src/models/` (database, api, authentication, configuration) · `src/router/` Gin router + middleware · `src/templates/` HTML + SCSS · `src/assets/` compiled CSS/JS/icons/fonts · `src/web/` page handlers · `src/docs/` generated godoc + Swagger (written by `task doc`, never hand-edited) · `docs/` operator references (`configuration.md` is generated by `task configdoc`, never hand-edited; the rest are hand-written).

## Dashboard / Portal

Home (`/web/`) is fully client-side: `web/frontend.go → Root` passes only `HasHousehold` + `Household` — no server-side tile data. Tiles come from `GET /api/v1/products/stats` (JWT) → `apiModel.ProductStatsResponse` (`src/models/api/stats.go`): waste/active/archived counts, `lastInsertedProduct`, `expiringSoon` (next 7 days), `categories`, `expiryTrend` (next 12 months). `src/assets/js/homeStats.js` renders the tiles and three Chart.js charts (`home.tmpl`) on `DOMContentLoaded`; Chart.js is `src/assets/js/chart.umd.min.js` (via `task js`).

## Internationalization (i18n)

- Catalogs live in `src/i18n/catalogs/{en,de}/<namespace>.json` (flat key→string). Go: `i18n.T(lang, "ns.key", args...)` (placeholders: `%s`/`%d`/`%v` in order; `i18n.Tn` for plurals, key + `_one`/`_other`). Templates: `{{ t "ns.key" }}` / `{{ tn "ns.key" .N }}`; JS: `proviant.t("ns.key")` / `proviant.tn("ns.key", n)`. The server injects `window.proviantI18n` per page in `base.tmpl`.
- `<html lang="{{ .Lang }}">` (dynamic) — **closes #346 as part of i18n; never fix separately.** Language chain: user pref (`User.Language`) → household pref (`Household.Language`) → `Accept-Language` → `en`. Unknown/empty means automatic.
- Add the `Language` field handling to API PATCH requests via `*string` (nil = unchanged).
- Every template's user-visible string becomes a catalog key. English catalog value must be byte-identical to the replaced string; `common.*`/`nav.*`/`a11y.*`/`status.*`/`error.*` shared keys are reused, not duplicated. Markup stays in code; catalog values are plain text.
- Template output (`t`) is HTML-escaped — no HTML in catalog values; put `<br>` in the template.
- Tests: new catalogs need `task i18n` (parity + referenced-key checks) green; JS tests get the en catalog injected by `tests/js/helpers/loadScript.js`. UI strings rendered server-side are testable with `lang=en` default.
- Notification providers take a `lang` arg; resolve recipient language at dispatch via `i18n.ResolveLanguage`.
- The `CACHE_NAME` in `sw.js`: bump only on CSS/font/icon changes, not JS/strings.

## Conventional Commits

[Conventional Commits](https://www.conventionalcommits.org/) drive the git-cliff changelog. Format `<type>[(<scope>)]!: <description>` (`!` = breaking) — e.g. `feat: add barcode scanner`, `fix(api): resolve timeout`. Types: feat, fix, docs, chore, refactor, test, ci, build, style, perf, deprecat, remove, delete, security, implement, add, hotfix, bug. Body optional, blank line after subject.

## Release Automation
`v*` tag → `.github/workflows/release.yml` runs git-cliff (`cliff.toml`) to build `CHANGELOG.md`, commits it back to `main`, and attaches it to a GitHub Release (`softprops/action-gh-release@v2`), using the built-in `GITHUB_TOKEN` (`contents: write`; `RELEASE_TOKEN` is obsolete). Tags are `vX.Y.Z`; `cliff.toml` matches `v?[0-9].*`. Branch protection with required PR reviews blocks the `main` push-back — exempt the release bot or allow direct pushes for releases.

## Important Notes

- **NEVER commit or push without explicit user confirmation.** Propose the message and wait for approval — every `git commit` and `git push`, regardless of task size or prior instructions.
- Run `task check` (golangci-lint must pass) before committing.
- **DB migrations**: add every new/modified model to `AllModels()` in `src/models/schema.go` — the application, the tests and the backup drill all migrate that one list, and omitting a model means a runtime "no such table".
- **Config values**: a new configuration key belongs in `src/models/configuration/configuration.go` with a `mapstructure` tag and in the documentation table of `src/models/configuration/reference.go` — the test suite fails when one of the two is missing. Add it to both shipped templates (`src/config.yaml.sqlite.tmpl`, `src/config.yaml.mariadb.tmpl`) when it should be settable out of the box; `src/config.yaml` is the gitignored local copy and follows the templates. A key the server does not read yet says so in its Effect.
- **Config files carry no comments.** The compose files, the config templates and the Dockerfiles state what they set, not why — a variable is described in `README.md`, in the generated configuration reference (`docs/configuration.md`) and in the section that governs the file. A comment in a config file is a second copy of that text, and the two drift apart the moment one of them changes.
- **String literals**: centralize new route labels / config keys / section identifiers in `src/util/util.go` under the appropriate group comment.
- **OpenFoodFacts**: barcode lookups go through the backend proxy `GET /api/v1/products/openfoodfacts/:barcode` (JWT), cached in `open_food_facts_caches` when `openfoodfacts.cacheEnabled: true`. The frontend calls `proviant.getOpenFoodFactsData()` — **never** call `world.openfoodfacts.org` from the browser. Cache ops: `src/controllers/database/open_food_facts_cache_repository.go` (`GetOpenFoodFactsCacheByBarcode`, `CreateOpenFoodFactsCache`).
- **Product repositories**: the product domain is split across `src/controllers/database/` — `product_repository.go` (identity, writes), `product_list_repository.go` (the products-page lists and projections), `product_stock_repository.go` (quantity, consume, waste), `product_search_repository.go`, `product_stats_repository.go`, `product_household_repository.go`, `product_digest_repository.go`, `open_food_facts_cache_repository.go`. `product_scope.go` and `product_projection.go` hold the fragments they share — the projection and the full-row sort have to agree, so both live in `product_projection.go`. Every consumer reaches them through the `RepositoryContainer`; a consumer never constructs a repository itself.

## UI/UX Standards

The design system lives in `design-system/` and is binding. Read
`design-system/DESIGN.md` before touching markup or styles, and record every
departure in `design-system/deviations.md`.

- **Tokens**: `design-system/_tokens.scss` is the only source. Change it there, run `task design-tokens`, never edit `design-system/tokens.css` or `tokens.json` by hand. `task design-check` fails a stale artifact, a missing token or a contrast below its target.
- **Color**: theme via the design system's CSS custom properties, no raw hex and no `oklch()` in the app's own styles. `--accent` fills, `--accent-text` writes; the status colours carry a `-text` variant for labels and the plain value for icons, dots and bars.
- **Components**: Bootstrap 6 first. `.btn`, `.badge`, `.form-control`, `.list-group` and their modifiers carry the brand; own classes only where Bootstrap has none (`.kpi`, `.toast-stack`, `.list-group-item__*`, `.bento*`).
- **Layout**: 4/8pt spacing via the spacing tokens or Bootstrap utilities; touch targets ≥44×44px; the app shell is `.app` with `.app__sidebar` and `.app__topbar`.
- **Type**: Jost for the interface, DMMono for numbers and codes; hierarchy via weight and size, not colour alone.
- **Guidance**: async >500ms → loading indicator + disable the trigger; inline validation on blur, page-level feedback at submit; empty states carry a clear CTA; confirm before irreversible actions.
- **Feedback**: `proviant.showFeedback()` shows a toast, not a modal; field and section errors stay inline. A toast's callback fires when it goes — the auto-hiding types after their timeout, an error when it is dismissed.
- **Accessibility**: `<html lang>` matches the active UI language; the page header carries the page's only `h1` — the topnav is navigation; icon-only buttons get an `aria-label`; everything keyboard-navigable (`tabindex`, `focus-visible`); populate `aria-live` after dynamic updates.

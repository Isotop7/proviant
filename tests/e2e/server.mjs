// Hermetic server for the browser end-to-end suite.
//
// Owns everything that is not a browser: preflight, the Go build, the seed
// template, the per-test temp directory, the server process and its teardown.
// The specs only ever see a base URL. globalSetup below builds the artifacts
// once per run; startServer() boots one server per test.
//
// The shape mirrors .agents/skills/ui-capture/scripts/uicapture.mjs — temp dir,
// temp config, temp SQLite, PROVIANT_* env overrides, an ephemeral port,
// teardown in a finally. The difference is the isolation: ui-capture boots one
// server for a whole capture run, this boots one per test, so no flow can see
// another flow's rows.
//
// Nothing outside the temp directory is written. src/data/, src/config.yaml and
// an already-running dev server are never touched.

import { spawn, spawnSync } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import fsSync from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(HERE, '..', '..');
const SRC_DIR = path.join(REPO_ROOT, 'src');

const SEED_FILE = 'e2e_seed.db';
const SERVER_BIN = 'proviant';
const SEED_BIN = 'proviant-e2e-seed';
const CONFIG_TEMPLATE = path.join(SRC_DIR, 'config.yaml.sqlite.tmpl');
const COMPILED_CSS = path.join(SRC_DIR, 'assets', 'css', 'main.css');
const VENDORED_BUNDLES = [
  path.join(SRC_DIR, 'assets', 'js', 'bootstrap.bundle.min.js'),
  path.join(SRC_DIR, 'assets', 'js', 'chart.umd.min.js'),
  path.join(SRC_DIR, 'assets', 'js', 'html5-qrcode.min.js'),
];
// Below the per-test timeout in playwright.config.mjs, so a server that never
// readies fails with its log tail instead of being killed by the test timeout.
const READY_TIMEOUT_MS = 20_000;
// Bounds one poll: without it a server that accepts the connection and never
// answers stalls the loop past READY_TIMEOUT_MS, because the deadline is only
// re-checked between polls.
const READY_POLL_TIMEOUT_MS = 2_000;
const STOP_GRACE_MS = 3_000;
const PORT_ATTEMPTS = 3;

// globalSetup runs in the runner process and Playwright forks the workers
// afterwards, so the artifact directory reaches them through the environment.
// It must not start with PROVIANT_: serverEnv strips every such variable.
const ARTIFACT_DIR_ENV = 'E2E_ARTIFACT_DIR';

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

class HarnessError extends Error {}

// The server process died before it answered /health/ready. A port collision
// looks exactly like this, so it is the one failure worth another port.
class EarlyExitError extends HarnessError {}

function fail(message) {
  throw new HarnessError(message);
}

// ── preflight ───────────────────────────────────────────────────────────────

// assets.go go:embed's the css/ directory, so without a compiled main.css the
// Go build cannot even compile. Say "task css" instead of surfacing a Go error.
function assertCompiledAssets() {
  if (fsSync.existsSync(COMPILED_CSS)) return;
  fail(
    `${COMPILED_CSS} is missing.\n` +
      '  src/assets/assets.go embeds the css/ directory, so the Go build\n' +
      '  cannot compile. Run `task css` first.',
  );
}

function assertVendoredBundles() {
  const missing = VENDORED_BUNDLES.filter((bundle) => !fsSync.existsSync(bundle));
  if (missing.length === 0) return;
  fail(
    `${missing.join('\n')}\n` +
      '  The bundles are gitignored and vendored from node_modules, so a fresh\n' +
      '  checkout serves a page without window.bootstrap, Chart.js and the barcode\n' +
      '  scanner: drawers and dialogs stay closed and the dashboard paints no chart.\n' +
      '  Run `task js` first.',
  );
}

// The tracked template is the only config source on purpose. src/config.yaml is
// gitignored and differs per developer — a local copy can enable TOTP, the
// multi-gigabyte Open Food Facts dump import or a real SMTP host, which would
// make a local run exercise a different server than CI does.
function assertConfigTemplate() {
  if (fsSync.existsSync(CONFIG_TEMPLATE)) return;
  fail(
    `${CONFIG_TEMPLATE} is missing.\n` +
      '  It is the only config source the harness accepts: src/config.yaml is\n' +
      '  gitignored and carries per-developer settings.',
  );
}

function assertGoOnPath() {
  const probe = spawnSync('go', ['version'], { encoding: 'utf8' });
  if (probe.error || probe.status !== 0) {
    fail('`go` is not on PATH. The harness builds the server and the seeder from source.');
  }
}

function preflight() {
  assertCompiledAssets();
  assertVendoredBundles();
  assertConfigTemplate();
  assertGoOnPath();
}

// ── build ───────────────────────────────────────────────────────────────────

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { encoding: 'utf8', ...options });
  if (result.error) {
    fail(`${command} ${args.join(' ')} could not start: ${result.error.message}`);
  }
  if (result.status !== 0) {
    fail(
      `${command} ${args.join(' ')} failed (exit ${result.status}).\n` +
        `${result.stdout ?? ''}${result.stderr ?? ''}`,
    );
  }
  return result;
}

// ── artifacts ───────────────────────────────────────────────────────────────

// Built once per run rather than once per worker: the Go build is the slow part
// and neither the binary nor the seed template depends on the test. Playwright
// calls the returned function when the run ends, so no globalTeardown is needed.
export async function globalSetup() {
  process.env[ARTIFACT_DIR_ENV] = await buildArtifacts();
  return async () => {
    const dir = process.env[ARTIFACT_DIR_ENV];
    if (!dir) return;
    await fs.rm(dir, { recursive: true, force: true });
  };
}

async function buildArtifacts() {
  preflight();
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'proviant-e2e-artifacts-'));
  try {
    const serverBin = path.join(dir, SERVER_BIN);
    const seedBin = path.join(dir, SEED_BIN);

    run('go', ['build', '-o', serverBin, '.'], { cwd: SRC_DIR });
    // The seeder sits outside src/, which is the module root, so it is built by
    // file path. A package pattern would not resolve.
    run('go', ['build', '-o', seedBin, path.join('..', 'tests', 'e2e', 'seed', 'main.go')], {
      cwd: SRC_DIR,
    });
    run(seedBin, [], { cwd: dir });

    if (!fsSync.existsSync(path.join(dir, SEED_FILE))) {
      fail(`the seeder wrote no ${SEED_FILE} in ${dir}`);
    }
    return dir;
  } catch (error) {
    await fs.rm(dir, { recursive: true, force: true });
    throw error;
  }
}

// ── port ────────────────────────────────────────────────────────────────────

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = net.createServer();
    probe.on('error', reject);
    probe.listen(0, '127.0.0.1', () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });
}

// ── server environment ──────────────────────────────────────────────────────

// Viper lowercases its keys, so an environment variable is PROVIANT_ plus the
// upper-cased key path with dots turned into underscores — over the lower-cased
// key. server.baseURL therefore reads PROVIANT_SERVER_BASEURL and
// server.demoMode reads PROVIANT_SERVER_DEMOMODE, not PROVIANT_SERVER_DEMO_MODE.
// src/config_env_test.go guards that chain.
//
// An inherited PROVIANT_* variable would silently reconfigure the hermetic
// server, so the developer's shell is stripped of them before the overrides
// below are applied.
function serverEnv(port) {
  const inherited = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !key.startsWith('PROVIANT_')),
  );
  return {
    ...inherited,
    PROVIANT_SERVER_PORT: String(port),
    // The scheme decides whether the session and CSRF cookies carry the Secure
    // attribute (src/api/auth/context.go secureCookie). Over http they must not,
    // or the browser drops them and every flow fails on a missing session.
    PROVIANT_SERVER_BASEURL: `http://127.0.0.1:${port}`,
    // Loopback only: an empty host binds every interface, which would expose the
    // test instance to the network for the duration of the run.
    PROVIANT_SERVER_HOST: '127.0.0.1',
    PROVIANT_SERVER_DEMOMODE: 'false',
    PROVIANT_SERVER_METRICSENABLED: 'false',
    // A fresh random signing key per run: a committed literal would let anyone
    // mint tokens for the instance.
    PROVIANT_SERVER_AUTHENTICATION_TOKENPASSWORD: crypto.randomBytes(32).toString('hex'),
    // Sign-in validates the password against the Have I Been Pwned range API
    // unless this is off (models/authentication/password.go validateBreached).
    // It fails open, so it would not break the flow — but it puts a live
    // outbound request in front of the one flow the suite exists to prove.
    PROVIANT_SERVER_AUTHENTICATION_PASSWORD_CHECK_BREACHED: 'false',
    // Pin the policy so a change to the defaults or to the config template
    // cannot lock the seeded credentials out.
    PROVIANT_SERVER_AUTHENTICATION_PASSWORD_MIN_LENGTH: '12',
    PROVIANT_SERVER_AUTHENTICATION_PASSWORD_REQUIRE_UPPERCASE: 'true',
    PROVIANT_SERVER_AUTHENTICATION_PASSWORD_REQUIRE_DIGIT: 'true',
    PROVIANT_SERVER_AUTHENTICATION_PASSWORD_REQUIRE_SPECIAL: 'false',
    // The seed verifies the account, so no email-verification override is
    // needed; server.authentication.skip_email_verification is in neither the
    // config template nor configuration.Defaults(), so an env override for it
    // would be dropped by viper without a word.
    PROVIANT_SERVER_TWOFACTOR_ENABLED: 'false',
    PROVIANT_DATABASE_SQLITE_FILEPATH: path.join('data', 'proviant.db'),
    PROVIANT_NOTIFICATION_ENABLED: 'false',
    PROVIANT_OCR_ENABLED: 'false',
    PROVIANT_OCR_RECEIPT_ENABLED: 'false',
    // The pack-size backfill runs on boot and looks every product without a
    // pack size up against the live API (controllers/packsize_controller.go).
    // The seed gives every product a pack size, so nothing is looked up — and
    // should a future fixture forget one, this dead port turns the request into
    // an instant connection refusal instead of a round trip.
    PROVIANT_OPENFOODFACTS_URL: 'http://127.0.0.1:9',
    PROVIANT_OPENFOODFACTS_TIMEOUT: '1',
    PROVIANT_OPENFOODFACTS_CACHEENABLED: 'false',
    PROVIANT_OPENFOODFACTS_IMAGECACHEENABLED: 'false',
    PROVIANT_OPENFOODFACTS_DUMPIMPORTENABLED: 'false',
    PROVIANT_SHOPPING_LIST_SYNC_ENABLED: 'false',
    PROVIANT_BACKUP_ENABLED: 'false',
  };
}

// ── lifecycle ───────────────────────────────────────────────────────────────

async function waitForReady(child, baseURL, logFile) {
  const deadline = Date.now() + READY_TIMEOUT_MS;
  let exited = null;
  child.once('exit', (code, signal) => {
    exited = { code, signal };
  });

  while (Date.now() < deadline) {
    if (exited) break;
    // /health/ready pings the database; /health answers 200 before the database
    // is usable, so it would let a test start against a half-open server.
    const ready = await globalThis
      .fetch(`${baseURL}/health/ready`, {
        redirect: 'manual',
        signal: AbortSignal.timeout(READY_POLL_TIMEOUT_MS),
      })
      .then((response) => response.ok)
      .catch(() => false);
    if (ready) return;
    await sleep(100);
  }

  let tail = '';
  try {
    tail = (await fs.readFile(logFile, 'utf8'))
      .split('\n')
      .filter((line) => line.trim() !== '')
      .slice(-40)
      .join('\n');
  } catch {
    /* nothing written yet */
  }

  if (exited) {
    throw new EarlyExitError(
      `Server exited before becoming ready at ${baseURL} ` +
        `(code=${exited.code} signal=${exited.signal}).\n  Log: ${logFile}\n\n${tail}\n`,
    );
  }
  fail(`Server never became ready at ${baseURL} within ${READY_TIMEOUT_MS} ms.\n  Log: ${logFile}\n\n${tail}\n`);
}

async function stopServer(handle) {
  if (!handle) return;
  const { child } = handle;
  if (child.exitCode === null && child.signalCode === null) {
    child.kill('SIGTERM');
    await new Promise((resolve) => {
      const timer = setTimeout(() => {
        child.kill('SIGKILL');
        resolve();
      }, STOP_GRACE_MS);
      child.once('exit', () => {
        clearTimeout(timer);
        resolve();
      });
    });
  }
  handle.stream.end();
}

// Boots one server against a freshly seeded database and returns a handle with
// the base URL and a stop() that always tears the temp directory down.
//
// freePort() closes its probe before the server binds, so a parallel worker can
// be handed the same ephemeral port in between. That kills the process within
// milliseconds, which is what makes an early exit worth another port — a server
// that stays up without answering /health/ready is a real failure, not a
// collision, and is not retried.
export async function startServer() {
  const artifacts = process.env[ARTIFACT_DIR_ENV];
  if (!artifacts) {
    fail(
      `${ARTIFACT_DIR_ENV} is unset.\n` +
        '  The server and the seed template are built once per run in globalSetup,\n' +
        '  so the suite has to run through `task test-e2e` (or `playwright test`).',
    );
  }
  const serverBin = path.join(artifacts, SERVER_BIN);
  const template = path.join(artifacts, SEED_FILE);

  for (let attempt = 1; ; attempt++) {
    try {
      return await bootServer(serverBin, template);
    } catch (error) {
      if (!(error instanceof EarlyExitError) || attempt >= PORT_ATTEMPTS) throw error;
    }
  }
}

async function bootServer(serverBin, template) {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'proviant-e2e-'));
  const logFile = path.join(dir, 'server.log');
  const port = await freePort();
  const baseURL = `http://127.0.0.1:${port}`;

  const stop = async () => {
    await stopServer(handle);
    await fs.rm(dir, { recursive: true, force: true });
  };

  let handle = null;
  try {
    await fs.mkdir(path.join(dir, 'data'), { recursive: true });
    await fs.copyFile(template, path.join(dir, 'data', 'proviant.db'));
    // The server reads config.yaml from its working directory and panics when
    // none resolves. The copied template is a verbatim stand-in; the PROVIANT_*
    // environment below overrides everything that matters.
    await fs.copyFile(CONFIG_TEMPLATE, path.join(dir, 'config.yaml'));

    const stream = fsSync.createWriteStream(logFile);
    const child = spawn(serverBin, [], {
      cwd: dir,
      env: serverEnv(port),
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    child.stdout.pipe(stream);
    child.stderr.pipe(stream);
    handle = { child, stream };

    await waitForReady(child, baseURL, logFile);
    return { baseURL, dir, stop };
  } catch (error) {
    await stop();
    throw error;
  }
}

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { loadClassicScript } from "./helpers/loadScript.js";

/**
 * The markup mirrors resetPassword.tmpl. The script is loaded once and
 * initResetPassword() is called per case against a freshly mounted page, so
 * every case drives its own form without a second DOMContentLoaded listener.
 *
 * The realm's setTimeout is spied per case so the redirect the success path
 * schedules never fires: jsdom implements no navigation, and the destination is
 * asserted in the browser suite instead.
 */
const MIN_LENGTH = 12;

const PAGE_MARKUP = `
<div class="auth__form-inner">
  <div class="form-heading">
    <h1 class="form-heading-title" id="reset-heading-title">Set a new password</h1>
    <div class="form-heading-sub" id="reset-heading-sub">Choose a new password for your account.</div>
  </div>
  <form id="reset-password-form" novalidate data-route-auth="/web/auth" data-min-length="${MIN_LENGTH}">
    <input type="hidden" id="reset-token" name="token" value="a-token">
    <input class="form-control" type="password" id="reset-password" name="password">
    <div class="invalid-feedback" id="reset-password-error" role="alert" style="display:none;">
      <span id="reset-password-error-text"></span>
    </div>
    <button type="button" class="pwd-toggle" id="pwd-toggle-btn" aria-pressed="false">
      <i class="bi bi-eye" id="pwd-eye-icon"></i>
    </button>
    <input class="form-control" type="password" id="reset-password-confirm" name="passwordConfirm">
    <div class="invalid-feedback" id="reset-password-confirm-error" role="alert" style="display:none;">
      <span id="reset-password-confirm-error-text"></span>
    </div>
    <button type="submit" id="btn-reset-submit">
      <i class="bi bi-check2" id="btn-reset-icon"></i>
      <span id="btn-reset-label">Reset Password</span>
    </button>
  </form>
  <div id="reset-confirmation" tabindex="-1" hidden>
    <div class="alert alert theme-success" role="alert">
      <span id="reset-confirmation-message"></span>
    </div>
  </div>
</div>
`;

const NEW_PASSWORD = "Str0ng!Passw0rd";

const fetchStub = vi.fn();

// proviant.js owns the reason map and the refusal message, so the real one is
// loaded and handed to the page script.
const { exports: { proviant } } = loadClassicScript("proviant.js", ["proviant"]);

const { exports: { initResetPassword, resetRedirectDelayMs }, realm } = loadClassicScript(
  "resetPassword.js",
  ["initResetPassword", "resetRedirectDelayMs"],
  { globals: { proviant, fetch: fetchStub } },
);

const doc = realm.document;

function jsonResponse(ok, body, status = ok ? 200 : 400) {
  return { ok, status, json: () => Promise.resolve(body) };
}

async function submit({ password = NEW_PASSWORD, confirm = NEW_PASSWORD } = {}) {
  doc.getElementById("reset-password").value = password;
  doc.getElementById("reset-password-confirm").value = confirm;
  doc.getElementById("reset-password-form").dispatchEvent(
    new realm.Event("submit", { bubbles: true, cancelable: true }),
  );
  // The handler chains two .then() calls; one macrotask drains them.
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function submitState() {
  return {
    disabled: doc.getElementById("btn-reset-submit").disabled,
    label: doc.getElementById("btn-reset-label").textContent,
    icon: doc.getElementById("btn-reset-icon").className,
  };
}

describe("resetPassword.js", () => {
  let redirectTimer;
  let replaceState;

  beforeEach(() => {
    fetchStub.mockReset();
    redirectTimer = vi.spyOn(realm, "setTimeout").mockImplementation(() => 0);
    replaceState = vi.spyOn(realm.history, "replaceState").mockImplementation(() => {});
    doc.body.innerHTML = PAGE_MARKUP;
    initResetPassword();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("replaces the form with the confirmation and schedules the redirect", async () => {
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Password has been reset successfully." }));

    await submit();

    expect(doc.getElementById("reset-password-form").hidden).toBe(true);
    expect(doc.getElementById("reset-confirmation").hidden).toBe(false);
    expect(doc.getElementById("reset-heading-title").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetTitle"),
    );
    expect(doc.getElementById("reset-heading-sub").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetHint"),
    );
    expect(doc.getElementById("reset-confirmation-message").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetSuccess"),
    );
    // One timer only: a second one would mean the script schedules something
    // this suite never sees.
    expect(redirectTimer).toHaveBeenCalledTimes(1);
    expect(redirectTimer).toHaveBeenCalledWith(expect.any(Function), resetRedirectDelayMs);
    expect(replaceState).toHaveBeenCalledWith(null, "", realm.location.pathname);
  });

  // The endpoint answers with a hard-coded English constant, so a page whose
  // language is German would otherwise confirm in English.
  it("keeps the catalog message whatever the server answers", async () => {
    fetchStub.mockResolvedValue(
      jsonResponse(true, { message: "Password has been reset successfully." }),
    );

    await submit();

    expect(doc.getElementById("reset-confirmation-message").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetSuccess"),
    );
  });

  it("posts the token and the password, never the confirmation", async () => {
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Password has been reset successfully." }));

    await submit();

    expect(fetchStub).toHaveBeenCalledTimes(1);
    expect(fetchStub).toHaveBeenCalledWith(
      "/auth/reset-password",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ token: "a-token", password: NEW_PASSWORD }),
      }),
    );
  });

  it("refuses a password below the configured minimum without a request", async () => {
    await submit({ password: "Sh0rt!Pass", confirm: "Sh0rt!Pass" });

    expect(fetchStub).not.toHaveBeenCalled();
    expect(doc.getElementById("reset-password-error").style.display).toBe("flex");
    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      realm.proviant.t("js.auth.passwordMinLength", MIN_LENGTH),
    );
  });

  // A deployment can raise password_min_length, and the page has to gate on the
  // same number the server enforces.
  it("gates on the minimum the markup carries", async () => {
    doc.body.innerHTML = PAGE_MARKUP.replace(`data-min-length="${MIN_LENGTH}"`, 'data-min-length="16"');
    initResetPassword();

    await submit({ password: "Sh0rt!Passw0rd", confirm: "Sh0rt!Passw0rd" });

    expect(fetchStub).not.toHaveBeenCalled();
    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      realm.proviant.t("js.auth.passwordMinLength", 16),
    );
  });

  // Without the attribute the length is the server's to refuse: the page knows
  // no minimum to name, so it does not invent one.
  it("leaves the length to the server when the markup carries no minimum", async () => {
    doc.body.innerHTML = PAGE_MARKUP.replace(`data-min-length="${MIN_LENGTH}"`, "");
    initResetPassword();
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Password has been reset successfully." }));

    await submit({ password: "Sh0rt!Pass", confirm: "Sh0rt!Pass" });

    expect(fetchStub).toHaveBeenCalledTimes(1);
  });

  it("refuses a confirmation that does not match without a request", async () => {
    await submit({ confirm: "An0ther!Passw0rd" });

    expect(fetchStub).not.toHaveBeenCalled();
    expect(doc.getElementById("reset-password-confirm-error").style.display).toBe("flex");
    expect(doc.getElementById("reset-password-confirm-error-text").textContent).toBe(
      realm.proviant.t("js.auth.passwordsMismatch"),
    );
  });

  it("re-enables the button when the server refuses the token", async () => {
    fetchStub.mockResolvedValue(jsonResponse(false, { message: "password reset link is invalid or has expired" }));

    await submit();

    expect(submitState()).toEqual({
      disabled: false,
      label: realm.proviant.t("reset.submitLabel"),
      icon: "bi bi-check2",
    });
    expect(doc.getElementById("reset-password-error").style.display).toBe("flex");
    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      "password reset link is invalid or has expired",
    );
    expect(doc.getElementById("reset-password-form").hidden).toBe(false);
    expect(redirectTimer).not.toHaveBeenCalled();
  });

  // The page wires the shared refusal message and passes the minimum it read
  // from the markup, which the length entry needs as its placeholder.
  it("answers a refusal from the shared catalog", async () => {
    fetchStub.mockResolvedValue(
      jsonResponse(false, {
        message: "password reset link is invalid or has expired",
        reason: "PASSWORD_RESET_TOKEN_INVALID",
      }),
    );

    await submit();

    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetTokenInvalid"),
    );
  });

  it("names the configured minimum in a length refusal", async () => {
    fetchStub.mockResolvedValue(jsonResponse(false, { reason: "PASSWORD_TOO_SHORT" }));

    await submit();

    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      realm.proviant.t("js.auth.passwordMinLength", MIN_LENGTH),
    );
  });

  it("keeps the prose for a reason it does not know", async () => {
    fetchStub.mockResolvedValue(
      jsonResponse(false, { message: "Too many attempts.", reason: "SOMETHING_NEW" }),
    );

    await submit();

    expect(doc.getElementById("reset-password-error-text").textContent).toBe("Too many attempts.");
  });

  // A server fault carries English prose the user cannot act on.
  it("answers a server fault with the generic message", async () => {
    fetchStub.mockResolvedValue(
      jsonResponse(
        false,
        { message: "An error occurred. Please try again or contact support if the problem persists." },
        500,
      ),
    );

    await submit();

    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      realm.proviant.t("js.auth.genericError"),
    );
  });

  // A template that loses the confirmation panel must not leave the user on a
  // blank card: the outcome is stated and the button stays disabled, because
  // the token is consumed and a retry could only fail.
  it("states the outcome in the heading when the confirmation panel is missing", async () => {
    const markup = PAGE_MARKUP.replace('id="reset-confirmation"', 'id="reset-confirmation-gone"');
    expect(markup).not.toBe(PAGE_MARKUP);
    doc.body.innerHTML = markup;
    expect(doc.getElementById("reset-confirmation")).toBeNull();
    initResetPassword();
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Password has been reset successfully." }));

    await submit();

    expect(doc.getElementById("reset-heading-title").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetTitle"),
    );
    expect(doc.getElementById("reset-heading-sub").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetHint"),
    );
    expect(doc.getElementById("reset-password-form").hidden).toBe(true);
    expect(redirectTimer).toHaveBeenCalledTimes(1);
    expect(replaceState).toHaveBeenCalledTimes(1);
  });

  // Losing the heading and the panel leaves nothing to say, so the page keeps
  // the form instead of blanking itself.
  it("keeps the form when neither the heading nor the panel is there", async () => {
    const markup = PAGE_MARKUP.replace('id="reset-confirmation"', 'id="reset-confirmation-gone"')
      .replace('id="reset-heading-title"', 'id="reset-heading-title-gone"');
    expect(markup).not.toBe(PAGE_MARKUP);
    doc.body.innerHTML = markup;
    expect(doc.getElementById("reset-confirmation")).toBeNull();
    expect(doc.getElementById("reset-heading-title")).toBeNull();
    initResetPassword();
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Password has been reset successfully." }));

    await submit();

    expect(doc.getElementById("reset-password-form").hidden).toBe(false);
    expect(submitState().disabled).toBe(false);
    expect(redirectTimer).not.toHaveBeenCalled();
    expect(replaceState).not.toHaveBeenCalled();
  });

  it("re-enables the button when the request fails", async () => {
    fetchStub.mockRejectedValue(new Error("offline"));

    await submit();

    expect(submitState()).toEqual({
      disabled: false,
      label: realm.proviant.t("reset.submitLabel"),
      icon: "bi bi-check2",
    });
    expect(doc.getElementById("reset-password-error-text").textContent).toBe(
      realm.proviant.t("js.auth.networkError"),
    );
    expect(redirectTimer).not.toHaveBeenCalled();
  });

  it("toggles both password fields and announces the state", () => {
    const toggle = doc.getElementById("pwd-toggle-btn");
    const password = doc.getElementById("reset-password");
    const confirm = doc.getElementById("reset-password-confirm");
    const eye = doc.getElementById("pwd-eye-icon");

    toggle.dispatchEvent(new realm.Event("click", { bubbles: true }));

    expect(password.type).toBe("text");
    expect(confirm.type).toBe("text");
    expect(eye.className).toBe("bi bi-eye-slash");
    expect(toggle.getAttribute("aria-pressed")).toBe("true");

    toggle.dispatchEvent(new realm.Event("click", { bubbles: true }));

    expect(password.type).toBe("password");
    expect(confirm.type).toBe("password");
    expect(eye.className).toBe("bi bi-eye");
    expect(toggle.getAttribute("aria-pressed")).toBe("false");
  });
});

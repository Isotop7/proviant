import { beforeEach, describe, expect, it, vi } from "vitest";
import { loadClassicScript } from "./helpers/loadScript.js";

/**
 * The markup mirrors forgotPassword.tmpl. The script is loaded once and
 * initForgotPassword() is called per case against a freshly mounted page, so
 * every case drives its own form without a second DOMContentLoaded listener.
 */
const PAGE_MARKUP = `
<div class="auth__form-inner">
  <div class="form-heading">
    <h1 class="form-heading-title" id="forgot-heading-title">Reset your password</h1>
    <div class="form-heading-sub" id="forgot-heading-sub">Enter the email address on your account.</div>
  </div>
  <form id="forgot-password-form" novalidate>
    <input class="form-control" type="email" id="forgot-email" name="mailAddress">
    <div class="invalid-feedback" id="forgot-email-error" role="alert" style="display:none;">
      <span id="forgot-email-error-text"></span>
    </div>
    <button type="submit" id="btn-forgot-submit">
      <i class="bi bi-envelope" id="btn-forgot-icon"></i>
      <span id="btn-forgot-label">Send reset link</span>
    </button>
  </form>
  <div id="forgot-confirmation" tabindex="-1" hidden>
    <div class="alert alert theme-success" role="alert">
      <span id="forgot-confirmation-message"></span>
    </div>
  </div>
</div>
`;

const fetchStub = vi.fn();

// proviant.js owns the reason map and the refusal message, so the real one is
// loaded and handed to the page script.
const { exports: { proviant } } = loadClassicScript("proviant.js", ["proviant"]);

const { exports: { initForgotPassword }, realm } = loadClassicScript(
  "forgotPassword.js",
  ["initForgotPassword"],
  { globals: { proviant, fetch: fetchStub } },
);

const doc = realm.document;

function jsonResponse(ok, body, status = ok ? 200 : 400) {
  return { ok, status, json: () => Promise.resolve(body) };
}

async function submit(address) {
  doc.getElementById("forgot-email").value = address;
  doc.getElementById("forgot-password-form").dispatchEvent(
    new realm.Event("submit", { bubbles: true, cancelable: true }),
  );
  // The handler chains two .then() calls; one macrotask drains them.
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function submitState() {
  return {
    disabled: doc.getElementById("btn-forgot-submit").disabled,
    label: doc.getElementById("btn-forgot-label").textContent,
    icon: doc.getElementById("btn-forgot-icon").className,
  };
}

describe("forgotPassword.js", () => {
  beforeEach(() => {
    fetchStub.mockReset();
    doc.body.innerHTML = PAGE_MARKUP;
    initForgotPassword();
  });

  it("answers a refusal from the shared catalog", async () => {
    fetchStub.mockResolvedValue(
      jsonResponse(false, { message: "too many password reset attempts, please try again later", reason: "PASSWORD_RESET_RATE_LIMITED" }),
    );

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-email-error-text").textContent).toBe(
      realm.proviant.t("js.auth.passwordResetRateLimited"),
    );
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

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-email-error-text").textContent).toBe(
      realm.proviant.t("js.auth.genericError"),
    );
  });

  it("replaces the form with the confirmation when the request succeeds", async () => {
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Reset link sent." }));

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-password-form").hidden).toBe(true);
    expect(doc.getElementById("forgot-confirmation").hidden).toBe(false);
    expect(doc.getElementById("forgot-heading-title").textContent).toBe(
      realm.proviant.t("js.auth.checkYourEmail"),
    );
    expect(doc.getElementById("forgot-heading-sub").textContent).toBe(
      realm.proviant.t("js.auth.resetLinkSentHint"),
    );
    expect(doc.getElementById("forgot-confirmation-message").textContent).toBe(
      realm.proviant.t("js.auth.resetLinkSentFallback"),
    );
  });

  // The endpoint answers with a hard-coded English constant, so a page whose
  // language is German would otherwise confirm in English.
  it("keeps the catalog message whatever the server answers", async () => {
    fetchStub.mockResolvedValue(
      jsonResponse(true, {
        message: "If an account with that email address exists, a password reset link has been sent.",
      }),
    );

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-confirmation-message").textContent).toBe(
      realm.proviant.t("js.auth.resetLinkSentFallback"),
    );
  });

  it("posts the trimmed address", async () => {
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Reset link sent." }));

    await submit("  ada@example.com  ");

    expect(fetchStub).toHaveBeenCalledTimes(1);
    expect(fetchStub).toHaveBeenCalledWith(
      "/auth/forgot-password",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ mailAddress: "ada@example.com" }),
      }),
    );
  });

  it.each([
    ["empty", ""],
    ["only whitespace", "   "],
  ])("refuses an address that is %s without a request", async (_label, address) => {
    await submit(address);

    expect(fetchStub).not.toHaveBeenCalled();
    expect(doc.getElementById("forgot-email-error").style.display).toBe("flex");
    expect(doc.getElementById("forgot-email-error-text").textContent).toBe(
      realm.proviant.t("js.auth.enterEmail"),
    );
  });

  it("re-enables the button when the server refuses", async () => {
    fetchStub.mockResolvedValue(jsonResponse(false, { message: "Too many attempts." }));

    await submit("ada@example.com");

    expect(submitState()).toEqual({
      disabled: false,
      label: realm.proviant.t("reset.sendResetLink"),
      icon: "bi bi-envelope",
    });
    expect(doc.getElementById("forgot-email-error").style.display).toBe("flex");
    expect(doc.getElementById("forgot-email-error-text").textContent).toBe("Too many attempts.");
    expect(doc.getElementById("forgot-password-form").hidden).toBe(false);
  });

  it("names the generic error when a refusal carries no message", async () => {
    fetchStub.mockResolvedValue(jsonResponse(false, {}));

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-email-error-text").textContent).toBe(
      realm.proviant.t("js.auth.genericError"),
    );
  });

  it("re-enables the button when the request fails", async () => {
    fetchStub.mockRejectedValue(new Error("offline"));

    await submit("ada@example.com");

    expect(submitState()).toEqual({
      disabled: false,
      label: realm.proviant.t("reset.sendResetLink"),
      icon: "bi bi-envelope",
    });
    expect(doc.getElementById("forgot-email-error-text").textContent).toBe(
      realm.proviant.t("js.auth.networkError"),
    );
  });

  it("disables the button while the request is in flight", async () => {
    let settle;
    fetchStub.mockReturnValue(new Promise((resolve) => {
      settle = () => resolve(jsonResponse(true, { message: "Reset link sent." }));
    }));

    doc.getElementById("forgot-email").value = "ada@example.com";
    doc.getElementById("forgot-password-form").dispatchEvent(
      new realm.Event("submit", { bubbles: true, cancelable: true }),
    );

    expect(submitState()).toEqual({
      disabled: true,
      label: realm.proviant.t("js.auth.sending"),
      icon: "bi bi-hourglass-split",
    });

    settle();
    await new Promise((resolve) => setTimeout(resolve, 0));
  });

  // A template that loses the confirmation panel must not leave the user on a
  // blank card: the heading alone still states the outcome.
  it("states the outcome in the heading when the confirmation panel is missing", async () => {
    const markup = PAGE_MARKUP.replace('id="forgot-confirmation"', 'id="forgot-confirmation-gone"');
    expect(markup).not.toBe(PAGE_MARKUP);
    doc.body.innerHTML = markup;
    expect(doc.getElementById("forgot-confirmation")).toBeNull();
    initForgotPassword();
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Reset link sent." }));

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-heading-title").textContent).toBe(
      realm.proviant.t("js.auth.checkYourEmail"),
    );
    expect(doc.getElementById("forgot-heading-sub").textContent).toBe(
      realm.proviant.t("js.auth.resetLinkSentHint"),
    );
    expect(doc.getElementById("forgot-password-form").hidden).toBe(true);
  });

  // Losing the heading and the panel leaves nothing to say, so the page keeps
  // the form instead of blanking itself.
  it("keeps the form when neither the heading nor the panel is there", async () => {
    const markup = PAGE_MARKUP.replace('id="forgot-confirmation"', 'id="forgot-confirmation-gone"')
      .replace('id="forgot-heading-title"', 'id="forgot-heading-title-gone"');
    expect(markup).not.toBe(PAGE_MARKUP);
    doc.body.innerHTML = markup;
    expect(doc.getElementById("forgot-confirmation")).toBeNull();
    expect(doc.getElementById("forgot-heading-title")).toBeNull();
    initForgotPassword();
    fetchStub.mockResolvedValue(jsonResponse(true, { message: "Reset link sent." }));

    await submit("ada@example.com");

    expect(doc.getElementById("forgot-password-form").hidden).toBe(false);
    expect(submitState().disabled).toBe(false);
  });
});

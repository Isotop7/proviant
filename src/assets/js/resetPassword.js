const resetRedirectDelayMs = 3000;

function initResetPassword() {
  const form = document.getElementById("reset-password-form");
  if (!form) {
    return;
  }

  const tokenInput = document.getElementById("reset-token");
  const passwordInput = document.getElementById("reset-password");
  const confirmInput = document.getElementById("reset-password-confirm");
  const errorBox = document.getElementById("reset-password-error");
  const errorText = document.getElementById("reset-password-error-text");
  const confirmErrorBox = document.getElementById("reset-password-confirm-error");
  const confirmErrorText = document.getElementById("reset-password-confirm-error-text");
  const submitBtn = document.getElementById("btn-reset-submit");
  const submitLabel = document.getElementById("btn-reset-label");
  const submitIcon = document.getElementById("btn-reset-icon");
  const headingTitle = document.getElementById("reset-heading-title");
  const headingSub = document.getElementById("reset-heading-sub");
  const confirmation = document.getElementById("reset-confirmation");
  const confirmationMessage = document.getElementById("reset-confirmation-message");
  const routeAuth = form.dataset.routeAuth || "/web/auth";
  // Without a usable attribute the length is the server's to refuse, and that
  // refusal keeps the prose the API sent rather than a half-filled message.
  const parsedMinLength = Number.parseInt(form.dataset.minLength || "", 10);
  const minLength = Number.isInteger(parsedMinLength) ? parsedMinLength : undefined;

  const pwdToggleBtn = document.getElementById("pwd-toggle-btn");
  const pwdEyeIcon = document.getElementById("pwd-eye-icon");
  if (pwdToggleBtn) {
    pwdToggleBtn.addEventListener("click", function () {
      if (!passwordInput) {
        return;
      }
      const showing = passwordInput.type === "text";
      const nextType = showing ? "password" : "text";
      passwordInput.type = nextType;
      if (confirmInput) {
        confirmInput.type = nextType;
      }
      if (pwdEyeIcon) {
        pwdEyeIcon.className = showing ? "bi bi-eye" : "bi bi-eye-slash";
      }
      pwdToggleBtn.setAttribute("aria-pressed", String(!showing));
    });
  }

  function showError(box, text, message) {
    if (!box || !text) {
      return;
    }
    text.textContent = message;
    box.style.display = "flex";
  }

  function clearErrors() {
    if (errorBox) errorBox.style.display = "none";
    if (confirmErrorBox) confirmErrorBox.style.display = "none";
  }

  function restoreSubmit() {
    if (submitBtn) submitBtn.disabled = false;
    if (submitLabel) submitLabel.textContent = proviant.t("reset.submitLabel");
    if (submitIcon) submitIcon.className = "bi bi-check2";
  }

  function showConfirmation() {
    // The heading and the panel are one template block, so a lost panel costs
    // the alert and the link, not the outcome. Losing both leaves nothing to
    // say, and the form stays rather than blanking the page.
    if (!headingTitle && !confirmation) {
      restoreSubmit();
      return;
    }
    if (headingTitle) {
      headingTitle.textContent = proviant.t("js.auth.passwordResetTitle");
    }
    if (headingSub) {
      headingSub.textContent = proviant.t("js.auth.passwordResetHint");
    }
    if (confirmationMessage) {
      confirmationMessage.textContent = proviant.t("js.auth.passwordResetSuccess");
    }
    form.hidden = true;
    if (confirmation) {
      confirmation.hidden = false;
      confirmation.focus();
    }
    // A consumed token in the address bar turns a Back navigation into a form
    // that can only answer "already been used".
    globalThis.history.replaceState(null, "", globalThis.location.pathname);
    setTimeout(function () {
      globalThis.location.href = routeAuth;
    }, resetRedirectDelayMs);
  }

  if (passwordInput) {
    passwordInput.addEventListener("input", function () {
      if (errorBox) errorBox.style.display = "none";
    });
  }
  if (confirmInput) {
    confirmInput.addEventListener("input", function () {
      if (confirmErrorBox) confirmErrorBox.style.display = "none";
    });
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    clearErrors();

    const token = (tokenInput?.value || "").trim();
    const password = passwordInput?.value || "";
    const confirm = confirmInput?.value || "";

    if (minLength !== undefined && (!password || password.length < minLength)) {
      showError(errorBox, errorText, proviant.t("js.auth.passwordMinLength", minLength));
      if (passwordInput) passwordInput.focus();
      return;
    }

    if (password !== confirm) {
      showError(confirmErrorBox, confirmErrorText, proviant.t("js.auth.passwordsMismatch"));
      if (confirmInput) confirmInput.focus();
      return;
    }

    if (submitBtn) submitBtn.disabled = true;
    if (submitLabel) submitLabel.textContent = proviant.t("js.auth.resetting");
    if (submitIcon) submitIcon.className = "bi bi-hourglass-split";

    fetch("/auth/reset-password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token: token, password: password }),
    })
      .then(function (response) {
        return response.json().then(function (data) {
          return { ok: response.ok, status: response.status, data: data };
        });
      })
      .then(function (result) {
        if (result.ok) {
          showConfirmation();
          return;
        }
        showError(errorBox, errorText, proviant.passwordRefusalMessage(result.data, result.status, minLength));
        restoreSubmit();
      })
      .catch(function () {
        showError(errorBox, errorText, proviant.t("js.auth.networkError"));
        restoreSubmit();
      });
  });
}

document.addEventListener("DOMContentLoaded", initResetPassword);

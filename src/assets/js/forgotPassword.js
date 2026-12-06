function initForgotPassword() {
  const form = document.getElementById("forgot-password-form");
  if (!form) {
    return;
  }

  const emailInput = document.getElementById("forgot-email");
  const errorBox = document.getElementById("forgot-email-error");
  const errorText = document.getElementById("forgot-email-error-text");
  const submitBtn = document.getElementById("btn-forgot-submit");
  const submitLabel = document.getElementById("btn-forgot-label");
  const submitIcon = document.getElementById("btn-forgot-icon");
  const headingTitle = document.getElementById("forgot-heading-title");
  const headingSub = document.getElementById("forgot-heading-sub");
  const confirmation = document.getElementById("forgot-confirmation");
  const confirmationMessage = document.getElementById("forgot-confirmation-message");

  function showError(message) {
    if (!errorBox || !errorText) {
      return;
    }
    errorText.textContent = message;
    errorBox.style.display = "flex";
  }

  function clearError() {
    if (errorBox) {
      errorBox.style.display = "none";
    }
  }

  function restoreSubmit() {
    if (submitBtn) {
      submitBtn.disabled = false;
    }
    if (submitLabel) {
      submitLabel.textContent = proviant.t("reset.sendResetLink");
    }
    if (submitIcon) {
      submitIcon.className = "bi bi-envelope";
    }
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
      headingTitle.textContent = proviant.t("js.auth.checkYourEmail");
    }
    if (headingSub) {
      headingSub.textContent = proviant.t("js.auth.resetLinkSentHint");
    }
    if (confirmationMessage) {
      confirmationMessage.textContent = proviant.t("js.auth.resetLinkSentFallback");
    }
    form.hidden = true;
    if (confirmation) {
      confirmation.hidden = false;
      confirmation.focus();
    }
  }

  if (emailInput) {
    emailInput.addEventListener("input", clearError);
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    clearError();

    const mailAddress = (emailInput?.value || "").trim();
    if (!mailAddress) {
      showError(proviant.t("js.auth.enterEmail"));
      if (emailInput) {
        emailInput.focus();
      }
      return;
    }

    if (submitBtn) {
      submitBtn.disabled = true;
    }
    if (submitLabel) {
      submitLabel.textContent = proviant.t("js.auth.sending");
    }
    if (submitIcon) {
      submitIcon.className = "bi bi-hourglass-split";
    }

    fetch("/auth/forgot-password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ mailAddress: mailAddress }),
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
        showError(proviant.passwordRefusalMessage(result.data, result.status));
        restoreSubmit();
      })
      .catch(function () {
        showError(proviant.t("js.auth.networkError"));
        restoreSubmit();
      });
  });
}

document.addEventListener("DOMContentLoaded", initForgotPassword);

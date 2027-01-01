(function () {
    "use strict";

    function initPantryShare() {
        const list = document.getElementById("pantryShareList");
        const btnCreate = document.getElementById("btnCreatePantryShare");
        const modal = document.getElementById("createPantryShareModal");
        const form = document.getElementById("createPantryShareForm");
        const btnSave = document.getElementById("btnSavePantryShare");
        const newLinkDisplay = document.getElementById("newShareLinkDisplay");
        const newLinkValue = document.getElementById("newShareLinkValue");

        if (!list || !btnCreate || !modal) return;

        function t(key, fallback) {
            return window.proviant ? proviant.t(key) : fallback;
        }

        async function loadShares() {
            try {
                const resp = await fetch("/api/v1/pantry-share/tokens", {
                    headers: { "Accept": "application/json" },
                    credentials: "same-origin",
                });
                if (!resp.ok) throw new Error("failed to load");
                const shares = await resp.json();
                renderShares(shares);
            } catch (_) {
                showListError(t("common.error", "Error"));
            }
        }

        function showListError(message) {
            const loadingEl = document.getElementById("pantryShareLoading");
            if (loadingEl) loadingEl.remove();
            list.querySelectorAll(".share-item").forEach(function (el) { el.remove(); });
            const li = document.createElement("li");
            li.className = "list-group-item text-center fg-danger py-5 share-item";
            li.textContent = message;
            list.appendChild(li);
        }

        function renderShares(shares) {
            const loadingEl = document.getElementById("pantryShareLoading");
            if (loadingEl) loadingEl.remove();
            list.querySelectorAll(".share-item").forEach(function (el) { el.remove(); });

            if (!shares || shares.length === 0) {
                const li = document.createElement("li");
                li.className = "list-group-item text-center fg-secondary py-5 share-item";
                li.textContent = t("settings.noShareLinks", "No share links");
                list.appendChild(li);
                return;
            }

            shares.forEach(function (share) {
                const li = document.createElement("li");
                li.className = "list-group-item d-flex justify-content-between align-items-center share-item";
                li.dataset.shareId = share.id;

                const info = document.createElement("div");
                const name = document.createElement("strong");
                name.textContent = share.name;
                const scope = document.createElement("span");
                scope.className = "fg-secondary small ms-2";
                scope.textContent = share.storageLocation || t("settings.shareScopeAll", "All");
                const expiry = document.createElement("span");
                expiry.className = "fg-secondary small d-block";
                expiry.textContent = t("settings.shareExpires", "Expires") + ": " + new Date(share.expiresAt).toLocaleDateString();
                info.appendChild(name);
                info.appendChild(scope);
                info.appendChild(expiry);

                const actions = document.createElement("div");
                actions.className = "d-flex gap-2";

                const btnRotate = document.createElement("button");
                btnRotate.type = "button";
                btnRotate.className = "btn btn-sm btn-outline theme-secondary";
                btnRotate.textContent = t("settings.rotateShare", "Rotate");
                btnRotate.addEventListener("click", function () {
                    btnRotate.disabled = true;
                    rotateShare(share.id).finally(function () { btnRotate.disabled = false; });
                });

                const btnRevoke = document.createElement("button");
                btnRevoke.type = "button";
                btnRevoke.className = "btn btn-sm btn-outline theme-danger";
                btnRevoke.textContent = t("settings.revokeShare", "Revoke");
                btnRevoke.addEventListener("click", function () { revokeShare(share.id); });

                actions.appendChild(btnRotate);
                actions.appendChild(btnRevoke);
                li.appendChild(info);
                li.appendChild(actions);
                list.appendChild(li);
            });
        }

        async function createShare() {
            const name = document.getElementById("inputShareName").value.trim();
            const locationId = document.getElementById("inputShareLocation").value;
            const expiryDays = document.getElementById("inputShareExpiry").value;

            if (!name) return;

            const body = { name: name };
            if (locationId) body.storageLocationId = parseInt(locationId, 10);
            if (expiryDays) body.expiresInDays = parseInt(expiryDays, 10);

            if (btnSave) btnSave.disabled = true;
            try {
                const resp = await fetch("/api/v1/pantry-share/tokens", {
                    method: "POST",
                    headers: { "Content-Type": "application/json", "Accept": "application/json" },
                    credentials: "same-origin",
                    body: JSON.stringify(body),
                });
                if (!resp.ok) {
                    const err = await resp.json();
                    proviant.showFeedback("error", t("common.error", "Error"), err.message || t("common.error", "Error"));
                    return;
                }
                const data = await resp.json();
                newLinkValue.textContent = data.url;
                newLinkDisplay.classList.remove("d-none");
                form.reset();
                loadShares();
            } catch (_) {
                proviant.showFeedback("error", t("common.error", "Error"), t("common.error", "Error"));
            } finally {
                if (btnSave) btnSave.disabled = false;
            }
        }

        async function rotateShare(id) {
            try {
                const resp = await fetch("/api/v1/pantry-share/tokens/" + id + "/rotate", {
                    method: "POST",
                    headers: { "Accept": "application/json" },
                    credentials: "same-origin",
                });
                if (!resp.ok) throw new Error("failed");
                const data = await resp.json();
                newLinkValue.textContent = data.url;
                newLinkDisplay.classList.remove("d-none");
                if (modal && typeof bootstrap !== "undefined") {
                    bootstrap.Dialog.getOrCreateInstance(modal).show();
                }
                proviant.showFeedback("success", t("settings.shareRotated", "Rotated"), "");
            } catch (_) {
                proviant.showFeedback("error", t("common.error", "Error"), t("common.error", "Error"));
            }
        }

        function revokeShare(id) {
            proviant.showConfirm(
                t("settings.revokeShareConfirmTitle", "Revoke share link?"),
                t("settings.revokeShareConfirmMessage", "This link will stop working immediately."),
                function () {
                    fetch("/api/v1/pantry-share/tokens/" + id, {
                        method: "DELETE",
                        headers: { "Accept": "application/json" },
                        credentials: "same-origin",
                    })
                        .then(function (resp) {
                            if (!resp.ok) throw new Error("failed");
                            proviant.showFeedback("success", t("settings.shareRevoked", "Revoked"), "");
                            loadShares();
                        })
                        .catch(function () {
                            proviant.showFeedback("error", t("common.error", "Error"), t("common.error", "Error"));
                        });
                },
                t("settings.revokeShare", "Revoke"),
                "danger"
            );
        }

        btnCreate.addEventListener("click", function () {
            newLinkDisplay.classList.add("d-none");
            form.reset();
            if (typeof bootstrap !== "undefined") {
                bootstrap.Dialog.getOrCreateInstance(modal).show();
            }
        });

        if (btnSave) btnSave.addEventListener("click", createShare);

        loadShares();
    }

    if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", initPantryShare);
    } else {
        initPantryShare();
    }
})();

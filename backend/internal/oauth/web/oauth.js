// Sign-in and sign-out on the OAuth pages, through identity's JSON endpoints; reloads on success.
// identity answers errors as {"error":{"code","message"}}.
"use strict";
const messages = {
  invalid_credentials: "Wrong email or password.",
  email_unverified: "Your email address is not verified yet. Please use the link in the email we sent you.",
  account_pending: "Your account is waiting for approval by an administrator.",
  account_disabled: "Your account is disabled.",
  password_auth_disabled: "Password sign-in is disabled on this instance.",
};

async function post(path, body) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}),
    credentials: "same-origin",
  });
  if (res.ok) return null;
  try { return (await res.json()).error.code || "unknown"; } catch { return "unknown"; }
}

document.addEventListener("DOMContentLoaded", () => {
  const form = document.getElementById("signin");
  if (form) {
    const msg = document.getElementById("signin-message");
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      msg.hidden = true;
      let code;
      try {
        code = await post("/api/v1/auth/login", { email: form.email.value, password: form.password.value });
      } catch { code = "network"; }
      if (!code) return location.reload();
      msg.textContent = messages[code] || "Sign-in failed. Please try again.";
      msg.hidden = false;
    });
  }
  const out = document.getElementById("signout");
  if (out) out.addEventListener("click", async () => {
    try { await post("/api/v1/auth/logout"); } finally { location.reload(); }
  });
});

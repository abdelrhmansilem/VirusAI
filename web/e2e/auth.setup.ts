import { expect, test as setup } from "@playwright/test";

const authFile = "e2e/.auth/user.json";

// Signs in once and saves the session for every other spec. The login goes
// through the web origin, not the engine directly, so the cookies that land in
// the browser context are the ones the app will actually send — the engine sets
// the auth cookie itself (HttpOnly, SameSite=Strict) and the Next dev server
// proxies /api to it.
setup("authenticate", async ({ page, context }) => {
  const res = await page.request.post("/api/auth/login", {
    data: {
      username: "VirusAI",
      password: process.env.VIRUSAI_ADMIN_PASSWORD || "test-password",
    },
  });
  expect(res.ok(), `login failed: ${res.status()} ${await res.text()}`).toBeTruthy();
  const cookies = await context.cookies();
  expect(cookies.some((c) => c.name.includes("virusai_token")), "login left no auth cookie").toBe(true);
  await context.storageState({ path: authFile });
});

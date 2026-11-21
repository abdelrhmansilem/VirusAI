import { expect, test as setup } from "@playwright/test";

const authFile = "e2e/.auth/user.json";

setup("authenticate", async ({ request }) => {
  const res = await request.post("http://127.0.0.1:8790/api/auth/login", {
    data: {
      username: "VirusAI",
      password: process.env.VIRUSAI_ADMIN_PASSWORD || "test-password",
    },
  });
  expect(res.ok()).toBeTruthy();
  const body = await res.json();
  expect(body.token).toBeDefined();
  await request.storageState({ path: authFile });
});

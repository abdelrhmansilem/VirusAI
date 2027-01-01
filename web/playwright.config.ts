import { defineConfig, devices } from "@playwright/test";

// E2E suite for the web console (FR-10 / T3.2).
//
// The suite drives a running pair — the Go engine and this Next app — and starts
// neither of them: a config that boots its own half-configured backend hides the
// failures these specs exist to catch. Point VIRUSAI_E2E_BASE_URL at the web app
// (default http://127.0.0.1:3000) and VIRUSAI_ADMIN_PASSWORD at the engine's
// admin password, then `npm run test:e2e`.
const baseURL = process.env.VIRUSAI_E2E_BASE_URL ?? "http://127.0.0.1:3000";

export default defineConfig({
  testDir: "./e2e",
  // One engine, one admin session: specs run in order rather than racing each
  // other over the same profiles, tasks and findings.
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL,
    storageState: "e2e/.auth/user.json",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "off",
  },
  projects: [
    // The setup project signs in; it cannot inherit the session file it is
    // about to write. Inheriting it made the suite fail on a clean checkout with
    // "Error reading storage state" before any spec ran.
    { name: "setup", testMatch: /auth\.setup\.ts/, use: { storageState: { cookies: [], origins: [] } } },
    { name: "chromium", use: { ...devices["Desktop Chrome"] }, dependencies: ["setup"] },
  ],
});

import { expect, test } from "@playwright/test";

// T3.2 intercept. The first version went to /ide, looked for a proxy tab inside
// an `if`, and asserted nothing when the tab was absent - which it is: the
// workbench lives at /function/proxy. These assert the workbench and the state
// that matters for attribution: with no task selected, nothing is recorded.
test.describe("Proxy workbench and interception", () => {
  test("renders the workbench with its four views", async ({ page }) => {
    await page.goto("/function/proxy");

    await expect(page.getByText("PROXY WORKBENCH")).toBeVisible();
    // The four views are buttons in the workbench, not ARIA tabs.
    for (const view of [/intercept/i, /http history/i, /repeater/i, /scope gate/i]) {
      await expect(page.getByRole("button", { name: view }).first()).toBeVisible();
    }
  });

  test("starts un-attributed, with interception off and nothing recorded", async ({ page }) => {
    await page.goto("/function/proxy");

    await expect(page.getByText(/no attribution task/i)).toBeVisible();
    await expect(page.getByText(/intercept is off/i).first()).toBeVisible();
    await expect(page.getByText(/no requests recorded yet/i)).toBeVisible();
  });

  test("opens the repeater without sending anything", async ({ page }) => {
    await page.goto("/function/proxy");
    await page.getByRole("button", { name: /repeater/i }).first().click();

    // The repeater view is the one with a Send control; opening it must not send.
    const send = page.getByRole("button", { name: /^send$/i });
    await expect(send.first()).toBeVisible();

    // Without an attributed task the workbench refuses to send, and says why:
    // that refusal is the consent boundary, not a silent no-op.
    await send.first().click();
    // The response pane says it in as many words rather than sending anyway.
    await expect(page.getByText(/repeater is fail-closed/i)).toBeVisible();
    await expect(page.getByText(/select the task that owns this target/i)).toBeVisible();
  });
});

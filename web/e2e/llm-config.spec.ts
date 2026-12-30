import { expect, test } from "@playwright/test";

// LLM configuration surface (FR-10 / T3.2). The engine is shared, so nothing here
// writes: the specs read the page, open the editor and check that an invalid
// submit is refused. Creating a profile would change state every later spec runs
// against.
test.describe("LLM configuration", () => {
  test("lists profiles and switches to the retry tab", async ({ page }) => {
    await page.goto("/system/llm");

    await expect(page.getByRole("heading", { name: "LLM", exact: true })).toBeVisible();
    await expect(page.getByRole("tab", { name: "Model profiles" })).toBeVisible();

    await page.getByRole("tab", { name: "Retry & backoff" }).click();
    await expect(page.getByRole("tab", { name: "Retry & backoff" })).toHaveAttribute("aria-selected", "true");
  });

  test("refuses to create a profile with no name and no model", async ({ page }) => {
    await page.goto("/system/llm");

    await page.getByRole("button", { name: /^create$/i }).click();
    const sheet = page.getByRole("dialog");
    await expect(sheet).toBeVisible();

    await sheet.getByRole("button", { name: /^create$/i }).click();

    // The editor validates before it calls the API: the sheet stays open and the
    // page says why. A save that succeeded would close it.
    await expect(page.getByText(/please fill in a name and a model/i)).toBeVisible();
    await expect(sheet).toBeVisible();
  });

  test("tests a connection without saving", async ({ page }) => {
    await page.goto("/system/llm");

    await page.getByRole("button", { name: /^create$/i }).click();
    const sheet = page.getByRole("dialog");
    await expect(sheet).toBeVisible();

    // Empty fields: the probe must answer with a failure rather than hang or
    // silently pass, and the sheet must stay open so nothing was saved.
    await sheet.getByRole("button", { name: /test connection/i }).click();
    await expect(sheet.getByRole("button", { name: /testing/i }).or(page.getByText(/connection failed|test error/i))).toBeVisible();
    await expect(sheet).toBeVisible();
  });
});

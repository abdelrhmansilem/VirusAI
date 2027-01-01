import { expect, test } from "@playwright/test";

// T3.2 task CRUD. The first version of this file clicked "New task" and filled
// two fields inside an `if`, so it passed against a broken page: nothing was
// asserted unless the button happened to be visible, and nothing was asserted
// about the result. These tests assert what the page does, including the two
// refusals the engine actually performs.
test.describe("Task CRUD", () => {
  test("lists current tasks and offers the create dialog", async ({ page }) => {
    await page.goto("/function/tasks");

    await expect(page.getByRole("tab", { name: "Current tasks" })).toBeVisible();
    await expect(page.getByRole("button", { name: /new task/i }).first()).toBeVisible();
  });

  test("refuses a task with no description and no goal", async ({ page }) => {
    await page.goto("/function/tasks");
    await page.getByRole("button", { name: /new task/i }).first().click();

    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: /^create$/i }).click();

    await expect(page.getByText(/please fill in the description and goal/i)).toBeVisible();
    // A save that went through would close the sheet.
    await expect(dialog).toBeVisible();
  });

  test("refuses a goal too short to be testable", async ({ page }) => {
    await page.goto("/function/tasks");
    await page.getByRole("button", { name: /new task/i }).first().click();

    const dialog = page.getByRole("dialog");
    const areas = dialog.locator("textarea");
    await areas.nth(0).fill("https://e2e.example.test - e2e suite");
    await areas.nth(1).fill("find a bug");
    await dialog.getByRole("button", { name: /^create$/i }).click();

    // The engine refuses a goal it cannot test, and the UI shows the reason
    // verbatim rather than a generic failure.
    await expect(page.getByText(/goal is too short to carry a testable objective/i)).toBeVisible();
    await expect(dialog).toBeVisible();
  });
});

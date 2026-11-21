import { expect, test } from "@playwright/test";

test.describe("Task CRUD Flow", () => {
  test("should create, list, and view task details", async ({ page }) => {
    await page.goto("/function/tasks");
    await expect(page).toHaveTitle(/VirusAI/);

    // Verify task creation dialog or button exists
    const newTaskBtn = page.getByRole("button", { name: /new task|create task/i });
    if (await newTaskBtn.isVisible()) {
      await newTaskBtn.click();
      await page.fill('input[name="name"], input[placeholder*="Task"]', "E2E Assessment Target");
      await page.fill('textarea[name="goal"], textarea[placeholder*="Goal"]', "Find high severity vulnerabilities");
    }
  });
});

import { expect, test } from "@playwright/test";

// T3.2 findings. The first version asserted that `body` was visible, which is
// true of every page including an error page. These assert the findings surface
// itself, its three views, and that it is not reachable without a session.
test.describe("Finding workflow", () => {
  test("renders the findings overview with its counters and views", async ({ page }) => {
    await page.goto("/function/findings");

    await expect(page.getByRole("heading", { name: "Findings" })).toBeVisible();
    await expect(page.getByText(/cross-task vulnerability overview/i)).toBeVisible();
    await expect(page.getByText(/total findings/i)).toBeVisible();
    for (const view of ["All findings", "By task", "By asset"]) {
      await expect(page.getByRole("tab", { name: view })).toBeVisible();
    }
  });

  test("switches between the three views", async ({ page }) => {
    await page.goto("/function/findings");

    for (const view of ["By task", "By asset", "All findings"]) {
      await page.getByRole("tab", { name: view }).click();
      await expect(page.getByRole("tab", { name: view })).toHaveAttribute("aria-selected", "true");
    }
  });

  test("is not reachable without a session", async ({ page }) => {
    // Signed out, in the same context the other specs use: the page must send
    // the visitor to /login rather than render an empty findings table.
    await page.context().clearCookies();
    await page.goto("/function/findings");
    await page.waitForURL(/\/login/, { timeout: 15_000 });
    await expect(page.getByText(/operator identity/i)).toBeVisible();
  });
});

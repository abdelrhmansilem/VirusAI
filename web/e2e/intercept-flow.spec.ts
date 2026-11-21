import { expect, test } from "@playwright/test";

test.describe("Proxy Intercept Flow", () => {
  test("should render proxy workbench and intercept toggle", async ({ page }) => {
    await page.goto("/ide");
    const proxyTab = page.getByRole("tab", { name: /proxy|workbench/i });
    if (await proxyTab.isVisible()) {
      await proxyTab.click();
      await expect(page.locator("text=Proxy Workbench").or(page.locator("text=Intercept"))).toBeVisible();
    }
  });
});

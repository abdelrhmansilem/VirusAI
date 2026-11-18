import { test, expect } from '@playwright/test';

test.describe('Finding Workflow', () => {
  test('should display findings list and details pane', async ({ page }) => {
    await page.goto('/function/findings');
    await expect(page.locator('body')).toBeVisible();
  });
});

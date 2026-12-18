import { expect, test } from '@playwright/test';

import { createProfileItems, signUp } from './helpers';

test('onboarding completes registration and updates current profile gaps', async ({
  page,
}) => {
  await signUp(page);
  const items = await createProfileItems(page);

  await page.goto('/profile/current');
  await expect(
    page.getByRole('heading', { name: 'Organizational Profile' }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Current maturity checklist' }),
  ).toBeVisible();

  for (const [index, item] of items.entries()) {
    // The level control debounces a PUT (~500ms); wait for it to land before
    // navigating to Gap so the persisted current_level is reflected.
    await Promise.all([
      page.waitForResponse(
        (response) =>
          response.url().includes(`/profile/items/${item.id}`) &&
          response.request().method() === 'PUT' &&
          response.ok(),
      ),
      page
        .getByRole('button', {
          name: `Set current level ${index + 1} for ${item.title}`,
        })
        .click(),
    ]);
  }

  await expect(
    page.getByText('Changes are saved automatically.'),
  ).toBeVisible();
  await expect(page.getByText('E2E-GOV')).toBeVisible();
  await expect(page.getByText('E2E-MAP')).toBeVisible();
  await expect(page.getByText('E2E-MSR')).toBeVisible();
  await expect(page.getByText('E2E-MNG')).toBeVisible();

  await page
    .getByRole('navigation', { name: 'Organizational profile sections' })
    .getByRole('link', { name: 'Gap Analysis' })
    .click();
  await expect(
    page.getByRole('heading', { name: 'Organizational Profile' }),
  ).toBeVisible();
  await expect(page.getByText(/\d+ GAPS/)).toBeVisible();
  await expect(page.getByText(/1 HIGH/)).toBeVisible();
  await expect(page.getByText(/1 MEDIUM/)).toBeVisible();
  await expect(page.getByText(/1 LOW/)).toBeVisible();
  await expect(
    page.getByRole('row', {
      name: /E2E governance policy baseline 1 4 \+3 high/i,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole('row', {
      name: /E2E AI inventory baseline 2 4 \+2 medium/i,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole('row', { name: /E2E measurement baseline 3 4 \+1 low/i }),
  ).toBeVisible();
  await expect(
    page.getByRole('row', { name: /E2E management baseline 4 4 0 none/i }),
  ).toBeVisible();
});

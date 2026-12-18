import { expect, test } from '@playwright/test';

import { signUp } from './helpers';

// G01 partial: persistence and display only. Versioned policy approval and
// binding a project decision to the policy remain open product work.
test('G01 Given a governance manager, when policy is recorded, then it remains visible after reload', async ({
  page,
}) => {
  await signUp(page);
  const title = `G01 AI policy ${Date.now()}`;

  await page.goto('/governance');
  await page.getByRole('button', { name: 'New artifact' }).click();
  const drawer = page.getByRole('complementary', {
    name: 'Create governance item',
  });
  await drawer.getByLabel('Title').fill(title);
  await drawer.getByLabel('Type').selectOption('ai_policy');
  await drawer
    .getByLabel('Description')
    .fill('Human review is required for deployment decisions.');
  await drawer.getByLabel('Status').selectOption('active');
  await drawer.getByLabel('Next review').fill('2027-06-01');
  await drawer.getByRole('button', { name: 'Save' }).click();

  const row = page.getByRole('row', { name: new RegExp(title) });
  await expect(row).toContainText('Active');
  await page.reload();
  await expect(row).toContainText('Active');
  await expect(row).toContainText('Jun 1, 2027');
});

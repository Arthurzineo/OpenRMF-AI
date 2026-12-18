import { expect, test } from '@playwright/test';

import { signUp } from './helpers';

// G02 partial: plan, approval, execution and status are observable in the UI.
// Structured supplier inventory and legacy reconciliation remain open outcomes.
test('G02 Given an active AI project, when governance approves and executes its retirement, then the decision persists after reload', async ({
  page,
}) => {
  await signUp(page);
  const name = `G02 Retirement ${Date.now()}`;

  await page.goto('/projects');
  await page.getByRole('button', { name: 'New project' }).click();
  const create = page.getByRole('dialog', { name: 'Create project' });
  await create.getByLabel('Name', { exact: true }).fill(name);
  await create.getByLabel('AI type').selectOption('rag');
  await create.getByLabel('Status').selectOption('in_production');
  await create.getByLabel('Environment').selectOption('production');
  await create.getByLabel('Provider').fill('E2E Supplier');
  await create.getByRole('button', { name: 'Create' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();

  await page.getByRole('button', { name: 'Edit project' }).click();
  const edit = page.getByRole('dialog', { name: 'Edit project' });
  await expect(
    edit.getByLabel('Status').locator('option[value="retired"]'),
  ).toHaveCount(0);
  await edit
    .getByLabel('Communication to affected users')
    .fill('Notify users before shutdown');
  await edit
    .getByLabel('Rollback or service continuity')
    .fill('Restore previous service');
  await edit
    .getByLabel('Record and data retention')
    .fill('Retain records for 90 days');
  await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().includes('/api/v1/projects/') &&
        response.request().method() === 'PUT' &&
        response.ok(),
    ),
    edit.getByRole('button', { name: 'Save project' }).click(),
  ]);

  await expect(
    page.getByRole('button', { name: 'Approve retirement plan' }),
  ).toBeEnabled();
  await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().endsWith('/retirement/approve') && response.ok(),
    ),
    page.getByRole('button', { name: 'Approve retirement plan' }).click(),
  ]);
  await expect(
    page.getByRole('button', { name: 'Confirm retirement execution' }),
  ).toBeVisible();
  await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().endsWith('/retirement/execute') && response.ok(),
    ),
    page.getByRole('button', { name: 'Confirm retirement execution' }).click(),
  ]);

  await page.reload();
  await expect(page.getByText('Retired', { exact: true })).toBeVisible();
  await expect(page.getByText('Retirement approval')).toBeVisible();
  await expect(page.getByText('Retirement execution')).toBeVisible();
  await expect(page.getByText('Notify users before shutdown')).toBeVisible();
  await expect(page.getByText('Restore previous service')).toBeVisible();
  await expect(page.getByText('Retain records for 90 days')).toBeVisible();

  await page.goto('/projects');
  const filters = page.getByRole('region', { name: 'Project filters' });
  await filters.getByLabel('Environment').selectOption('production');
  await filters.getByLabel('Supplier').fill('e2e supplier');
  await filters.getByLabel('Status').selectOption('retired');
  await expect(page.getByRole('row', { name: new RegExp(name) })).toBeVisible();
});

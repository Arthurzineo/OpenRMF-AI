import { expect, test } from '@playwright/test';

import { signUp } from './helpers';

test('G02 Given an external dependency, when the owner records and ends it, then history persists and retirement waits for exit', async ({
  page,
}) => {
  await signUp(page);
  const name = `G02 Supplier ${Date.now()}`;
  await page.goto('/projects');
  await page.getByRole('button', { name: 'New project' }).click();
  const create = page.getByRole('dialog', { name: 'Create project' });
  await create.getByLabel('Name', { exact: true }).fill(name);
  await create.getByLabel('AI type').selectOption('rag');
  await create.getByLabel('Status').selectOption('in_production');
  await create.getByLabel('Environment').selectOption('production');
  await create.getByRole('button', { name: 'Create' }).click();
  await expect(page.getByRole('heading', { name })).toBeVisible();

  const inventory = page.getByRole('region', { name: 'Supplier inventory' });
  await inventory.getByRole('button', { name: 'Add supplier' }).click();
  const form = inventory.getByRole('form', { name: 'Add supplier' });
  await form.getByLabel('Name').fill('Model API');
  await form.getByLabel('Component').fill('Foundation model');
  await form.getByLabel('Purpose').fill('Generate draft answers');
  await form.getByLabel('Data access').selectOption('personal');
  await form.getByLabel('Criticality').selectOption('high');
  await form.getByLabel('Contingency plan').fill('Manual review queue');
  await form.getByRole('button', { name: 'Save supplier' }).click();
  await expect(inventory.getByRole('row', { name: /Model API/ })).toBeVisible();

  await page.getByRole('button', { name: 'Edit project' }).click();
  const edit = page.getByRole('dialog', { name: 'Edit project' });
  await edit.getByLabel('Communication to affected users').fill('Notify users');
  await edit
    .getByLabel('Rollback or service continuity')
    .fill('Restore service');
  await edit.getByLabel('Record and data retention').fill('Retain records');
  await edit.getByRole('button', { name: 'Save project' }).click();
  await expect(
    page.getByRole('button', { name: 'Approve retirement plan' }),
  ).toBeEnabled();
  await page.getByRole('button', { name: 'Approve retirement plan' }).click();
  await expect(
    page.getByRole('button', { name: 'Confirm retirement execution' }),
  ).toBeVisible();
  const blocked = page.waitForResponse((response) =>
    response.url().endsWith('/retirement/execute'),
  );
  await page
    .getByRole('button', { name: 'Confirm retirement execution' })
    .click();
  expect((await blocked).status()).toBe(409);

  page.on('dialog', (dialog) =>
    dialog.accept(
      dialog.type() === 'prompt' ? 'Export data and revoke access' : undefined,
    ),
  );
  await inventory.getByRole('button', { name: 'End supplier' }).click();
  await expect(inventory.getByRole('row', { name: /Model API/ })).toContainText(
    'ended',
  );
  await expect(
    page.getByRole('button', { name: 'Approve retirement plan' }),
  ).toBeEnabled();
  await page.getByRole('button', { name: 'Approve retirement plan' }).click();
  await page
    .getByRole('button', { name: 'Confirm retirement execution' })
    .click();
  await expect(page.getByText('Retired', { exact: true })).toBeVisible();

  await page.reload();
  await expect(inventory.getByRole('row', { name: /Model API/ })).toContainText(
    'Export data and revoke access',
  );
  await expect(
    inventory.getByRole('button', { name: 'Add supplier' }),
  ).toHaveCount(0);
});

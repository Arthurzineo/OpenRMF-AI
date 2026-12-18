import { signUp } from './helpers';
import { expect, test } from '@playwright/test';

test('platform owner provisions a pending institution through the real API', async ({
  page,
  browser,
}) => {
  const email = process.env.P050_REAL_E2E_EMAIL;
  const password = process.env.P050_REAL_E2E_PASSWORD;
  const api = process.env.VITE_API_BASE_URL;
  test.skip(
    !email ||
      !password ||
      process.env.P050_REAL_E2E_ISOLATED !== '1' ||
      (api !== 'http://localhost:18080/api/v1' &&
        !(
          api === 'http://127.0.0.1:18091/api/v1' &&
          process.env.E2E_BASE_URL === 'http://127.0.0.1:15201'
        )),
    'Requires explicit opt-in, isolated loopback API/PostgreSQL and bootstrapped synthetic owner',
  );
  test.setTimeout(100000);
  const member = await browser.newPage();
  const { orgName } = await signUp(member);
  await member.close();
  const institution = `P050 Browser ${Date.now()}`;
  await page.goto('/login');
  await page.getByLabel('Email').fill(email!);
  await page.getByLabel('Password').fill(password!);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.goto('/platform');
  await expect(
    page.getByRole('heading', { name: 'Institution administration' }),
  ).toBeVisible();
  await page.getByLabel('Institution name').fill(institution);
  await page
    .getByLabel('First administrator email')
    .fill(`first-${Date.now()}@example.test`);
  const responsePromise = page.waitForResponse(
    (response) =>
      response.url().endsWith('/api/v1/platform/organizations') &&
      response.request().method() === 'POST',
  );
  await page.getByRole('button', { name: 'Create and invite' }).click();
  const response = await responsePromise;
  expect(response.status()).toBe(201);
  expect(response.request().headers()['x-organization-id']).toBeUndefined();
  const raw = await response.text();
  expect(raw).not.toMatch(/token|password|admin_email/i);
  await expect(page.getByText(institution)).toBeVisible();
  await page.reload();
  await expect(page.getByText(institution)).toBeVisible();
  await expect(
    page
      .locator('.platform-admin-org')
      .filter({ hasText: institution })
      .getByText('pending activation', { exact: false }),
  ).toBeVisible();

  const card = page
    .locator('.platform-admin-org')
    .filter({ hasText: institution });
  await card.getByRole('button', { name: 'Resend invitation' }).click();
  await expect(page.getByText(/at least 5 minutes/)).toBeVisible();
  const active = page
    .locator('.platform-admin-org')
    .filter({ hasText: orgName });
  for (const [action, reason, status] of [
    ['Suspend', 'policy', 'suspended'],
    ['Resume', 'operational', 'active'],
  ]) {
    await active.getByRole('button', { name: action, exact: true }).click();
    await active.getByLabel('Reason for status change').selectOption(reason);
    await active
      .getByRole('button', { name: 'Confirm ' + action.toLowerCase() })
      .click();
    await expect(active.getByText(status, { exact: true })).toBeVisible();
    await page.reload();
    await expect(active.getByText(status, { exact: true })).toBeVisible();
  }
});

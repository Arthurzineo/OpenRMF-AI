import { expect, test, type Page } from '@playwright/test';

import { checkPage } from './accessibility-helpers';
type Role = 'owner' | 'auditor' | 'denied';
async function mockPlatform(page: Page, role: Role) {
  let organizations = [
    {
      id: '11111111-1111-4111-8111-111111111111',
      name: 'Research Institute',
      slug: 'research-institute',
      status: 'active',
      members_band: '1-4',
      projects_band: '0',
      has_admin: true,
      as_of: new Date().toISOString(),
    },
  ];
  const requests: {
    path: string;
    orgHeader: string | undefined;
    body?: unknown;
  }[] = [];
  await page.context().addCookies([
    {
      name: 'openrmf_csrf',
      value: 'e2e-csrf',
      domain: new URL(process.env.E2E_BASE_URL ?? 'http://localhost:5173')
        .hostname,
      path: '/',
    },
  ]);
  await page.route('**/api/v1/**', async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace('/api/v1', '');
    requests.push({
      path,
      orgHeader: request.headers()['x-organization-id'],
      body: request.method() === 'POST' ? request.postDataJSON() : undefined,
    });
    const headers = {
      'access-control-allow-origin': 'http://localhost:5173',
      'access-control-allow-credentials': 'true',
      'access-control-allow-headers':
        'Content-Type,X-CSRF-Token,Idempotency-Key',
      'access-control-allow-methods': 'GET,POST,OPTIONS',
      'content-type': 'application/json',
    };
    if (request.method() === 'OPTIONS') {
      await route.fulfill({ status: 204, headers });
      return;
    }
    if (path === '/auth/me') {
      await route.fulfill({
        headers,
        json: {
          data: {
            user: {
              id: 'operator',
              name: 'Operator',
              email: 'operator@example.test',
            },
            organizations: [],
          },
        },
      });
      return;
    }
    if (path === '/platform/me') {
      await route.fulfill(
        role === 'denied'
          ? {
              status: 403,
              headers,
              json: { error: { code: 'FORBIDDEN', message: 'Access denied' } },
            }
          : { headers, json: { data: { role } } },
      );
      return;
    }
    if (path === '/platform/summary') {
      await route.fulfill({
        headers,
        json: {
          data: {
            organizations: organizations.length,
            active: 1,
            pending: organizations.length - 1,
            suspended: 0,
            delivery_pending: 0,
            delivery_failed: 0,
            as_of: new Date().toISOString(),
          },
        },
      });
      return;
    }
    if (path === '/platform/organizations' && request.method() === 'POST') {
      const body = request.postDataJSON() as { name: string };
      organizations = [
        ...organizations,
        {
          id: '22222222-2222-4222-8222-222222222222',
          name: body.name,
          slug: 'new-institution',
          status: 'pending_activation',
          members_band: '0',
          projects_band: '0',
          has_admin: false,
          as_of: new Date().toISOString(),
        },
      ];
      await route.fulfill({
        status: 201,
        headers,
        json: { data: organizations[1] },
      });
      return;
    }
    if (path === '/platform/organizations') {
      await route.fulfill({
        headers,
        json: { data: organizations, meta: { page: 1, total_pages: 1 } },
      });
      return;
    }
    if (
      path ===
        '/platform/organizations/11111111-1111-4111-8111-111111111111/suspend' &&
      request.method() === 'POST'
    ) {
      organizations = organizations.map((org) =>
        org.id === '11111111-1111-4111-8111-111111111111'
          ? { ...org, status: 'suspended' }
          : org,
      );
      await route.fulfill({ headers, json: { data: organizations[0] } });
      return;
    }
    if (path.endsWith('/resume') && request.method() === 'POST') {
      organizations[0].status = 'active';
      await route.fulfill({ headers, json: { data: organizations[0] } });
      return;
    }
    if (path === '/platform/audit') {
      await route.fulfill({
        headers,
        json: { data: [], meta: { page: 1, total_pages: 1 } },
      });
      return;
    }
    await route.fulfill({
      status: 404,
      headers,
      json: { error: { code: 'NOT_FOUND' } },
    });
  });
  return requests;
}

test('platform operator sees only banded metadata and can queue an institution', async ({
  page,
}) => {
  const requests = await mockPlatform(page, 'owner');
  await page.goto('/platform');
  await expect(
    page.getByRole('heading', { name: 'Institution administration' }),
  ).toBeVisible();
  await expect(page.getByText('Research Institute')).toBeVisible();
  await expect(page.getByText(/Members: 1-4/)).toBeVisible();
  for (const width of [320, 768, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    expect.soft(await checkPage(page)).toEqual([]);
  }
  await page.getByLabel('Institution name').fill('New Institution');
  await page.getByLabel('First administrator email').fill('first@example.test');
  await page.getByRole('button', { name: 'Create and invite' }).click();
  await expect(page.getByText('New Institution')).toBeVisible();
  await page.reload();
  await expect(page.getByText('New Institution')).toBeVisible();
  expect(
    requests
      .filter((item) => item.path.startsWith('/platform/'))
      .every((item) => !item.orgHeader),
  ).toBe(true);
});

test('auditor has no mutation controls and tenant admin is denied', async ({
  page,
}) => {
  await mockPlatform(page, 'auditor');
  await page.goto('/platform');
  await expect(page.getByText('Research Institute')).toBeVisible();
  await expect(
    page.getByRole('button', { name: 'Create and invite' }),
  ).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Suspend' })).toHaveCount(0);
});

test('tenant admin cannot see platform metrics', async ({ page }) => {
  await mockPlatform(page, 'denied');
  await page.goto('/platform');
  await expect(
    page.getByRole('heading', { name: 'Platform access denied' }),
  ).toBeVisible();
  await expect(page.getByText('Research Institute')).toHaveCount(0);
});

test('suspension needs an explicit reason that survives the API request', async ({
  page,
}) => {
  const requests = await mockPlatform(page, 'owner');
  await page.goto('/platform');
  await page.getByRole('button', { name: 'Suspend' }).click();
  await expect(page.getByLabel('Reason for status change')).toBeVisible();
  await page.getByLabel('Reason for status change').selectOption('policy');
  await page.getByRole('button', { name: 'Confirm suspend' }).click();
  await expect(page.getByText('Status: suspended')).toBeVisible();
  const suspension = requests.find((item) => item.path.endsWith('/suspend'));
  expect(suspension?.body).toEqual({ reason_code: 'policy' });
  await page.getByRole('button', { name: 'Resume' }).click();
  await page.getByLabel('Reason for status change').selectOption('operational');
  await page.getByRole('button', { name: 'Confirm resume' }).click();
  await expect(page.getByText('Status: active')).toBeVisible();
  expect(requests.find((r) => r.path.endsWith('/resume'))?.body).toEqual({
    reason_code: 'operational',
  });
});

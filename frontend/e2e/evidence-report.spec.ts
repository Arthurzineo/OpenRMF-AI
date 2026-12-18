import { expect, test } from '@playwright/test';

import { apiRequest, createRisk, sessionFromPage, signUp } from './helpers';

test('evidence center attaches URL evidence and reports preview markdown', async ({
  page,
}) => {
  await signUp(page);
  const suffix = Date.now();
  const riskTitle = `E2E evidence risk ${suffix}`;
  const evidenceName = `E2E URL evidence ${suffix}`;
  const reportTitle = `E2E treatment plan ${suffix}`;
  const risk = await createRisk(page, riskTitle);

  await page.goto('/evidence');
  await expect(
    page.getByRole('heading', { name: 'Evidence Center' }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Attach evidence' }).click();
  const attachDialog = page.getByRole('complementary', {
    name: 'Attach evidence',
  });
  await attachDialog.getByRole('tab', { name: 'URL' }).click();
  await attachDialog.getByLabel('Related entity type').selectOption('risk');
  await attachDialog
    .getByLabel('Related entity', { exact: true })
    .selectOption(risk.id);
  await attachDialog.getByLabel('Evidence type').selectOption('link');
  await attachDialog.getByLabel('Name').fill(evidenceName);
  await attachDialog
    .getByLabel('Description')
    .fill('URL-only evidence attached by Playwright.');
  await attachDialog
    .getByLabel('URL', { exact: true })
    .fill(`https://example.test/evidence/${suffix}`);
  await attachDialog.getByRole('button', { name: 'Attach' }).click();

  await expect(page.getByText(evidenceName)).toBeVisible();
  await expect(
    page.getByRole('row').filter({ hasText: evidenceName }),
  ).toContainText(riskTitle);
  await expect(page.getByRole('button', { name: 'Open URL' })).toBeVisible();

  await page.goto('/reports');
  await expect(
    page.getByRole('heading', { name: 'Reports', exact: true }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Generate report' }).click();
  const reportDialog = page.getByRole('complementary', {
    name: 'Generate report',
  });
  await reportDialog.getByLabel('Type').selectOption('risk_treatment_plan');
  await reportDialog.getByLabel('Title').fill(reportTitle);
  await reportDialog.getByRole('button', { name: 'Generate' }).click();

  const markdownPreview = page.locator('.reports-markdown');
  await expect(
    markdownPreview.getByRole('heading', { name: reportTitle }),
  ).toBeVisible();
  await expect(markdownPreview).toContainText('risk_treatment_plan');
  await page.emulateMedia({ media: 'print' });
  await expect(page.locator('.report-print')).toContainText(
    'risk_treatment_plan',
  );
  await expect(page.locator('#root')).toBeHidden();
  const pdf = await page.pdf({ format: 'A4' });
  expect(pdf.subarray(0, 5).toString()).toBe('%PDF-');
  await page.emulateMedia({ media: 'screen' });
  await expect(
    page.getByRole('button', { name: 'Print / Save PDF' }),
  ).toBeEnabled();
  await expect(
    page.getByRole('button', { name: 'Download Markdown' }),
  ).toBeVisible();

  await page.goto('/evidence');
  const evidenceRow = page.getByRole('row').filter({ hasText: evidenceName });
  await expect(evidenceRow).toBeVisible();
  page.once('dialog', (dialog) => void dialog.dismiss());
  await evidenceRow.getByRole('button', { name: 'Delete evidence' }).click();
  await expect(evidenceRow).toBeVisible();
  page.once('dialog', (dialog) => void dialog.accept());
  await evidenceRow.getByRole('button', { name: 'Delete evidence' }).click();
  await expect(evidenceRow).toHaveCount(0);
  await page.reload();
  await expect(page.getByText(evidenceName)).toHaveCount(0);
});

test('evidence center preserves the evidence valid until date', async ({
  page,
}) => {
  await signUp(page);
  const suffix = Date.now();
  const risk = await createRisk(page, `E2E evidence validity risk ${suffix}`);
  const evidenceName = `E2E valid evidence ${suffix}`;

  await page.goto('/evidence');
  await expect(
    page.getByRole('heading', { name: 'Evidence Center' }),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Attach evidence' }).click();
  const attachDialog = page.getByRole('complementary', {
    name: 'Attach evidence',
  });
  await attachDialog.getByRole('tab', { name: 'URL' }).click();
  await attachDialog.getByLabel('Related entity type').selectOption('risk');
  await attachDialog
    .getByLabel('Related entity', { exact: true })
    .selectOption(risk.id);
  await attachDialog.getByLabel('Evidence type').selectOption('link');
  await attachDialog.getByLabel('Name').fill(evidenceName);
  await attachDialog
    .getByLabel('URL', { exact: true })
    .fill(`https://example.test/valid-evidence/${suffix}`);
  await attachDialog.getByLabel('Valid until (optional)').fill('2030-12-31');
  await attachDialog.getByRole('button', { name: 'Attach' }).click();

  const evidenceRow = page.getByRole('row').filter({ hasText: evidenceName });
  await expect(evidenceRow).toBeVisible();
  await expect(evidenceRow.getByRole('cell').nth(5)).toHaveText('2030-12-31');

  // Exercise the actual proxy and storage, not just the Go multipart handler.
  const session = await sessionFromPage(page);
  if (!session.csrfToken) throw new Error('Missing CSRF cookie');
  const headers = { 'X-Organization-ID': session.orgId };
  const buffer = Buffer.alloc(2 * 1024 * 1024, 65);
  const upload = await page.request.post('/api/v1/evidences/', {
    headers: { ...headers, 'X-CSRF-Token': session.csrfToken },
    multipart: {
      related_entity_type: 'risk',
      related_entity_id: risk.id,
      evidence_type: 'document',
      name: 'Synthetic record',
      file: { name: 'review.txt', mimeType: 'text/plain', buffer },
    },
  });
  expect(upload.status()).toBe(201);
  const { data } = await upload.json();
  const path = '/api/v1/evidences/' + data.id;
  try {
    const download = await page.request.get(path + '/download', { headers });
    expect(download.status()).toBe(200);
    expect((await download.body()).equals(buffer)).toBe(true);
  } finally {
    await apiRequest(page, 'DELETE', path);
  }
});

test('dashboard flags upcoming governance reviews and open risks above active appetite', async ({
  page,
}) => {
  await signUp(page);
  await createRisk(page, 'Threshold test');
  const policy = await apiRequest<{ id: string }>(
    page,
    'POST',
    '/api/v1/governance/items',
    {
      type: 'risk_appetite',
      title: 'Operational risk limit',
      status: 'active',
      severity_limit: 8,
      next_review_at: new Date(Date.now() + 86400000).toISOString(),
    },
  );
  await page.goto('/dashboard');
  await expect(
    page.getByRole('link', { name: /1 risk above severity limit 8/ }),
  ).toBeVisible();
  await expect(
    page.getByRole('link', { name: /1 governance review overdue/ }),
  ).toBeVisible();
  await page
    .getByRole('link', { name: /1 risk above severity limit 8/ })
    .click();
  await expect(page.getByText(/Threshold test/).first()).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'Clear alert filter' }),
  ).toBeVisible();
  await page.goto('/dashboard');
  await page.getByRole('link', { name: /1 governance review overdue/ }).click();
  await expect(page.getByText('Operational risk limit').first()).toBeVisible();
  await page.goto('/dashboard');
  await expect(
    page.getByRole('link', { name: /1 governance review overdue/ }),
  ).toBeVisible();
  await apiRequest(page, 'PUT', '/api/v1/governance/items/' + policy.id, {
    type: 'risk_appetite',
    severity_limit: 9,
  });
  await page.reload();
  await expect(
    page.getByRole('link', { name: /1 governance review overdue/ }),
  ).toBeVisible();
  await expect(page.getByText(/above severity limit/)).toHaveCount(0);
});

test('revoking sessions invalidates a second authenticated browser context', async ({
  page,
  browser,
}) => {
  await signUp(page);
  const second = await browser.newContext({
    storageState: await page.context().storageState(),
  });
  try {
    const other = await second.newPage();
    await other.goto('/dashboard');
    await expect(
      other.getByRole('heading', { name: 'Executive overview' }),
    ).toBeVisible();
    await page.getByRole('button', { name: 'Account settings' }).click();
    await page.getByRole('button', { name: 'Log out everywhere' }).click();
    await expect(page).toHaveURL(/\/login$/);
    const response = await other.request.get('/api/v1/auth/me');
    expect(response.status()).toBe(401);
  } finally {
    await second.close();
  }
});

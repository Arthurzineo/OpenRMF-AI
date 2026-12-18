import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { apiRequest, createRisk, signUp, sessionFromPage } from './helpers';
import { checkPage } from './accessibility-helpers';

const types = [
  'organizational_maturity',
  'current_vs_target',
  'gap_analysis',
  'ai_project',
  'risk_register',
  'risk_treatment_plan',
  'pending_evidence',
];
type EventRow = {
  entityId: string;
  userId: string;
  action: string;
  metadata?: { format: string };
};
test('seven report snapshots, keyboard preview, print, downloads and tenant audit', async ({
  page,
  browser,
  browserName,
}) => {
  test.setTimeout(150000);
  await signUp(page);
  const project = await apiRequest<{ id: string }>(
    page,
    'POST',
    '/api/v1/projects/',
    { name: 'Synthetic project', ai_type: 'rag', status: 'draft' },
  );
  await createRisk(
    page,
    'Risco | validação ![test](https://invalid.example/image)',
    project.id,
  );
  const reports = [];
  for (const type of types) {
    const title = 'Análise ' + type;
    const { id } = await apiRequest<{ id: string }>(
      page,
      'POST',
      '/api/v1/reports/generate',
      {
        type,
        title,
        filters: type === 'ai_project' ? { project_id: project.id } : {},
      },
    );
    reports.push({ title, id, type });
  }
  await page.goto('/reports');
  for (const { title, id, type } of reports) {
    const path = '/api/v1/reports/' + id;
    const detail = await apiRequest<{
      content: unknown;
      parameters: unknown;
      generated_by: string;
      generated_at: string;
    }>(page, 'GET', path);
    const pending = page.waitForResponse((r) =>
      r.url().endsWith(path + '/export/markdown'),
    );
    await page.getByRole('button', { name: title, exact: true }).press('Enter');
    const preview = await pending;
    expect(preview.status()).toBe(200);
    expect(preview.headers()['cache-control']).toContain('no-store');
    const markdown = await preview.text();
    await expect(page.locator('.reports-markdown h1')).toHaveText(title);
    if (type === 'risk_register') {
      await expect(
        page
          .locator('.reports-markdown tbody tr')
          .first()
          .locator('td')
          .first(),
      ).toContainText('Risco | validação');
      await expect(page.locator('.reports-markdown img')).toHaveCount(0);
    }
    for (const format of ['JSON', 'Markdown']) {
      const saving = page.waitForEvent('download');
      await page.getByRole('button', { name: 'Download ' + format }).click();
      const download = await saving;
      expect(download.suggestedFilename()).toBe(
        'report-' + id + (format === 'JSON' ? '.json' : '.md'),
      );
      const raw = await readFile(await download.path(), 'utf8');
      if (format === 'JSON')
        expect(JSON.parse(raw)).toEqual({
          id,
          type,
          name: title,
          content: detail.content,
          parameters: detail.parameters,
          generated_at: detail.generated_at,
          generated_by: detail.generated_by,
        });
      else expect(raw).toBe(markdown);
    }
    await page.emulateMedia({ media: 'print' });
    await expect(page.locator('.report-print h1')).toHaveText(title);
    if (browserName === 'chromium')
      expect((await page.pdf()).subarray(0, 5).toString()).toBe('%PDF-');
    await page.emulateMedia({ media: 'screen' });
    const events = await apiRequest<EventRow[]>(
      page,
      'GET',
      '/api/v1/audit/logs?entity_type=report&entity_id=' + id,
    );
    expect(events.map((e) => e.action).sort()).toEqual([
      'created',
      'export_requested',
      'export_requested',
      'export_requested',
    ]);
    expect(
      events.every(
        (e) => e.entityId === id && e.userId === detail.generated_by,
      ),
    ).toBe(true);
    expect(
      events
        .filter((e) => e.action === 'export_requested')
        .map((e) => e.metadata),
    ).toEqual([
      { format: 'markdown' },
      { format: 'json' },
      { format: 'markdown' },
    ]);
  }
  await page.setViewportSize({ width: 360, height: 800 });
  expect.soft(await checkPage(page)).toEqual([]);
  await page.goto('/organization/activity');
  await page.getByLabel('Entity type').selectOption('report');
  await page.getByLabel('Event action').selectOption('export_requested');
  await expect(page.getByText('21 EVENTS')).toBeVisible();
  await page.locator('summary').first().click();
  await expect(page.getByText('Format: markdown').first()).toBeVisible();
  expect.soft(await checkPage(page)).toEqual([]);
  const other = await browser.newPage();
  try {
    await signUp(other);
    const { orgId } = await sessionFromPage(other);
    for (const suffix of ['', '/export/json', '/export/markdown']) {
      const response = await other.request.get(
        '/api/v1/reports/' + reports[0].id + suffix,
        { headers: { 'X-Organization-ID': orgId } },
      );
      expect(response.status()).toBe(404);
    }
    expect(
      await apiRequest(other, 'GET', '/api/v1/audit/logs?entity_type=report'),
    ).toEqual([]);
  } finally {
    await other.close();
  }
});

import { expect, test } from '@playwright/test';
import { apiRequest, sessionFromPage, signUp } from './helpers';

test('bounded local load: isolated operational queues and project reviews', async ({
  browser,
  baseURL,
}) => {
  test.skip(
    process.env.RMF_LOCAL_LOAD !== '1' ||
      !['http://localhost:15188', 'http://localhost:15189'].includes(
        baseURL ?? '',
      ),
    'Explicit opt-in on the disposable local stack only.',
  );
  test.setTimeout(90000);
  const pages = await Promise.all([browser.newPage(), browser.newPage()]);
  try {
    const tenants = await Promise.all(
      pages.map(async (page) => {
        await signUp(page);
        const { orgId } = await sessionFromPage(page);
        const name = 'Fixture ' + crypto.randomUUID();
        const project = await apiRequest<{ id: string }>(
          page,
          'POST',
          '/api/v1/projects/',
          { name, status: 'draft', ai_type: 'rag' },
        );
        const operations = '/api/v1/projects/' + project.id + '/operations';
        await apiRequest(page, 'POST', operations, {
          kind: 'incident',
          severity: 'medium',
          note: name,
        });
        return { page, orgId, project, name, operations };
      }),
    );
    expect(tenants[0].orgId).not.toBe(tenants[1].orgId);
    const times: number[] = [];
    const start = performance.now();
    // Twenty small bursts use the initial token bucket plus refill. This is not a sustained throughput test.
    for (let batch = 0; batch < 20; batch++) {
      await Promise.all(
        tenants.flatMap(({ page, orgId, project, name, operations }, index) =>
          [
            operations,
            '/api/v1/operations/attention',
            '/api/v1/dashboard/summary',
            '/api/v1/projects',
          ].map(async (path) => {
            const t = performance.now();
            const response = await page.request.get(path, {
              headers: { 'X-Organization-ID': orgId },
              timeout: 10000,
            });
            try {
              expect(response.status()).toBe(200);
              const body = await response.text();
              times.push(performance.now() - t);
              expect(body.includes(tenants[1 - index].name)).toBe(false);
              expect(body.includes(tenants[1 - index].project.id)).toBe(false);
              if (path === operations)
                expect(JSON.parse(body).data.incidents[0].details.note).toBe(
                  name,
                );
              if (path.endsWith('/attention'))
                expect(JSON.parse(body).data[0].project_id).toBe(project.id);
              if (path.endsWith('/projects'))
                expect(JSON.parse(body).data[0].id).toBe(project.id);
              if (path.endsWith('/summary'))
                expect(JSON.parse(body).projects.total).toBe(1);
            } finally {
              await response.dispose();
            }
          }),
        ),
      );
      await new Promise((resolve) => setTimeout(resolve, 2200));
    }
    times.sort((a, b) => a - b);
    expect(times).toHaveLength(160);
    const percentile = (p: number) =>
      Math.round(times[Math.ceil(times.length * p) - 1]);
    console.log(
      JSON.stringify({
        samples: times.length,
        concurrency: 8,
        elapsedMs: Math.round(performance.now() - start),
        p50Ms: percentile(0.5),
        p95Ms: percentile(0.95),
        p99Ms: percentile(0.99),
      }),
    );
  } finally {
    await Promise.all(pages.map((p) => p.close()));
  }
});

import { checkPage } from './accessibility-helpers';
import { expect, test } from '@playwright/test';
import { apiRequest, createRisk, signUp } from './helpers';

for (const width of [320, 768, 1280])
  for (const batch of [0, 1])
    test(
      'accessible routes at ' + width + ' group ' + batch,
      async ({ page }) => {
        test.setTimeout(240000);
        const failures: string[] = [];
        await page.emulateMedia({ reducedMotion: 'reduce' });
        async function scan(path: string, width: number) {
          await page.setViewportSize({ width, height: 850 });
          await page.goto(path);
          await page.waitForLoadState('networkidle');
          expect(new URL(page.url()).pathname).toBe(path);
          const issues = await checkPage(page);
          if (issues.length) {
            console.log('A11Y', width, path, JSON.stringify(issues));
            failures.push(width + ' ' + path);
          }
        }
        if (batch === 0) {
          await scan('/login', width);
          await scan('/register', width);
        }
        await page.setViewportSize({ width: 1280, height: 850 });
        await signUp(page);
        const project = await apiRequest<{ id: string }>(
          page,
          'POST',
          '/api/v1/projects/',
          { name: 'Quality example', ai_type: 'rag', status: 'draft' },
        );
        const risk = await createRisk(page, 'Synthetic risk', project.id);
        await apiRequest(page, 'POST', '/api/v1/reports/generate', {
          type: 'risk_register',
          title: 'Quality report',
        });
        // Split navigations across independent sessions to respect the API request budget.
        for (const path of [
          '/reports',
          '/organization/activity',
          '/dashboard',
          '/organization/members',
          '/projects',
          '/projects/' + project.id,
          '/risks',
          '/risks/' + risk.id,
          '/risks/' + risk.id + '/measure',
          '/profile/current',
          '/profile/target',
          '/profile/gap',
          '/profile/roadmap',
          '/governance',
          '/manage',
          '/evidence',
          '/docs',
        ].slice(batch * 9, batch * 9 + 9)) {
          await scan(path, width);
        }
        expect(failures).toEqual([]);
      },
    );

test('dark mode: report preview and activity details', async ({ page }) => {
  await signUp(page);
  await apiRequest(page, 'POST', '/api/v1/reports/generate', {
    type: 'risk_register',
    title: 'Dark mode example',
  });
  for (const path of ['/reports', '/organization/activity']) {
    await page.goto(path);
    await page.getByRole('button', { name: 'Dark', exact: true }).click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    if (path === '/reports') {
      await page.getByRole('button', { name: 'Dark mode example' }).click();
      await expect(page.locator('.reports-markdown h1')).toHaveText(
        'Dark mode example',
      );
    } else {
      await page.getByText('Event details').first().click();
    }
    expect.soft(await checkPage(page), path).toEqual([]);
  }
});

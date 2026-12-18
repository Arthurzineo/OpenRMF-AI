import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
export async function checkPage(page: Page) {
  await page.evaluate(() => document.fonts.ready);
  const width = await page.evaluate(
    () => document.documentElement.scrollWidth - innerWidth,
  );
  const result = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
    .analyze();
  return [
    ...(width > 1 ? ['overflow ' + width] : []),
    ...result.violations.map(
      (v) =>
        v.id +
        ' ' +
        v.nodes.length +
        ' ' +
        v.nodes
          .slice(0, 10)
          .map((n) => n.target.join(' ') + ':' + n.failureSummary?.slice(-150))
          .join('; '),
    ),
  ];
}

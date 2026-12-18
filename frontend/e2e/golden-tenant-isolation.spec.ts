import { expect, test } from '@playwright/test';

import { createRisk, signUp } from './helpers';

// G12: the organization header is a selector, never proof of membership.
// Run against the real API/Postgres; a mocked fetch cannot prove isolation.
test('G12 Given two tenants, when one requests the other risk, then API and UI reveal nothing', async ({
  browser,
  page: pageA,
}) => {
  const contextB = await browser.newContext({
    baseURL: test.info().project.use.baseURL,
  });

  try {
    const pageB = await contextB.newPage();
    await signUp(pageA);
    await signUp(pageB);

    const orgA = await pageA.evaluate(() =>
      window.localStorage.getItem('openrmf.activeOrgId'),
    );
    const orgB = await pageB.evaluate(() =>
      window.localStorage.getItem('openrmf.activeOrgId'),
    );
    expect(orgA).toBeTruthy();
    expect(orgB).toBeTruthy();
    expect(orgA).not.toBe(orgB);

    const riskB = await createRisk(pageB, `G12 private risk ${Date.now()}`);
    const riskA = await createRisk(pageA, `G12 own risk ${Date.now()}`);

    const missingCsrf = await pageA.request.delete(
      `/api/v1/risks/${riskA.id}`,
      { headers: { 'X-Organization-ID': orgA! } },
    );
    expect(missingCsrf.status()).toBe(403);
    const ownAfterDeniedDelete = await pageA.request.get(
      `/api/v1/risks/${riskA.id}`,
      { headers: { 'X-Organization-ID': orgA! } },
    );
    expect(ownAfterDeniedDelete.status()).toBe(200);

    const ownedResponse = await pageB.request.get(`/api/v1/risks/${riskB.id}`, {
      headers: { 'X-Organization-ID': orgB! },
    });
    expect(ownedResponse.status()).toBe(200);

    const foreignIdResponse = await pageA.request.get(
      `/api/v1/risks/${riskB.id}`,
      { headers: { 'X-Organization-ID': orgA! } },
    );
    expect(foreignIdResponse.status()).toBe(404);
    expect(await foreignIdResponse.text()).not.toContain(riskB.title);

    const spoofedOrgResponse = await pageA.request.get(
      `/api/v1/risks/${riskB.id}`,
      { headers: { 'X-Organization-ID': orgB! } },
    );
    expect(spoofedOrgResponse.status()).toBe(403);

    const csrfA = (await pageA.context().cookies()).find(
      (cookie) => cookie.name === 'openrmf_csrf',
    )?.value;
    expect(csrfA).toBeTruthy();
    const foreignDelete = await pageA.request.delete(
      `/api/v1/risks/${riskB.id}`,
      {
        headers: {
          'X-Organization-ID': orgA!,
          'X-CSRF-Token': csrfA!,
        },
      },
    );
    expect(foreignDelete.status()).toBe(404);
    const spoofedDelete = await pageA.request.delete(
      `/api/v1/risks/${riskB.id}`,
      {
        headers: {
          'X-Organization-ID': orgB!,
          'X-CSRF-Token': csrfA!,
        },
      },
    );
    expect(spoofedDelete.status()).toBe(403);
    const stillOwned = await pageB.request.get(`/api/v1/risks/${riskB.id}`, {
      headers: { 'X-Organization-ID': orgB! },
    });
    expect(stillOwned.status()).toBe(200);
    expect(await stillOwned.text()).toContain(riskB.title);

    await pageA.goto(`/risks/${riskB.id}`);
    await expect(pageA.getByRole('alert')).toContainText('not found');
    await expect(pageA.getByText(riskB.title)).toHaveCount(0);
  } finally {
    await contextB.close();
  }
});

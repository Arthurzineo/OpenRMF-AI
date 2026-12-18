import { test, expect } from '@playwright/test';
import { signUp, apiRequest, createRisk, sessionFromPage } from './helpers';

test('active appetite blocks production before independent release review', async ({
  page,
  browser,
}) => {
  await signUp(page);
  await apiRequest(page, 'POST', '/api/v1/governance/items', {
    type: 'risk_appetite',
    title: 'Operational policy',
    status: 'active',
    severity_limit: 8,
  });
  const p = await apiRequest<{ id: string }>(
    page,
    'POST',
    '/api/v1/projects/',
    {
      name: 'Synthetic support assistant',
      ai_type: 'rag',
      status: 'draft',
      environment: 'development',
      criticality: 'high',
    },
  );
  const risk = await createRisk(page, 'Synthetic unresolved risk', p.id);
  const session = await sessionFromPage(page);
  const path = '/api/v1/projects/' + p.id;
  for (const data of [
    { status: 'in_production', environment: 'production' },
    { status: 'approved' },
    { environment: 'production' },
  ]) {
    const response = await page.request.put(path, {
      headers: {
        'X-Organization-ID': session.orgId,
        'X-CSRF-Token': session.csrfToken!,
      },
      data,
    });
    expect(response.status()).toBe(422);
  }
  expect((await apiRequest<{ status: string }>(page, 'GET', path)).status).toBe(
    'draft',
  );
  await page.goto('/projects/' + p.id);
  await page.getByText('Operational review', { exact: true }).click();
  await expect(
    page.getByText('Complete or approve the active MAP assessment.'),
  ).toBeVisible();
  await expect(
    page.getByText('Measure residual risk for every linked risk.'),
  ).toBeVisible();

  const email = 'review-' + crypto.randomUUID() + '@example.test';
  const password = crypto.randomUUID() + '!7Az';
  await apiRequest(page, 'POST', '/api/v1/organization/members', {
    email,
    password,
    name: 'Independent reviewer',
    role: 'ai_governance_manager',
  });
  const reviewer = await browser.newPage();
  try {
    await reviewer.goto('/login');
    await reviewer.getByLabel('Email').fill(email);
    await reviewer.getByLabel('Password').fill(password);
    await reviewer.getByRole('button', { name: 'Sign in' }).click();
    await expect(reviewer).toHaveURL(/\/dashboard$/);
    await apiRequest(page, 'POST', path + '/map', {
      status: 'completed',
      purpose: 'Assist operators',
      context_of_use: 'Internal testing',
      potential_impacts: 'Privacy breach',
      human_oversight: 'Manual check',
      known_limitations: 'Small dataset',
      expected_benefits: 'Faster replies',
      non_ai_alternatives: 'Manual service',
      indirectly_affected_users: 'Customers',
    });
    await apiRequest(
      page,
      'POST',
      '/api/v1/risks/' + risk.id + '/measurements',
      {
        inherent_impact: 4,
        inherent_probability: 4,
        residual_impact: 3,
        residual_probability: 3,
      },
    );
    const evidence = await apiRequest<{ id: string }>(
      page,
      'POST',
      '/api/v1/evidences/',
      {
        related_entity_type: 'project',
        related_entity_id: p.id,
        evidence_type: 'link',
        url: 'https://example.test/result',
        name: 'Evaluation report',
      },
    );
    const evidencePath = '/api/v1/evidences/' + evidence.id;
    await expect(
      apiRequest(page, 'PUT', evidencePath, { review_status: 'approved' }),
    ).rejects.toThrow(/422/);
    await apiRequest(reviewer, 'PUT', evidencePath, {
      review_status: 'approved',
    });
    const ops = path + '/operations';
    const review = page
      .locator('details.operations')
      .filter({ hasText: 'Operational review' });
    const raw = review.getByPlaceholder('Paste observation JSON');
    const exportRow = {
      schema: 'openrmf.observation.v1',
      version: '1.0',
      dimension: 'bias',
      metric: 'test score',
      source: 'Synthetic evaluator',
      run: 'run-59',
      result: 95,
    };
    await raw.fill(JSON.stringify({ ...exportRow, target: 0 }));
    await review
      .getByRole('button', { name: 'Replace draft with observation' })
      .click();
    await expect(review.getByText(/Invalid observation/)).toBeVisible();
    await raw.fill(JSON.stringify(exportRow));
    await review
      .getByRole('button', { name: 'Replace draft with observation' })
      .click();
    await expect(review.locator('[name="target"]')).toHaveValue('');
    await expect(review.locator('[name="result"]')).toHaveValue('95');
    await review.locator('[name="target"]').fill('90');
    await review.locator('[name="note"]').press('End');
    await review
      .locator('[name="note"]')
      .pressSequentially('Synthetic holdout results');
    await review.getByRole('button', { name: 'Record TEVV result' }).click();
    await expect(
      review.locator('article').filter({ hasText: 'run-59' }),
    ).toBeVisible();
    for (const dimension of [
      'robustness',
      'privacy',
      'security',
      'performance',
    ]) {
      await apiRequest(page, 'POST', ops, {
        kind: 'test',
        version: '1.0',
        dimension,
        metric: 'test score',
        comparator: 'min',
        target: 90,
        result: 95,
        note: 'Synthetic holdout results',
      });
    }
    const proposal = {
      kind: 'submit',
      version: '1.0',
      days: 30,
      note: 'Limited release with enhanced monitoring',
    };
    await expect(apiRequest(page, 'POST', ops, proposal)).rejects.toThrow(
      /422/,
    );
    await apiRequest(page, 'POST', ops, { ...proposal, exception: true });
    const state = await apiRequest<{ decision: { id: string } }>(
      page,
      'GET',
      ops,
    );
    const decision = {
      kind: 'approve',
      reference: state.decision.id,
      exception: true,
      note: 'Reviewed independent evidence and residual risk',
    };
    await expect(apiRequest(page, 'POST', ops, decision)).rejects.toThrow(
      /422/,
    );
    await apiRequest(reviewer, 'POST', ops, decision);
    expect(
      (await apiRequest<{ status: string }>(page, 'GET', path)).status,
    ).toBe('in_production');
    await apiRequest(page, 'POST', ops, {
      kind: 'incident',
      severity: 'high',
      note: 'Synthetic drift requires review',
    });
    await apiRequest(reviewer, 'POST', ops, {
      kind: 'suspend',
      note: 'Suspend pending investigation',
    });
    expect(
      (await apiRequest<{ status: string }>(page, 'GET', path)).status,
    ).toBe('suspended');
    await expect(
      apiRequest(page, 'POST', ops, { ...proposal, exception: true }),
    ).rejects.toThrow(/422/);
    await page.goto('/dashboard');
    await page.getByText(/Operational queue/).click();
    await expect(page.getByText(/Incident: high/)).toBeVisible();
  } finally {
    await reviewer.close();
  }
});

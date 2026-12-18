import { expect, test } from '@playwright/test';

import { apiRequest, createRisk, signUp } from './helpers';

test('manage flow creates a treatment action from a risk and persists a kanban transition', async ({
  page,
}) => {
  await signUp(page);
  const suffix = Date.now();
  const riskTitle = `E2E manage risk ${suffix}`;
  const actionTitle = `E2E treatment action ${suffix}`;
  const risk = await createRisk(page, riskTitle);

  await page.goto(`/risks/${risk.id}`);
  await expect(page.getByRole('heading', { name: riskTitle })).toBeVisible();
  await page.getByRole('button', { name: 'New treatment action' }).click();

  const actionDialog = page.getByRole('dialog', {
    name: 'New treatment action',
  });
  await actionDialog.getByLabel('Title').fill(actionTitle);
  await actionDialog
    .getByLabel('Description')
    .fill('Created through the Risk Detail treatment action UI.');
  await actionDialog.getByLabel('Priority').selectOption('high');
  await actionDialog.getByLabel('Treatment decision').selectOption('mitigate');
  await actionDialog
    .getByLabel('Expected evidence')
    .fill('Kanban transition evidence.');
  await actionDialog.getByRole('button', { name: 'Create action' }).click();

  await expect(actionDialog).toBeHidden();
  await expect(page.getByText(actionTitle)).toBeVisible();

  await page.goto('/manage');
  await expect(
    page.getByRole('heading', { name: 'Management Kanban' }),
  ).toBeVisible();
  const newColumn = page.locator('.col', { hasText: 'New' });
  await expect(
    newColumn.locator('.manage-kanban-card', { hasText: actionTitle }),
  ).toBeVisible();

  const card = newColumn.locator('.manage-kanban-card', {
    hasText: actionTitle,
  });
  const underReviewColumn = page.locator('.col', { hasText: 'Under Review' });
  const cardBox = await card.boundingBox();
  const columnBox = await underReviewColumn.boundingBox();
  if (!cardBox || !columnBox) {
    throw new Error('Could not resolve kanban drag geometry.');
  }

  await page.mouse.move(
    cardBox.x + cardBox.width / 2,
    cardBox.y + cardBox.height / 2,
  );
  await page.mouse.down();
  await page.mouse.move(
    cardBox.x + cardBox.width / 2 + 20,
    cardBox.y + cardBox.height / 2,
    { steps: 6 },
  );
  await page.mouse.move(columnBox.x + columnBox.width / 2, columnBox.y + 60, {
    steps: 12,
  });
  await page.mouse.move(columnBox.x + columnBox.width / 2, columnBox.y + 80, {
    steps: 6,
  });
  await page.mouse.up();

  await expect(
    underReviewColumn.locator('.manage-kanban-card', { hasText: actionTitle }),
  ).toBeVisible();
  await page.reload();
  await expect(
    page.getByRole('heading', { name: 'Management Kanban' }),
  ).toBeVisible();
  await expect(
    underReviewColumn.locator('.manage-kanban-card', { hasText: actionTitle }),
  ).toBeVisible();
  // Check the persisted handoff, not only the board's optimistic state.
  const actions = await apiRequest<
    { id: string; title: string; status: string }[]
  >(page, 'GET', '/api/v1/risks/' + risk.id + '/actions/');
  const action = actions.find((item) => item.title === actionTitle);
  if (!action || action.status !== 'under_review')
    throw new Error('Linked action not persisted');
  const advance = async (status: string) => {
    const updated = await apiRequest<{ status: string }>(
      page,
      'PUT',
      '/api/v1/management/actions/' + action.id,
      { status },
    );
    expect(updated.status).toBe(status);
  };
  await apiRequest(page, 'PUT', '/api/v1/risks/' + risk.id, {
    status: 'treatment_planned',
  });
  for (const status of ['plan_defined', 'in_mitigation', 'waiting_evidence'])
    await advance(status);
  const evidence = await apiRequest<{ id: string }>(
    page,
    'POST',
    '/api/v1/evidences/',
    {
      related_entity_type: 'management_action',
      related_entity_id: action.id,
      evidence_type: 'link',
      name: 'Review record',
      url: 'https://example.test/review',
    },
  );
  const reviewed = await apiRequest<{ review_status: string }>(
    page,
    'PUT',
    '/api/v1/evidences/' + evidence.id,
    { review_status: 'approved' },
  );
  expect(reviewed.review_status).toBe('approved');
  for (const status of ['mitigated', 'monitoring', 'closed'])
    await advance(status);
  const updatedRisk = await apiRequest<{ status: string }>(
    page,
    'GET',
    '/api/v1/risks/' + risk.id,
  );
  expect(updatedRisk.status).toBe('treatment_planned');
  const report = await apiRequest<{ id: string }>(
    page,
    'POST',
    '/api/v1/reports/generate',
    { type: 'risk_treatment_plan', title: 'Treatment review' },
  );
  const snapshot = await apiRequest<{
    content: {
      risks: {
        id: string;
        management_actions: { id: string; status: string }[];
      }[];
    };
  }>(page, 'GET', '/api/v1/reports/' + report.id);
  expect(
    snapshot.content.risks.find((row) => row.id === risk.id)
      ?.management_actions,
  ).toContainEqual(
    expect.objectContaining({ id: action.id, status: 'closed' }),
  );
  const activity = await apiRequest<{ action: string; entityId: string }[]>(
    page,
    'GET',
    '/api/v1/audit/logs?page_size=50',
  );
  expect(
    activity.some(
      (event) =>
        event.entityId === evidence.id &&
        event.action === 'review_status_changed',
    ),
  ).toBe(true);
  expect(
    activity.some(
      (event) =>
        event.entityId === action.id && event.action === 'status_changed',
    ),
  ).toBe(true);
});

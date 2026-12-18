import { expect, test } from '@playwright/test';

import { currentProjectFromUrl, firstProjectRisk, signUp } from './helpers';

test('project lifecycle covers Map, generated risk, measurement, action, and Kanban transition', async ({
  page,
}) => {
  await signUp(page);
  const suffix = Date.now();
  const projectName = `E2E Lifecycle Project ${suffix}`;
  const riskTitle = `E2E generated risk ${suffix}`;
  const actionTitle = `E2E mitigation action ${suffix}`;

  await page.goto('/projects');
  await page.getByRole('button', { name: 'New project' }).click();
  const createProjectDialog = page.getByRole('dialog', {
    name: 'Create project',
  });
  await createProjectDialog
    .getByLabel('Name', { exact: true })
    .fill(projectName);
  await createProjectDialog.getByLabel('AI type').selectOption('rag');
  await createProjectDialog
    .getByLabel('Status')
    .selectOption('under_assessment');
  await createProjectDialog.getByLabel('Criticality').selectOption('high');
  await createProjectDialog
    .getByLabel('Environment')
    .selectOption('development');
  await createProjectDialog.getByLabel('Department').fill('AI Assurance');
  await createProjectDialog
    .getByLabel('Description')
    .fill('Lifecycle walkthrough project.');
  await createProjectDialog
    .getByLabel('Purpose')
    .fill('Support customer risk triage.');
  await createProjectDialog
    .getByLabel('Input data')
    .fill('Support tickets and internal policy snippets.');
  await createProjectDialog
    .getByLabel('Output data')
    .fill('Draft triage recommendations.');
  await createProjectDialog
    .getByLabel('Affected users')
    .fill('Support analysts');
  await createProjectDialog.getByRole('button', { name: 'Create' }).click();

  await expect(page.getByRole('heading', { name: projectName })).toBeVisible();
  const project = await currentProjectFromUrl(page);

  await page.getByRole('button', { name: 'Map' }).click();
  await page.getByRole('button', { name: 'Start Map Assessment' }).click();
  await expect(
    page.getByRole('heading', { name: 'Project context and data flow' }),
  ).toBeVisible();

  const mapForm = page.locator('form.project-map-form');
  await mapForm
    .getByLabel('Purpose')
    .fill('Classify support tickets with retrieval-augmented context.');
  await mapForm
    .getByLabel('Context of use')
    .fill('Human-in-the-loop support workflow.');
  await mapForm
    .getByLabel('Expected benefits (not yet proven)')
    .fill('Faster triage, to be measured against baseline.');
  await mapForm
    .getByLabel('Non-AI alternatives considered')
    .fill('Manual triage with rule-based routing.');
  await mapForm.getByLabel('Direct users').fill('Support analysts');
  await mapForm
    .getByLabel('Input data description')
    .fill('Tickets, customer metadata, and policy knowledge base.');
  await mapForm
    .getByLabel('Output data description')
    .fill('Suggested categories and escalation notes.');
  await mapForm.getByLabel('Personal data').check();
  await mapForm.getByLabel('Sensitive data').check();
  await mapForm
    .getByLabel('Potential impacts')
    .fill('Incorrect escalation may delay critical support.');
  await mapForm
    .getByLabel('Human oversight')
    .fill('Analysts approve all generated suggestions.');
  await mapForm.getByLabel('Status', { exact: true }).selectOption('completed');
  await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url().includes('/map-assessments/') &&
        response.request().method() === 'PUT' &&
        response.ok(),
    ),
    page.getByRole('button', { name: 'Save Map' }).click(),
  ]);
  await page.reload();
  await page.getByRole('button', { name: 'Map' }).click();
  await expect(
    page.getByLabel('Expected benefits (not yet proven)'),
  ).toHaveValue('Faster triage, to be measured against baseline.');
  await expect(page.getByLabel('Non-AI alternatives considered')).toHaveValue(
    'Manual triage with rule-based routing.',
  );

  await page
    .getByRole('button', { name: 'Generate risk from this Map' })
    .click();
  const generateRiskDialog = page.getByRole('dialog', {
    name: 'Generate risk from this Map',
  });
  await generateRiskDialog.getByLabel('Title').fill(riskTitle);
  await generateRiskDialog
    .getByLabel('Description')
    .fill('Generated risk from completed Map context.');
  await generateRiskDialog.getByLabel('Category').selectOption('privacy');
  await generateRiskDialog
    .getByLabel('Cause')
    .fill('Retrieved context can include personal data.');
  await generateRiskDialog
    .getByLabel('Consequence')
    .fill('Unnecessary exposure during triage.');
  await generateRiskDialog.getByRole('button', { name: 'Create risk' }).click();
  await expect(page.getByText(riskTitle)).toBeVisible();

  const risk = await firstProjectRisk(page, project.id, riskTitle);
  await page.getByRole('link', { name: riskTitle }).click();
  await expect(page).toHaveURL(new RegExp('/risks/' + risk.id));
  await page.getByRole('link', { name: 'New measurement' }).click();
  await expect(page.getByRole('heading', { name: riskTitle })).toBeVisible();
  const measureForm = page.locator('form.measure-form');
  await measureForm.getByLabel('Inherent impact').fill('5');
  await measureForm.getByLabel('Inherent probability').fill('4');
  await measureForm.getByLabel('Residual impact').fill('3');
  await measureForm.getByLabel('Residual probability').fill('2');
  await measureForm.getByLabel('Confidence level').selectOption('high');
  await measureForm.getByLabel('Detectability').selectOption('medium');
  await measureForm
    .getByLabel('Existing controls', { exact: true })
    .fill('Access controls and analyst approval.');
  await measureForm
    .getByLabel('Notes')
    .fill('Measured during lifecycle walkthrough.');
  await page.getByRole('button', { name: 'Save measurement' }).click();
  await expect(
    page.getByRole('heading', { name: '1 linked measurement' }),
  ).toBeVisible();

  await page.getByRole('button', { name: 'New treatment action' }).click();
  const actionForm = page.getByRole('dialog', { name: 'New treatment action' });
  await actionForm.getByLabel('Title').fill(actionTitle);
  await actionForm.getByLabel('Priority').selectOption('high');
  await actionForm.getByLabel('Treatment decision').selectOption('mitigate');
  await actionForm.getByRole('button', { name: 'Create action' }).click();
  await expect(actionForm).toBeHidden();
  await expect(page.getByText(actionTitle)).toBeVisible();
  await page.getByRole('link', { name: 'Manage', exact: true }).click();
  await expect(
    page.getByRole('heading', { name: 'Management Kanban' }),
  ).toBeVisible();
  await expect(page.getByText(actionTitle)).toBeVisible();

  const card = page.locator('.manage-kanban-card', { hasText: actionTitle });
  const underReviewColumn = page.locator('.col', { hasText: 'Under Review' });

  // dnd-kit uses a PointerSensor (activation distance 6px), so the HTML5 dragTo
  // helper is a no-op. Drive the drag with explicit pointer events instead.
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

  await page.goto(`/projects/${project.id}`);
  await page.getByRole('button', { name: 'Map', exact: true }).click();
  page.once('dialog', (dialog) => void dialog.accept());
  await page.getByRole('button', { name: 'Delete Map Assessment' }).click();
  await expect(
    page.getByText('No active Map Assessment for this project.'),
  ).toBeVisible();
  await page.reload();
  await page.getByRole('button', { name: 'Map', exact: true }).click();
  await expect(
    page.getByText('No active Map Assessment for this project.'),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Risks', exact: true }).click();
  await expect(page.getByText(riskTitle)).toBeVisible();
});

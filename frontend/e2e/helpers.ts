import { expect, type Page } from '@playwright/test';

export interface SignUpResult {
  email: string;
  password: string;
  orgName: string;
}

interface StoredSession {
  orgId: string;
  csrfToken: string | null;
}

interface ApiEnvelope<T> {
  data?: T;
}

export interface ProfileItem {
  id: string;
  title: string;
}

export interface Project {
  id: string;
  name: string;
}

export interface Risk {
  id: string;
  title: string;
}

export async function signUp(page: Page): Promise<SignUpResult> {
  const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  const email = `e2e+${suffix}@example.test`;
  const password = 'E2eStrongPassword123!';
  const orgName = `E2E Org ${suffix}`;
  const clientIp = e2eClientIp();

  await page.route('**/api/v1/auth/register', async (route) => {
    await route.continue({
      headers: {
        ...route.request().headers(),
        'x-forwarded-for': clientIp,
      },
    });
  });
  await page.route('**/api/v1/auth/login', async (route) => {
    await route.continue({
      headers: {
        ...route.request().headers(),
        'x-forwarded-for': clientIp,
      },
    });
  });

  await page.goto('/register');
  await page.getByLabel('Name').fill('E2E Tester');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(password);
  await page.getByLabel('Organization').fill(orgName);
  await page.getByRole('button', { name: 'Create workspace' }).click();

  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(
    page.getByRole('heading', { name: 'Executive overview' }),
  ).toBeVisible();
  await expect
    .poll(() => sessionFromPage(page))
    .toMatchObject({
      orgId: expect.any(String),
    });

  return { email, password, orgName };
}

export async function createProfileItems(page: Page): Promise<ProfileItem[]> {
  const items = [
    {
      function: 'govern',
      code: 'E2E-GOV',
      title: 'E2E governance policy baseline',
    },
    { function: 'map', code: 'E2E-MAP', title: 'E2E AI inventory baseline' },
    { function: 'measure', code: 'E2E-MSR', title: 'E2E measurement baseline' },
    { function: 'manage', code: 'E2E-MNG', title: 'E2E management baseline' },
  ];

  const created: ProfileItem[] = [];
  for (const [index, item] of items.entries()) {
    created.push(
      await apiRequest<ProfileItem>(page, 'POST', '/api/v1/profile/items', {
        ...item,
        category: 'E2E',
        description: `Created by Playwright walkthrough ${index + 1}`,
        current_level: 0,
        target_level: 4,
        priority: 'medium',
        status: 'not_started',
        evidence_required: false,
      }),
    );
  }
  return created;
}

export async function createRisk(
  page: Page,
  title: string,
  projectId?: string,
): Promise<Risk> {
  return apiRequest<Risk>(page, 'POST', '/api/v1/risks', {
    project_id: projectId ?? null,
    title,
    description: 'Created by Playwright evidence/report walkthrough.',
    source: 'manual',
    category: 'privacy',
    cause: 'Missing validation evidence',
    consequence: 'Residual treatment uncertainty',
    impact: 3,
    probability: 3,
    status: 'new',
    treatment_decision: 'mitigate',
  });
}

export async function firstProjectRisk(
  page: Page,
  projectId: string,
  title: string,
): Promise<Risk> {
  await expect
    .poll(async () => {
      const response = await apiRequest<Risk[]>(
        page,
        'GET',
        `/api/v1/projects/${projectId}/risks?page=1&page_size=100`,
      );
      return response.find((risk) => risk.title === title) ?? null;
    })
    .not.toBeNull();

  const risks = await apiRequest<Risk[]>(
    page,
    'GET',
    `/api/v1/projects/${projectId}/risks?page=1&page_size=100`,
  );
  const risk = risks.find((item) => item.title === title);
  if (!risk) {
    throw new Error(`Risk not found: ${title}`);
  }
  return risk;
}

export async function currentProjectFromUrl(page: Page): Promise<Project> {
  const url = new URL(page.url());
  const projectId = url.pathname.split('/').filter(Boolean).at(-1);
  if (!projectId) {
    throw new Error(`Project id not found in URL: ${page.url()}`);
  }

  return apiRequest<Project>(page, 'GET', `/api/v1/projects/${projectId}`);
}

export async function apiRequest<T>(
  page: Page,
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const session = await sessionFromPage(page);
  const headers: Record<string, string> = {
    'X-Organization-ID': session.orgId,
  };

  if (isMutatingMethod(method)) {
    if (!session.csrfToken) {
      throw new Error(
        'Authenticated browser session does not have a CSRF cookie.',
      );
    }
    headers['X-CSRF-Token'] = session.csrfToken;
  }

  const response = await page.request.fetch(path, {
    method,
    data: body,
    headers,
  });

  if (!response.ok()) {
    throw new Error(`${method} ${path} failed with ${response.status()}`);
  }

  const text = await response.text();
  if (!text) {
    return null as T;
  }

  const parsed = JSON.parse(text) as ApiEnvelope<T> | T;
  return typeof parsed === 'object' && parsed !== null && 'data' in parsed
    ? ((parsed as ApiEnvelope<T>).data as T)
    : (parsed as T);
}

export async function sessionFromPage(page: Page): Promise<StoredSession> {
  const orgId = await page.evaluate(() =>
    window.localStorage.getItem('openrmf.activeOrgId'),
  );
  const cookies = await page.context().cookies();
  const sessionCookie = cookies.find(
    (cookie) => cookie.name === 'openrmf_session',
  );
  const csrfCookie = cookies.find((cookie) => cookie.name === 'openrmf_csrf');

  if (!orgId || !sessionCookie?.value) {
    throw new Error('Authenticated browser session was not ready.');
  }

  return {
    orgId,
    csrfToken: csrfCookie?.value ?? null,
  };
}

function isMutatingMethod(method: string): boolean {
  return ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method.toUpperCase());
}

function e2eClientIp(): string {
  const octet = () => Math.floor(Math.random() * 250) + 1;
  return `10.${octet()}.${octet()}.${octet()}`;
}

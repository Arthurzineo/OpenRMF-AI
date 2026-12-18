import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  ApiError,
  apiClient,
  resetApiClientProviders,
  setOrgIdProvider,
} from './apiClient';

const fetchMock = vi.fn();

describe('apiClient', () => {
  beforeEach(() => {
    fetchMock.mockReset();
    globalThis.fetch = fetchMock as unknown as typeof fetch;
    window.localStorage.clear();
    document.cookie = 'openrmf_csrf=; Max-Age=0; path=/';
    resetApiClientProviders();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('uses credentials include for cookie-backed auth', async () => {
    mockJsonResponse({ data: { ok: true } });

    await apiClient.get('/projects');

    const [, init] = fetchMock.mock.calls.at(-1) as [
      RequestInfo | URL,
      RequestInit,
    ];
    expect(init.credentials).toBe('include');
  });

  it('does not inject Authorization from localStorage tokens', async () => {
    window.localStorage.setItem('openrmf.token', 'stored-token');
    mockJsonResponse({ data: { ok: true } });

    await apiClient.get('/projects');

    const headers = headersFromFetchCall();
    expect(headers.has('Authorization')).toBe(false);
  });

  it('injects X-CSRF-Token for mutating requests when the csrf cookie is present', async () => {
    document.cookie = 'openrmf_csrf=csrf-token; path=/';
    mockJsonResponse({ data: { ok: true } });

    await apiClient.post('/projects', { name: 'Project' });

    const headers = headersFromFetchCall();
    expect(headers.get('X-CSRF-Token')).toBe('csrf-token');
  });

  it('loads a csrf cookie before the first mutating request when one is missing', async () => {
    fetchMock
      .mockImplementationOnce(() => {
        document.cookie = 'openrmf_csrf=loaded-csrf; path=/';
        return Promise.resolve(new Response(null, { status: 204 }));
      })
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ data: { ok: true } }), {
          headers: { 'Content-Type': 'application/json' },
          status: 200,
        }),
      );

    await apiClient.post('/projects', { name: 'Project' });

    expect(fetchMock.mock.calls[0][0]).toBe(
      'http://localhost:8080/api/v1/auth/csrf',
    );
    const headers = headersFromFetchCall();
    expect(headers.get('X-CSRF-Token')).toBe('loaded-csrf');
  });

  it('does not inject X-CSRF-Token for safe requests', async () => {
    document.cookie = 'openrmf_csrf=csrf-token; path=/';
    mockJsonResponse({ data: { ok: true } });

    await apiClient.get('/projects');

    const headers = headersFromFetchCall();
    expect(headers.has('X-CSRF-Token')).toBe(false);
  });

  it('injects X-Organization-ID for non-auth routes', async () => {
    setOrgIdProvider(() => 'org-123');
    mockJsonResponse({ data: { ok: true } });

    await apiClient.get('/projects');

    const headers = headersFromFetchCall();
    expect(headers.get('X-Organization-ID')).toBe('org-123');
  });

  it('uses openrmf.activeOrgId as the default localStorage organization key', async () => {
    window.localStorage.setItem('openrmf.activeOrgId', 'stored-org');
    mockJsonResponse({ data: { ok: true } });

    await apiClient.get('/projects');

    const headers = headersFromFetchCall();
    expect(headers.get('X-Organization-ID')).toBe('stored-org');
  });

  it('does not inject X-Organization-ID for auth routes', async () => {
    document.cookie = 'openrmf_csrf=csrf-token; path=/';
    setOrgIdProvider(() => 'org-123');
    mockJsonResponse({ data: { token_type: 'Bearer' } });

    await apiClient.post('/auth/login', {
      email: 'user@example.test',
      password: 'secret',
    });

    const headers = headersFromFetchCall();
    expect(headers.has('X-Organization-ID')).toBe(false);
  });

  it('keeps platform and invitation requests outside tenant scope', async () => {
    document.cookie = 'openrmf_csrf=csrf-token; path=/';
    setOrgIdProvider(() => 'org-123');
    mockJsonResponse({ data: { role: 'owner' } });
    await apiClient.get('/platform/me');
    expect(headersFromFetchCall().has('X-Organization-ID')).toBe(false);
    mockJsonResponse({ data: { organization_id: 'new-org' } });
    await apiClient.post('/invitations/accept', { token: 'test' });
    expect(headersFromFetchCall().has('X-Organization-ID')).toBe(false);
  });

  it('unwraps data from successful responses', async () => {
    const payload = { id: 'project-1', name: 'Project 1' };
    mockJsonResponse({ data: payload, meta: { page: 1 } });

    await expect(apiClient.get('/projects/project-1')).resolves.toEqual(
      payload,
    );
  });

  it('throws ApiError with normalized backend error fields', async () => {
    document.cookie = 'openrmf_csrf=csrf-token; path=/';
    mockJsonResponse(
      {
        error: {
          code: 'VALIDATION_ERROR',
          message: 'invalid input',
          details: { name: ['required'] },
        },
      },
      { status: 422, statusText: 'Unprocessable Entity' },
    );

    try {
      await apiClient.post('/projects', {});
      throw new Error('expected request to fail');
    } catch (error) {
      expect(error).toBeInstanceOf(ApiError);
      expect(error).toMatchObject({
        code: 'VALIDATION_ERROR',
        message: 'invalid input',
        status: 422,
      });
    }
  });

  it('dispatches auth:logout when an unauthorized response indicates token_expired', async () => {
    const listener = vi.fn();
    window.addEventListener('auth:logout', listener);
    mockJsonResponse(
      {
        error: {
          code: 'UNAUTHORIZED',
          message: 'token_expired',
        },
      },
      { status: 401, statusText: 'Unauthorized' },
    );

    await expect(apiClient.get('/projects')).rejects.toBeInstanceOf(ApiError);

    expect(listener).toHaveBeenCalledTimes(1);
    window.removeEventListener('auth:logout', listener);
  });
});

function mockJsonResponse(body: unknown, init: ResponseInit = { status: 200 }) {
  fetchMock.mockResolvedValueOnce(
    new Response(JSON.stringify(body), {
      headers: { 'Content-Type': 'application/json' },
      ...init,
    }),
  );
}

function headersFromFetchCall(): Headers {
  const [, init] = fetchMock.mock.calls.at(-1) as [
    RequestInfo | URL,
    RequestInit,
  ];
  return new Headers(init.headers);
}

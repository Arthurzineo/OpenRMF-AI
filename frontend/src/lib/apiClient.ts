const DEFAULT_API_BASE_URL = 'http://localhost:8080/api/v1';
const AUTH_LOGOUT_EVENT = 'auth:logout';
const CSRF_COOKIE_NAME = 'openrmf_csrf';
const CSRF_HEADER_NAME = 'X-CSRF-Token';

type Provider = () => string | null;

export type ApiMeta = unknown;

export interface ApiResponse<T> {
  data: T;
  meta?: ApiMeta;
}

interface ApiSuccessEnvelope<T> {
  data?: T;
  meta?: ApiMeta;
}

interface ApiErrorEnvelope {
  error?: {
    code?: string;
    message?: string;
    details?: unknown;
  };
}

export interface ApiRequestOptions extends Omit<
  RequestInit,
  'body' | 'method'
> {
  headers?: HeadersInit;
}

export class ApiError extends Error {
  code: string;
  details?: unknown;
  status: number;

  constructor(params: {
    code: string;
    message: string;
    details?: unknown;
    status: number;
  }) {
    super(params.message);
    this.name = 'ApiError';
    this.code = params.code;
    this.details = params.details;
    this.status = params.status;
  }
}

let orgIdProvider: Provider = () => readLocalStorage('openrmf.activeOrgId');
let csrfRequest: Promise<void> | null = null;

export function setAuthTokenProvider(provider: Provider) {
  void provider;
}

export function setOrgIdProvider(provider: Provider) {
  orgIdProvider = provider;
}

export function resetApiClientProviders() {
  orgIdProvider = () => readLocalStorage('openrmf.activeOrgId');
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  options: ApiRequestOptions = {},
): Promise<T | null> {
  await ensureCSRFToken(method);

  const response = await fetch(buildUrl(path), {
    ...options,
    method,
    credentials: 'include',
    headers: buildHeaders(method, path, body, options.headers),
    body: serializeBody(body),
  });

  const parsedBody = await parseJsonBody<
    ApiSuccessEnvelope<T> & ApiErrorEnvelope
  >(response);

  if (!response.ok) {
    const apiError = normalizeError(response, parsedBody);
    dispatchLogoutForExpiredToken(apiError);
    throw apiError;
  }

  if (parsedBody == null) {
    return null;
  }

  return Object.prototype.hasOwnProperty.call(parsedBody, 'data')
    ? (parsedBody.data ?? null)
    : (parsedBody as T);
}

async function requestWithMeta<T>(
  method: string,
  path: string,
  body?: unknown,
  options: ApiRequestOptions = {},
): Promise<ApiResponse<T> | null> {
  await ensureCSRFToken(method);

  const response = await fetch(buildUrl(path), {
    ...options,
    method,
    credentials: 'include',
    headers: buildHeaders(method, path, body, options.headers),
    body: serializeBody(body),
  });

  const parsedBody = await parseJsonBody<
    ApiSuccessEnvelope<T> & ApiErrorEnvelope
  >(response);

  if (!response.ok) {
    const apiError = normalizeError(response, parsedBody);
    dispatchLogoutForExpiredToken(apiError);
    throw apiError;
  }

  if (parsedBody == null) {
    return null;
  }

  return {
    data: (Object.prototype.hasOwnProperty.call(parsedBody, 'data')
      ? parsedBody.data
      : parsedBody) as T,
    meta: parsedBody.meta,
  };
}

function buildHeaders(
  method: string,
  path: string,
  body: unknown,
  incomingHeaders?: HeadersInit,
): Headers {
  const headers = new Headers(incomingHeaders);
  const orgId = orgIdProvider();

  if (
    body !== undefined &&
    !(body instanceof FormData) &&
    !headers.has('Content-Type')
  ) {
    headers.set('Content-Type', 'application/json');
  }

  if (orgId && !isUnscopedPath(path)) {
    headers.set('X-Organization-ID', orgId);
  }

  if (isMutatingMethod(method) && !headers.has(CSRF_HEADER_NAME)) {
    const csrfToken = readCookie(CSRF_COOKIE_NAME);
    if (csrfToken) {
      headers.set(CSRF_HEADER_NAME, csrfToken);
    }
  }

  return headers;
}

export function buildCredentialHeaders(
  options: { includeCSRF?: boolean } = {},
): Headers {
  const headers = new Headers();
  const orgId = orgIdProvider();
  if (orgId) {
    headers.set('X-Organization-ID', orgId);
  }
  if (options.includeCSRF) {
    const csrfToken = readCookie(CSRF_COOKIE_NAME);
    if (csrfToken) {
      headers.set(CSRF_HEADER_NAME, csrfToken);
    }
  }
  return headers;
}

function buildUrl(path: string): string {
  if (/^https?:\/\//i.test(path)) {
    return path;
  }

  const baseUrl = import.meta.env.VITE_API_BASE_URL || DEFAULT_API_BASE_URL;
  const normalizedBase = baseUrl.replace(/\/+$/, '');
  const normalizedPath = path.startsWith('/') ? path : `/${path}`;

  return `${normalizedBase}${normalizedPath}`;
}

function serializeBody(body: unknown): BodyInit | undefined {
  if (body === undefined) {
    return undefined;
  }

  if (body instanceof FormData) {
    return body;
  }

  return JSON.stringify(body);
}

async function parseJsonBody<T>(response: Response): Promise<T | null> {
  if (response.status === 204) {
    return null;
  }

  const text = await response.text();
  if (!text) {
    return null;
  }

  try {
    return JSON.parse(text) as T;
  } catch {
    return null;
  }
}

function normalizeError(
  response: Response,
  body: ApiErrorEnvelope | null,
): ApiError {
  const error = body?.error;

  return new ApiError({
    code: error?.code || `HTTP_${response.status}`,
    message: error?.message || response.statusText || 'request failed',
    details: error?.details,
    status: response.status,
  });
}

function dispatchLogoutForExpiredToken(error: ApiError) {
  if (!isExpiredTokenError(error) || typeof window === 'undefined') {
    return;
  }

  window.dispatchEvent(new CustomEvent(AUTH_LOGOUT_EVENT));
}

function isExpiredTokenError(error: ApiError): boolean {
  if (error.code === 'TOKEN_EXPIRED') {
    return true;
  }

  if (error.code !== 'UNAUTHORIZED') {
    return false;
  }

  const detailsText =
    error.details == null ? '' : JSON.stringify(error.details);
  const haystack = `${error.message} ${detailsText}`.toLowerCase();

  return (
    haystack.includes('token_expired') || haystack.includes('token expired')
  );
}

function isAuthPath(path: string): boolean {
  try {
    return new URL(path, 'http://api-client.local').pathname.startsWith(
      '/auth/',
    );
  } catch {
    return path.startsWith('/auth/');
  }
}

function isUnscopedPath(path: string): boolean {
  if (isAuthPath(path)) return true;
  try {
    const pathname = new URL(path, 'http://api-client.local').pathname;
    return (
      pathname === '/platform' ||
      pathname.startsWith('/platform/') ||
      pathname.startsWith('/invitations/')
    );
  } catch {
    return false;
  }
}

function isMutatingMethod(method: string): boolean {
  return ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method.toUpperCase());
}

async function ensureCSRFToken(method: string): Promise<void> {
  if (!isMutatingMethod(method) || readCookie(CSRF_COOKIE_NAME)) {
    return;
  }

  if (!csrfRequest) {
    csrfRequest = fetch(buildUrl('/auth/csrf'), {
      credentials: 'include',
      method: 'GET',
    })
      .then(() => undefined)
      .finally(() => {
        csrfRequest = null;
      });
  }

  await csrfRequest;
}

function readCookie(name: string): string | null {
  if (typeof document === 'undefined') {
    return null;
  }

  const prefix = `${name}=`;
  const cookie = document.cookie
    .split(';')
    .map((item) => item.trim())
    .find((item) => item.startsWith(prefix));

  if (!cookie) {
    return null;
  }

  return decodeURIComponent(cookie.slice(prefix.length));
}

function readLocalStorage(key: string): string | null {
  if (typeof window === 'undefined') {
    return null;
  }

  return window.localStorage.getItem(key);
}

export const apiClient = {
  get: <T>(path: string, options?: ApiRequestOptions) =>
    request<T>('GET', path, undefined, options),
  post: <T>(path: string, body?: unknown, options?: ApiRequestOptions) =>
    request<T>('POST', path, body, options),
  put: <T>(path: string, body?: unknown, options?: ApiRequestOptions) =>
    request<T>('PUT', path, body, options),
  patch: <T>(path: string, body?: unknown, options?: ApiRequestOptions) =>
    request<T>('PATCH', path, body, options),
  delete: <T>(path: string, options?: ApiRequestOptions) =>
    request<T>('DELETE', path, undefined, options),
  withMeta: {
    get: <T>(path: string, options?: ApiRequestOptions) =>
      requestWithMeta<T>('GET', path, undefined, options),
    post: <T>(path: string, body?: unknown, options?: ApiRequestOptions) =>
      requestWithMeta<T>('POST', path, body, options),
    put: <T>(path: string, body?: unknown, options?: ApiRequestOptions) =>
      requestWithMeta<T>('PUT', path, body, options),
    patch: <T>(path: string, body?: unknown, options?: ApiRequestOptions) =>
      requestWithMeta<T>('PATCH', path, body, options),
    delete: <T>(path: string, options?: ApiRequestOptions) =>
      requestWithMeta<T>('DELETE', path, undefined, options),
  },
};

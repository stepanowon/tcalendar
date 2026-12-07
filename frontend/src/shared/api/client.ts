// fetch 클라이언트(아키텍처 6.2절, 7.1절, API 설계 2.2절). 토큰 첨부, CSRF 헤더, 401 갱신 후 1회 재시도.
import { ApiError, networkError, toApiError } from './errors';
import { clearSession, getAccessToken, setSession } from './session';
import type { components } from './generated/schema';

const BASE_PATH = '/api/v1';
const REFRESH_PATH = '/auth/sessions/current/refresh';
const REFRESH_LOCK = 'tcalendar-refresh';
const MUTATING = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

type QueryValue = string | number | boolean | undefined | string[];

export type RequestInit = {
  body?: unknown;
  query?: Record<string, QueryValue>;
};

type LockLike = {
  request(name: string, callback: () => Promise<boolean>): Promise<unknown>;
};

export type ApiClientOptions = {
  fetchImpl?: typeof fetch;
  locks?: LockLike;
  onSessionExpired?: () => void;
};

function buildQuery(query: RequestInit['query']): string {
  if (!query) return '';
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined) continue;
    // 같은 이름 반복(2.6절 예: sharer=a&sharer=b)
    if (Array.isArray(value)) value.forEach((v) => params.append(key, v));
    else params.append(key, String(value));
  }
  const s = params.toString();
  return s ? `?${s}` : '';
}

export function createApiClient(opts: ApiClientOptions = {}) {
  const doFetch: typeof fetch = opts.fetchImpl ?? ((...args) => fetch(...args));
  const getLocks = (): LockLike | undefined =>
    opts.locks ??
    (typeof navigator !== 'undefined' && 'locks' in navigator ? navigator.locks : undefined);

  let inflightRefresh: Promise<boolean> | null = null;

  async function send(method: string, path: string, init: RequestInit | undefined) {
    const headers: Record<string, string> = {
      Accept: 'application/json, application/problem+json',
    };
    if (init?.body !== undefined) headers['Content-Type'] = 'application/json; charset=utf-8';
    const token = getAccessToken();
    if (token) headers.Authorization = `Bearer ${token}`;
    if (MUTATING.has(method)) headers['X-TCalendar-CSRF'] = '1';
    try {
      return await doFetch(`${BASE_PATH}${path}${buildQuery(init?.query)}`, {
        method,
        headers,
        credentials: 'same-origin',
        ...(init?.body !== undefined ? { body: JSON.stringify(init.body) } : {}),
      });
    } catch {
      throw networkError();
    }
  }

  async function callRefresh(): Promise<boolean> {
    try {
      const res = await send('POST', REFRESH_PATH, undefined);
      if (!res.ok) return false;
      const data = (await res.json()) as components['schemas']['TokenResponse'];
      setSession({ accessToken: data.accessToken, member: data.member });
      return true;
    } catch {
      return false;
    }
  }

  // staleToken: 실패한 요청이 쓴 토큰. 락을 얻은 시점에 토큰이 바뀌었으면 이미 갱신된 것이다
  function refresh(staleToken: string | undefined): Promise<boolean> {
    if (inflightRefresh) return inflightRefresh;
    const run = async (): Promise<boolean> => {
      if (getAccessToken() !== staleToken) return true;
      return callRefresh();
    };
    const locks = getLocks();
    const p = (locks ? (locks.request(REFRESH_LOCK, run) as Promise<boolean>) : run()).finally(
      () => {
        inflightRefresh = null;
      },
    );
    inflightRefresh = p;
    return p;
  }

  async function request<T>(method: string, path: string, init?: RequestInit): Promise<T> {
    const upper = method.toUpperCase();
    const isAuthPath = path.startsWith('/auth/');
    const usedToken = getAccessToken();
    let res = await send(upper, path, init);

    if (res.status === 401 && !isAuthPath) {
      const err = await toApiError(res.clone());
      if (err.code === 'UNAUTHENTICATED') {
        const ok = await refresh(usedToken);
        if (!ok) {
          clearSession();
          opts.onSessionExpired?.();
          throw err;
        }
        res = await send(upper, path, init);
      } else {
        throw err;
      }
    }

    if (!res.ok) throw await toApiError(res);
    if (res.status === 204) return undefined as T;
    // 본문 없는 성공 응답(예: 202 Accepted, EP-14·EP-23)은 값이 없는 성공이다.
    const text = await res.text();
    if (text === '') return undefined as T;
    try {
      return JSON.parse(text) as T;
    } catch {
      throw new ApiError({ status: res.status, code: 'INTERNAL_ERROR' });
    }
  }

  // 세션이 없을 때(새로고침·직접 진입) 보호 화면이 갱신을 1회 시도한다(FE-04, 아키텍처 7.1절).
  // 요청 401의 갱신과 같은 락·진행 중 Promise를 쓴다.
  function refreshSession(): Promise<boolean> {
    return refresh(getAccessToken());
  }

  return { request, refreshSession };
}

export type ApiClient = ReturnType<typeof createApiClient>;

export const apiClient: ApiClient = createApiClient();

/** 기본 클라이언트로 EP-02 갱신을 1회 시도한다. 성공하면 세션이 저장된다. */
export const refreshSession = (): Promise<boolean> => apiClient.refreshSession();

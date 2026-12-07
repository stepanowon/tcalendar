import { afterEach, describe, expect, it, vi } from 'vitest';
import { createApiClient } from './client';
import {
  clearSession,
  getAccessToken,
  getSession,
  setSession,
  subscribe,
  type Session,
} from './session';

const member = { id: 'm1', loginId: 'doyun_h' } as unknown as Session['member'];
const urlOf = (u: string | URL | Request) =>
  typeof u === 'string' ? u : u instanceof URL ? u.href : u.url;

const TOKEN = 'SECRET-ACCESS-TOKEN-0123456789';

afterEach(() => clearSession());

describe('세션 저장소', () => {
  it('NFR-24 setSession 뒤 getAccessToken·getSession으로 읽고 clearSession으로 지운다', () => {
    expect(getAccessToken()).toBeUndefined();
    expect(getSession()).toBeNull();
    setSession({ accessToken: TOKEN, member });
    expect(getAccessToken()).toBe(TOKEN);
    expect(getSession()).toEqual({ accessToken: TOKEN, member });
    clearSession();
    expect(getAccessToken()).toBeUndefined();
    expect(getSession()).toBeNull();
  });

  it('6.3절 변경 때 구독자에게 알리고 구독 해제 뒤에는 알리지 않는다', () => {
    const listener = vi.fn();
    const unsubscribe = subscribe(listener);
    setSession({ accessToken: TOKEN, member });
    expect(listener).toHaveBeenCalledTimes(1);
    clearSession();
    expect(listener).toHaveBeenCalledTimes(2);
    clearSession(); // 이미 비어 있으면 알리지 않는다
    expect(listener).toHaveBeenCalledTimes(2);
    unsubscribe();
    setSession({ accessToken: TOKEN, member });
    expect(listener).toHaveBeenCalledTimes(2);
  });

  it('NFR-24 OPS-03 세션을 저장해도 localStorage·sessionStorage·document.cookie에 토큰이 없다', async () => {
    // 린트 규칙이 시험 밖의 저장소 접근을 막으므로 시험에서만 읽는다
    /* eslint-disable no-restricted-globals */
    localStorage.clear();
    sessionStorage.clear();
    const fetchImpl = vi.fn(() =>
      Promise.resolve(
        new Response(JSON.stringify({ ok: true }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      ),
    ) as unknown as typeof fetch;
    setSession({ accessToken: TOKEN, member });
    await createApiClient({ fetchImpl }).request('POST', '/schedules', { body: {} });

    expect(JSON.stringify({ ...localStorage })).not.toContain(TOKEN);
    expect(JSON.stringify({ ...sessionStorage })).not.toContain(TOKEN);
    expect(localStorage).toHaveLength(0);
    expect(sessionStorage).toHaveLength(0);
    expect(document.cookie).not.toContain(TOKEN);
    expect(document.cookie).toBe('');
    /* eslint-enable no-restricted-globals */
  });

  it('NFR-24 갱신으로 받은 새 토큰도 브라우저 저장소에 남지 않는다', async () => {
    /* eslint-disable no-restricted-globals */
    setSession({ accessToken: 'old', member });
    const fetchImpl = vi.fn((url: string | URL | Request) =>
      Promise.resolve(
        urlOf(url).endsWith('/refresh')
          ? new Response(JSON.stringify({ accessToken: TOKEN, member }), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            })
          : new Response(JSON.stringify({ status: 401, code: 'UNAUTHENTICATED' }), {
              status: 401,
              headers: { 'Content-Type': 'application/problem+json' },
            }),
      ),
    ) as unknown as typeof fetch;
    const locks = { request: <T>(_n: string, cb: () => Promise<T>) => cb() };
    await createApiClient({ fetchImpl, locks })
      .request('GET', '/x')
      .catch(() => undefined);
    expect(getAccessToken()).toBe(TOKEN);
    expect(localStorage).toHaveLength(0);
    expect(sessionStorage).toHaveLength(0);
    expect(document.cookie).not.toContain(TOKEN);
    /* eslint-enable no-restricted-globals */
  });
});

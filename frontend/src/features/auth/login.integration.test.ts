// AC-05, FR-03: 로그인 뒤 Access Token이 만료되어도 갱신 후 원 요청이 이어진다(통합형)
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession, createApiClient, getAccessToken, setSession } from '@/shared/api';

const member = { id: 'm1', loginId: 'jisu_lee', displayName: '지수' };
const json = (status: number, body: unknown, type = 'application/json') =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': type } });

describe('AC-05, FR-03 로그인 → 401 → 갱신 → 원 요청 재시도', () => {
  beforeEach(() => clearSession());

  it('로그인 직후 만료된 토큰의 요청이 갱신 뒤 새 토큰으로 이어진다', async () => {
    const calls: { url: string; auth: string | undefined }[] = [];
    let first = true;
    const fetchImpl = vi.fn<typeof fetch>((input, init) => {
      const url = input as string;
      calls.push({ url, auth: (init?.headers as Record<string, string>).Authorization });
      if (url.endsWith('/auth/sessions'))
        return Promise.resolve(json(200, { accessToken: 'old', expiresIn: 900, member }));
      if (url.endsWith('/auth/sessions/current/refresh'))
        return Promise.resolve(json(200, { accessToken: 'new', expiresIn: 900, member }));
      if (first) {
        first = false;
        return Promise.resolve(
          json(401, { status: 401, code: 'UNAUTHENTICATED' }, 'application/problem+json'),
        );
      }
      return Promise.resolve(json(200, { items: [] }));
    });
    const client = createApiClient({ fetchImpl, locks: { request: (_n, cb) => cb() } });

    const login = await client.request<{ accessToken: string; member: typeof member }>(
      'POST',
      '/auth/sessions',
      { body: { loginId: 'jisu_lee', password: 'x' } },
    );
    setSession({ accessToken: login.accessToken, member: login.member as never });
    const result = await client.request<{ items: unknown[] }>('GET', '/categories');

    expect(result).toEqual({ items: [] });
    expect(getAccessToken()).toBe('new');
    expect(calls.map((c) => `${c.url}|${c.auth ?? ''}`)).toEqual([
      '/api/v1/auth/sessions|',
      '/api/v1/categories|Bearer old',
      '/api/v1/auth/sessions/current/refresh|Bearer old',
      '/api/v1/categories|Bearer new',
    ]);
  });
});

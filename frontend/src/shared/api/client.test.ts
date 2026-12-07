import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from './errors';
import { createApiClient } from './client';
import { clearSession, getAccessToken, setSession, type Session } from './session';

const REFRESH_URL = '/api/v1/auth/sessions/current/refresh';
const member = { id: 'm1', loginId: 'doyun_h' } as unknown as Session['member'];

const urlOf = (u: string | URL | Request) =>
  typeof u === 'string' ? u : u instanceof URL ? u.href : u.url;

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
const problem = (status: number, code: string, extra: Record<string, unknown> = {}) =>
  new Response(JSON.stringify({ status, code, requestId: 'req-1', ...extra }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  });
const tokens = (accessToken: string) => json(200, { accessToken, member });

type Call = { url: string; init: RequestInit & { headers: Record<string, string> } };
type Handler = (call: Call, index: number) => Response | Promise<Response>;

function fakeFetch(handler: Handler) {
  const calls: Call[] = [];
  const fn = vi.fn((url: string | URL | Request, init?: RequestInit) => {
    const call = { url: urlOf(url), init: init as Call['init'] };
    calls.push(call);
    return Promise.resolve(handler(call, calls.length - 1));
  });
  return { fetchImpl: fn as unknown as typeof fetch, calls, fn };
}

// 직렬 Web Locks 가짜 객체: 같은 이름의 요청을 하나씩 실행한다
function fakeLocks() {
  let tail: Promise<unknown> = Promise.resolve();
  const request = vi.fn(<T>(_name: string, cb: () => Promise<T>): Promise<T> => {
    const run = tail.then(cb);
    tail = run.catch(() => undefined);
    return run;
  });
  return { request };
}

const login = (token = 'old-token') => setSession({ accessToken: token, member });
const auth = (c: Call) => c.init.headers.Authorization;

beforeEach(() => clearSession());
afterEach(() => clearSession());

describe('요청 헤더', () => {
  it.each(['POST', 'PUT', 'PATCH', 'DELETE'])(
    'NFR-24 변경 요청(%s)에 X-TCalendar-CSRF: 1을 붙인다',
    async (method) => {
      const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
      await createApiClient({ fetchImpl }).request(method, '/schedules', { body: { a: 1 } });
      expect(calls[0]?.init.headers['X-TCalendar-CSRF']).toBe('1');
      expect(calls[0]?.init.method).toBe(method);
    },
  );

  it('NFR-24 메서드는 대소문자와 무관하게 변경 메서드로 본다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('post', '/x');
    expect(calls[0]?.init.method).toBe('POST');
    expect(calls[0]?.init.headers['X-TCalendar-CSRF']).toBe('1');
  });

  it('NFR-24 GET에는 X-TCalendar-CSRF를 붙이지 않는다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('GET', '/categories');
    expect(calls[0]?.init.headers).not.toHaveProperty('X-TCalendar-CSRF');
  });

  it('Q-203 세션이 있으면 Authorization: Bearer를 붙인다', async () => {
    login('tok-1');
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('GET', '/categories');
    expect(auth(calls[0]!)).toBe('Bearer tok-1');
  });

  it('Q-203 세션이 없으면 Authorization을 붙이지 않는다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('GET', '/categories');
    expect(calls[0]?.init.headers).not.toHaveProperty('Authorization');
  });

  it('2.2절 /api/v1 접두를 붙이고 credentials는 same-origin이다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('GET', '/categories');
    expect(calls[0]?.url).toBe('/api/v1/categories');
    expect(calls[0]?.init.credentials).toBe('same-origin');
  });

  it('2.1절 본문이 있으면 JSON 직렬화와 Content-Type을 붙이고, 없으면 붙이지 않는다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    const client = createApiClient({ fetchImpl });
    await client.request('POST', '/categories', { body: { name: '업무', n: 1 } });
    await client.request('GET', '/categories');
    expect(calls[0]?.init.body).toBe(JSON.stringify({ name: '업무', n: 1 }));
    expect(calls[0]?.init.headers['Content-Type']).toMatch(/^application\/json/);
    expect(calls[1]?.init.body).toBeUndefined();
    expect(calls[1]?.init.headers).not.toHaveProperty('Content-Type');
  });

  it('2.6절 쿼리를 직렬화한다(undefined 제외, 배열은 같은 이름 반복, 인코딩)', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('GET', '/schedules', {
      query: {
        from: '2026-01-01',
        limit: 20,
        done: false,
        skip: undefined,
        sharer: ['a', 'b'],
        q: '가 나&=',
      },
    });
    const url = new URL(calls[0]!.url, 'http://x');
    expect(url.pathname).toBe('/api/v1/schedules');
    expect(url.searchParams.get('from')).toBe('2026-01-01');
    expect(url.searchParams.get('limit')).toBe('20');
    expect(url.searchParams.get('done')).toBe('false');
    expect(url.searchParams.has('skip')).toBe(false);
    expect(url.searchParams.getAll('sharer')).toEqual(['a', 'b']);
    expect(url.searchParams.get('q')).toBe('가 나&=');
  });

  it('2.6절 쿼리가 비었으면 ?를 붙이지 않는다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => json(200, {}));
    await createApiClient({ fetchImpl }).request('GET', '/x', { query: { a: undefined } });
    expect(calls[0]?.url).toBe('/api/v1/x');
  });
});

describe('응답 처리', () => {
  it('2.10절 200 본문을 JSON으로 돌려준다', async () => {
    const { fetchImpl } = fakeFetch(() => json(200, { id: 'c1' }));
    await expect(createApiClient({ fetchImpl }).request('GET', '/x')).resolves.toEqual({
      id: 'c1',
    });
  });

  it('2.10절 204는 undefined를 돌려준다', async () => {
    const { fetchImpl } = fakeFetch(() => new Response(null, { status: 204 }));
    await expect(createApiClient({ fetchImpl }).request('DELETE', '/x')).resolves.toBeUndefined();
  });

  it('2.10절 본문 없는 202는 undefined를 돌려준다(EP-14, EP-23)', async () => {
    const { fetchImpl } = fakeFetch(() => new Response(null, { status: 202 }));
    await expect(createApiClient({ fetchImpl }).request('POST', '/x')).resolves.toBeUndefined();
  });

  it('CODE-07 성공 응답 본문이 JSON이 아니면 INTERNAL_ERROR ApiError를 던진다', async () => {
    const { fetchImpl } = fakeFetch(() => new Response('<html>', { status: 200 }));
    await expect(createApiClient({ fetchImpl }).request('GET', '/x')).rejects.toMatchObject({
      code: 'INTERNAL_ERROR',
      status: 200,
    });
  });

  it('CODE-07 Problem 응답은 ApiError로 던진다', async () => {
    const { fetchImpl } = fakeFetch(() =>
      problem(422, 'VALIDATION_FAILED', { errors: [{ field: 'title', code: 'REQUIRED' }] }),
    );
    const err = await createApiClient({ fetchImpl })
      .request('POST', '/x', { body: {} })
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({
      status: 422,
      code: 'VALIDATION_FAILED',
      requestId: 'req-1',
      errors: [{ field: 'title', code: 'REQUIRED' }],
    });
  });

  it('CODE-07 Problem이 아닌 500은 INTERNAL_ERROR ApiError다', async () => {
    const { fetchImpl } = fakeFetch(
      () => new Response('oops', { status: 500, headers: { 'X-Request-Id': 'r9' } }),
    );
    await expect(createApiClient({ fetchImpl }).request('GET', '/x')).rejects.toMatchObject({
      status: 500,
      code: 'INTERNAL_ERROR',
      requestId: 'r9',
    });
  });

  it('CODE-07 네트워크 오류는 ApiError(NETWORK_ERROR)로 바꾸고 원 오류 문자열을 담지 않는다', async () => {
    const fetchImpl = vi.fn(() => Promise.reject(new TypeError('SECRET-NET-DETAIL')));
    const err = await createApiClient({ fetchImpl: fetchImpl as unknown as typeof fetch })
      .request('GET', '/x')
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 0, code: 'NETWORK_ERROR' });
    expect((err as ApiError).message).not.toContain('SECRET-NET-DETAIL');
  });
});

describe('401 갱신 흐름(Q-215, 아키텍처 7.1)', () => {
  // 보호 경로는 토큰이 old-token이면 401, new-token이면 200
  const protectedApi: Handler = (call) => {
    if (call.url === REFRESH_URL) return tokens('new-token');
    return auth(call) === 'Bearer new-token'
      ? json(200, { ok: true })
      : problem(401, 'UNAUTHENTICATED');
  };

  it('Q-215 401 UNAUTHENTICATED이면 EP-02로 갱신한 뒤 새 토큰으로 1회 재시도한다', async () => {
    login();
    const { fetchImpl, calls } = fakeFetch(protectedApi);
    const result = await createApiClient({ fetchImpl, locks: fakeLocks() }).request(
      'GET',
      '/schedules',
    );
    expect(result).toEqual({ ok: true });
    expect(calls.map((c) => c.url)).toEqual([
      '/api/v1/schedules',
      REFRESH_URL,
      '/api/v1/schedules',
    ]);
    expect(calls[1]?.init.method).toBe('POST');
    expect(calls[1]?.init.headers['X-TCalendar-CSRF']).toBe('1');
    expect(calls[1]?.init.credentials).toBe('same-origin');
    expect(auth(calls[2]!)).toBe('Bearer new-token');
    expect(getAccessToken()).toBe('new-token');
  });

  it('Q-215 재시도는 같은 메서드·본문·쿼리로 다시 보낸다', async () => {
    login();
    const { fetchImpl, calls } = fakeFetch(protectedApi);
    await createApiClient({ fetchImpl, locks: fakeLocks() }).request('PATCH', '/schedules/s1', {
      body: { title: 'x' },
      query: { v: 2 },
    });
    expect(calls[2]?.url).toBe('/api/v1/schedules/s1?v=2');
    expect(calls[2]?.init.method).toBe('PATCH');
    expect(calls[2]?.init.body).toBe(JSON.stringify({ title: 'x' }));
    expect(calls[2]?.init.headers['X-TCalendar-CSRF']).toBe('1');
  });

  it('Q-215 갱신은 Web Locks 안에서 실행한다', async () => {
    login();
    const locks = fakeLocks();
    const { fetchImpl } = fakeFetch(protectedApi);
    await createApiClient({ fetchImpl, locks }).request('GET', '/schedules');
    expect(locks.request).toHaveBeenCalledTimes(1);
  });

  it('Q-215 동시에 401 두 건이면 갱신은 1회만 한다', async () => {
    login();
    const locks = fakeLocks();
    const { fetchImpl, calls } = fakeFetch(protectedApi);
    const client = createApiClient({ fetchImpl, locks });
    const [a, b] = await Promise.all([
      client.request('GET', '/schedules'),
      client.request('GET', '/categories'),
    ]);
    expect(a).toEqual({ ok: true });
    expect(b).toEqual({ ok: true });
    expect(calls.filter((c) => c.url === REFRESH_URL)).toHaveLength(1);
    expect(calls.filter((c) => auth(c) === 'Bearer new-token')).toHaveLength(2);
  });

  it('Q-215 갱신이 느려도(진행 중) 두 번째 401은 같은 갱신을 기다린다', async () => {
    login();
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    const { fetchImpl, calls } = fakeFetch(async (call, i) => {
      if (call.url === REFRESH_URL) {
        await gate;
        return tokens('new-token');
      }
      return protectedApi(call, i);
    });
    const client = createApiClient({ fetchImpl, locks: fakeLocks() });
    const p1 = client.request('GET', '/a');
    const p2 = client.request('GET', '/b');
    await vi.waitFor(() => expect(calls.filter((c) => c.url !== REFRESH_URL)).toHaveLength(2));
    release();
    await Promise.all([p1, p2]);
    expect(calls.filter((c) => c.url === REFRESH_URL)).toHaveLength(1);
  });

  it('Q-215 다른 탭이 이미 갱신해 토큰이 바뀌었으면 갱신을 건너뛰고 재시도만 한다', async () => {
    login();
    const { fetchImpl, calls } = fakeFetch((call) => {
      if (call.url === REFRESH_URL) return tokens('unexpected');
      return auth(call) === 'Bearer new-token'
        ? json(200, { ok: true })
        : problem(401, 'UNAUTHENTICATED');
    });
    // 락을 기다리는 사이 다른 탭(같은 메모리를 흉내)이 새 토큰을 넣는다
    const locks = {
      request: vi.fn(<T>(_n: string, cb: () => Promise<T>) => {
        setSession({ accessToken: 'new-token', member });
        return cb();
      }),
    };
    const result = await createApiClient({ fetchImpl, locks }).request('GET', '/schedules');
    expect(result).toEqual({ ok: true });
    expect(calls.some((c) => c.url === REFRESH_URL)).toBe(false);
  });

  it('Q-215 갱신 후 갱신이 끝나면 다음 401에는 다시 갱신할 수 있다', async () => {
    login();
    let round = 0;
    const { fetchImpl, calls } = fakeFetch((call) => {
      if (call.url === REFRESH_URL) return tokens(`t${++round}`);
      return auth(call) === `Bearer t${round}` && round > 0
        ? json(200, {})
        : problem(401, 'UNAUTHENTICATED');
    });
    const client = createApiClient({ fetchImpl, locks: fakeLocks() });
    await client.request('GET', '/a');
    setSession({ accessToken: 'expired', member });
    await client.request('GET', '/b');
    expect(calls.filter((c) => c.url === REFRESH_URL)).toHaveLength(2);
  });

  it('Q-215 갱신이 실패하면 세션을 지우고 onSessionExpired를 부르고 원 401 ApiError를 던진다', async () => {
    login();
    const onSessionExpired = vi.fn();
    const { fetchImpl, calls } = fakeFetch((call) =>
      call.url === REFRESH_URL
        ? problem(401, 'REFRESH_TOKEN_INVALID')
        : problem(401, 'UNAUTHENTICATED'),
    );
    const err = await createApiClient({ fetchImpl, locks: fakeLocks(), onSessionExpired })
      .request('GET', '/schedules')
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 401, code: 'UNAUTHENTICATED' });
    expect(getAccessToken()).toBeUndefined();
    expect(onSessionExpired).toHaveBeenCalledTimes(1);
    expect(calls).toHaveLength(2); // 원 요청 + 갱신, 재시도 없음
  });

  it('Q-215 갱신 중 네트워크 오류도 실패로 처리한다', async () => {
    login();
    const onSessionExpired = vi.fn();
    const fetchImpl = vi.fn((url: string | URL | Request) =>
      urlOf(url) === REFRESH_URL
        ? Promise.reject(new TypeError('down'))
        : Promise.resolve(problem(401, 'UNAUTHENTICATED')),
    ) as unknown as typeof fetch;
    await expect(
      createApiClient({ fetchImpl, locks: fakeLocks(), onSessionExpired }).request('GET', '/x'),
    ).rejects.toMatchObject({ code: 'UNAUTHENTICATED' });
    expect(onSessionExpired).toHaveBeenCalledTimes(1);
    expect(getAccessToken()).toBeUndefined();
  });

  it('Q-215 동시 401 두 건에서 갱신이 실패하면 둘 다 원 401을 받는다', async () => {
    login();
    const { fetchImpl, calls } = fakeFetch((call) =>
      call.url === REFRESH_URL
        ? problem(401, 'REFRESH_TOKEN_INVALID')
        : problem(401, 'UNAUTHENTICATED'),
    );
    const client = createApiClient({ fetchImpl, locks: fakeLocks() });
    const results = await Promise.allSettled([
      client.request('GET', '/a'),
      client.request('GET', '/b'),
    ]);
    expect(results.map((r) => r.status)).toEqual(['rejected', 'rejected']);
    expect(calls.filter((c) => c.url === REFRESH_URL)).toHaveLength(1);
  });

  it('Q-215 재시도도 401이면 더 재시도하지 않는다', async () => {
    login();
    const { fetchImpl, calls } = fakeFetch((call) =>
      call.url === REFRESH_URL ? tokens('new-token') : problem(401, 'UNAUTHENTICATED'),
    );
    await expect(
      createApiClient({ fetchImpl, locks: fakeLocks() }).request('GET', '/schedules'),
    ).rejects.toMatchObject({ status: 401, code: 'UNAUTHENTICATED' });
    expect(calls.map((c) => c.url)).toEqual([
      '/api/v1/schedules',
      REFRESH_URL,
      '/api/v1/schedules',
    ]);
  });

  it('2.2절 갱신 엔드포인트 자체의 401은 갱신하지 않는다', async () => {
    login();
    const { fetchImpl, calls } = fakeFetch(() => problem(401, 'UNAUTHENTICATED'));
    await expect(
      createApiClient({ fetchImpl, locks: fakeLocks() }).request(
        'POST',
        '/auth/sessions/current/refresh',
      ),
    ).rejects.toMatchObject({ status: 401 });
    expect(calls).toHaveLength(1);
  });

  it('2.2절 인증 엔드포인트(로그인)의 401 INVALID_CREDENTIALS는 재시도하지 않는다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => problem(401, 'INVALID_CREDENTIALS'));
    await expect(
      createApiClient({ fetchImpl, locks: fakeLocks() }).request('POST', '/auth/sessions', {
        body: { loginId: 'a', password: 'b' },
      }),
    ).rejects.toMatchObject({ code: 'INVALID_CREDENTIALS' });
    expect(calls).toHaveLength(1);
  });

  it('2.2절 UNAUTHENTICATED가 아닌 401 코드는 갱신·재시도하지 않는다', async () => {
    login();
    const onSessionExpired = vi.fn();
    const { fetchImpl, calls } = fakeFetch(() => problem(401, 'INVALID_CREDENTIALS'));
    await expect(
      createApiClient({ fetchImpl, locks: fakeLocks(), onSessionExpired }).request(
        'PUT',
        '/account/password',
        {
          body: {},
        },
      ),
    ).rejects.toMatchObject({ status: 401, code: 'INVALID_CREDENTIALS' });
    expect(calls).toHaveLength(1);
    expect(onSessionExpired).not.toHaveBeenCalled();
    expect(getAccessToken()).toBe('old-token');
  });

  it.each([
    [429, 'RATE_LIMITED'],
    [422, 'VALIDATION_FAILED'],
    [403, 'FORBIDDEN'],
    [500, 'INTERNAL_ERROR'],
  ])('Q-215 %i %s는 자동 재시도하지 않는다', async (status, code) => {
    login();
    const { fetchImpl, calls } = fakeFetch(() => problem(status, code));
    await expect(
      createApiClient({ fetchImpl, locks: fakeLocks() }).request('POST', '/schedules', {
        body: {},
      }),
    ).rejects.toMatchObject({ status, code });
    expect(calls).toHaveLength(1);
  });

  it('Q-215 Web Locks가 없는 환경에서는 락 없이 갱신한다', async () => {
    login();
    vi.stubGlobal('navigator', {});
    const { fetchImpl, calls } = fakeFetch(protectedApi);
    await expect(createApiClient({ fetchImpl }).request('GET', '/schedules')).resolves.toEqual({
      ok: true,
    });
    expect(calls.filter((c) => c.url === REFRESH_URL)).toHaveLength(1);
    vi.unstubAllGlobals();
  });

  it('Q-215 locks를 주지 않으면 navigator.locks를 쓴다', async () => {
    login();
    const request = vi.fn(<T>(_n: string, cb: () => Promise<T>) => cb());
    vi.stubGlobal('navigator', { locks: { request } });
    const { fetchImpl } = fakeFetch(protectedApi);
    await createApiClient({ fetchImpl }).request('GET', '/schedules');
    expect(request).toHaveBeenCalledTimes(1);
    vi.unstubAllGlobals();
  });

  it('DEP-09 fetchImpl을 주지 않으면 전역 fetch를 호출한다', async () => {
    const spy = vi.fn(() => Promise.resolve(json(200, { g: 1 })));
    vi.stubGlobal('fetch', spy);
    await expect(createApiClient().request('GET', '/x')).resolves.toEqual({ g: 1 });
    expect(spy).toHaveBeenCalledTimes(1);
    vi.unstubAllGlobals();
  });
});

describe('refreshSession(FE-04, AC-11, FR-07)', () => {
  beforeEach(() => clearSession());
  afterEach(() => clearSession());

  it('AC-11 갱신 성공이면 true를 돌려주고 세션을 저장한다', async () => {
    const { fetchImpl, calls } = fakeFetch(() => tokens('fresh'));
    await expect(createApiClient({ fetchImpl }).refreshSession()).resolves.toBe(true);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe(REFRESH_URL);
    expect(calls[0]?.init.method).toBe('POST');
    expect(getAccessToken()).toBe('fresh');
  });

  it('AC-11 갱신 실패(401)면 false이고 세션을 저장하지 않는다', async () => {
    const { fetchImpl } = fakeFetch(() => problem(401, 'UNAUTHENTICATED'));
    await expect(createApiClient({ fetchImpl }).refreshSession()).resolves.toBe(false);
    expect(getAccessToken()).toBeUndefined();
  });

  it('AC-11 네트워크 오류도 false다', async () => {
    const fetchImpl = vi.fn(() => Promise.reject(new TypeError('x'))) as unknown as typeof fetch;
    await expect(createApiClient({ fetchImpl }).refreshSession()).resolves.toBe(false);
  });
});

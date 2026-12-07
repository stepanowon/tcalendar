import { describe, expect, it } from 'vitest';
import { ApiError, toApiError } from './errors';

const problem = (body: unknown, status: number, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/problem+json', ...headers },
  });

describe('toApiError', () => {
  it('CODE-07 Problem Details를 status, code, errors, requestId로 옮긴다', async () => {
    const err = await toApiError(
      problem(
        {
          type: 'urn:tcalendar:error:VALIDATION_FAILED',
          title: 'Request validation failed',
          status: 422,
          code: 'VALIDATION_FAILED',
          instance: '/api/v1/schedules',
          requestId: 'req-body',
          errors: [
            { field: 'title', code: 'LENGTH_OUT_OF_RANGE', params: { min: 1, max: 100 } },
            { field: 'period', code: 'START_AFTER_END' },
          ],
        },
        422,
      ),
    );
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(422);
    expect(err.code).toBe('VALIDATION_FAILED');
    expect(err.requestId).toBe('req-body');
    expect(err.errors).toEqual([
      { field: 'title', code: 'LENGTH_OUT_OF_RANGE', params: { min: 1, max: 100 } },
      { field: 'period', code: 'START_AFTER_END' },
    ]);
    expect(err.extensions).toEqual({});
  });

  it('CODE-07 title·detail은 ApiError 어디에도 없다(메시지 포함)', async () => {
    const err = await toApiError(
      problem(
        {
          title: 'TITLE-SENTINEL',
          detail: 'DETAIL-SENTINEL',
          status: 409,
          code: 'CONFLICT_X',
          requestId: 'r1',
          retryAfterSeconds: 7,
        },
        409,
      ),
    );
    const dump = [
      JSON.stringify(err),
      err.message,
      err.stack,
      Object.getOwnPropertyNames(err).join(),
    ].join('|');
    expect(dump).not.toContain('TITLE-SENTINEL');
    expect(dump).not.toContain('DETAIL-SENTINEL');
    expect(err).not.toHaveProperty('title');
    expect(err).not.toHaveProperty('detail');
    expect(err.extensions).not.toHaveProperty('title');
    expect(err.extensions).not.toHaveProperty('detail');
  });

  it('CODE-07 본문에 requestId가 없으면 X-Request-Id 헤더를 쓴다', async () => {
    const err = await toApiError(
      problem({ status: 403, code: 'FORBIDDEN' }, 403, { 'X-Request-Id': 'req-header' }),
    );
    expect(err.requestId).toBe('req-header');
  });

  it('CODE-07 본문 requestId가 헤더보다 우선한다', async () => {
    const err = await toApiError(
      problem({ status: 403, code: 'FORBIDDEN', requestId: 'req-body' }, 403, {
        'X-Request-Id': 'req-header',
      }),
    );
    expect(err.requestId).toBe('req-body');
  });

  it('CODE-07 코드별 확장 필드를 extensions에 보존하고 retryAfterSeconds를 옮긴다', async () => {
    const err = await toApiError(
      problem(
        {
          status: 429,
          code: 'RATE_LIMITED',
          retryAfterSeconds: 30,
          unavailableCategoryIds: ['a', 'b'],
          loginId: 'doyun_h',
        },
        429,
      ),
    );
    expect(err.retryAfterSeconds).toBe(30);
    expect(err.extensions).toMatchObject({
      retryAfterSeconds: 30,
      unavailableCategoryIds: ['a', 'b'],
      loginId: 'doyun_h',
    });
    expect(err.extensions).not.toHaveProperty('code');
    expect(err.extensions).not.toHaveProperty('errors');
  });

  it('CODE-07 retryAfterSeconds가 숫자가 아니면 옮기지 않는다', async () => {
    const err = await toApiError(
      problem({ status: 429, code: 'RATE_LIMITED', retryAfterSeconds: 'x' }, 429),
    );
    expect(err.retryAfterSeconds).toBeUndefined();
  });

  it('CODE-07 본문 status가 없으면 HTTP 상태를 쓴다', async () => {
    const err = await toApiError(problem({ code: 'NOT_FOUND' }, 404));
    expect(err.status).toBe(404);
  });

  it('CODE-07 형식이 틀린 errors 항목은 버린다', async () => {
    const err = await toApiError(
      problem(
        {
          status: 422,
          code: 'VALIDATION_FAILED',
          errors: [{ field: 'a' }, 'x', null, { field: 'b', code: 'C' }],
        },
        422,
      ),
    );
    expect(err.errors).toEqual([{ field: 'b', code: 'C' }]);
    const err2 = await toApiError(
      problem({ status: 422, code: 'VALIDATION_FAILED', errors: 'x' }, 422),
    );
    expect(err2.errors).toEqual([]);
  });

  it('CODE-07 Problem이 아닌 500은 INTERNAL_ERROR이고 본문을 옮기지 않는다', async () => {
    const res = new Response('<html>boom BODY-SENTINEL</html>', {
      status: 500,
      headers: { 'Content-Type': 'text/html', 'X-Request-Id': 'req-9' },
    });
    const err = await toApiError(res);
    expect(err.status).toBe(500);
    expect(err.code).toBe('INTERNAL_ERROR');
    expect(err.requestId).toBe('req-9');
    expect(err.errors).toEqual([]);
    expect(err.message).not.toContain('BODY-SENTINEL');
  });

  it('CODE-07 problem+json이지만 JSON이 깨졌거나 code가 없으면 INTERNAL_ERROR다', async () => {
    const broken = new Response('{not json', {
      status: 502,
      headers: { 'Content-Type': 'application/problem+json' },
    });
    const a = await toApiError(broken);
    expect(a.code).toBe('INTERNAL_ERROR');
    expect(a.status).toBe(502);
    const b = await toApiError(problem({ status: 500 }, 500));
    expect(b.code).toBe('INTERNAL_ERROR');
    const c = await toApiError(problem([1, 2], 500));
    expect(c.code).toBe('INTERNAL_ERROR');
  });
});

// FE-19: EP-50 호출(필터 파라미터 반복, 기간)
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import { jsonResponse, listBody, loginAs, mockApi, occurrence } from '../testkit';
import { listOccurrences, occurrenceQuery } from './calendarApi';

const none = { sharer: [], category: [], status: [] };

describe('occurrenceQuery', () => {
  it('비어 있는 필터 종류는 보내지 않는다(전체)', () => {
    expect(occurrenceQuery({ from: '2026-12-27', to: '2027-02-06', ...none })).toEqual({
      from: '2026-12-27',
      to: '2027-02-06',
    });
  });

  it('필터 값은 종류별 배열로 준다', () => {
    expect(
      occurrenceQuery({
        from: '2027-01-10',
        to: '2027-01-16',
        sharer: ['me', 'x'],
        category: ['c1'],
        status: ['OVERDUE'],
      }),
    ).toEqual({
      from: '2027-01-10',
      to: '2027-01-16',
      sharer: ['me', 'x'],
      category: ['c1'],
      status: ['OVERDUE'],
    });
  });
});

describe('listOccurrences', () => {
  beforeEach(() => loginAs());
  afterEach(() => {
    clearSession();
    vi.unstubAllGlobals();
  });

  it('EP50_GET /calendar/occurrences에 기간과 필터를 같은 이름 반복으로 보낸다', async () => {
    const calls = mockApi(() => jsonResponse(200, listBody([occurrence()])));
    const result = await listOccurrences({
      from: '2027-01-10',
      to: '2027-01-16',
      sharer: ['me', 'x'],
      category: [],
      status: ['OVERDUE'],
    });
    expect(result.items).toHaveLength(1);
    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({ method: 'GET', path: '/calendar/occurrences' });
    expect(calls[0]?.search).toBe(
      'from=2027-01-10&to=2027-01-16&sharer=me&sharer=x&status=OVERDUE',
    );
  });
});

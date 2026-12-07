// FE-18: 목록 정렬 주소 규칙과 행 표시 문자열(Q-173, Q-177, BR-27, AC-91~AC-93)
import { describe, expect, it } from 'vitest';
import type { Recurrence, ScheduleSummary } from '../api/scheduleApi';
import { DEFAULT_SORT, parseSort, sortHref } from './listParams';
import { formatRecurrenceMark, formatRowCategory, formatRowPeriod, mergePages } from './listView';

const p = (v: string | null) => ({ get: () => v });

describe('parseSort / sortHref', () => {
  it('Q-177: 없거나 모르는 값은 기본(startAsc)이고 알려진 값은 그대로다', () => {
    expect(parseSort(p(null))).toBe(DEFAULT_SORT);
    expect(parseSort(p('bogus'))).toBe('startAsc');
    expect(parseSort(p('startDesc'))).toBe('startDesc');
    expect(parseSort(p('endAsc'))).toBe('endAsc');
  });

  it('정렬만 바꾸고 다른 파라미터는 순서·값을 보존하며 cursor는 지운다', () => {
    expect(sortHref('/schedules', 'status=OVERDUE&cursor=x&schedule=a', 'endAsc')).toBe(
      '/schedules?status=OVERDUE&schedule=a&sort=endAsc',
    );
    expect(sortHref('/schedules', 'sort=endAsc&status=OVERDUE', 'startAsc')).toBe(
      '/schedules?status=OVERDUE',
    );
    expect(sortHref('/schedules', 'sort=endAsc', 'startAsc')).toBe('/schedules');
  });
});

describe('행 표시', () => {
  const at = (start: string, end: string) => ({
    allDay: false,
    start,
    end,
    startDate: null,
    endDate: null,
  });

  it('시각 일정: 같은 날이면 종료는 시각만, 다른 날이면 날짜도', () => {
    expect(formatRowPeriod(at('2027-01-06T10:00:00+09:00', '2027-01-06T10:30:00+09:00'))).toBe(
      '2027-01-06 10:00 ~ 10:30',
    );
    expect(formatRowPeriod(at('2027-01-06T22:00:00+09:00', '2027-01-07T01:00:00+09:00'))).toBe(
      '2027-01-06 22:00 ~ 2027-01-07 01:00',
    );
  });

  it('종일: 하루는 날짜 하나, 여러 날은 범위, 끝에 "종일"', () => {
    const allDay = (s: string, e: string) => ({
      allDay: true,
      start: null,
      end: null,
      startDate: s,
      endDate: e,
    });
    expect(formatRowPeriod(allDay('2027-01-12', '2027-01-12'))).toBe('2027-01-12 종일');
    expect(formatRowPeriod(allDay('2027-01-12', '2027-01-14'))).toBe(
      '2027-01-12 ~ 2027-01-14 종일',
    );
  });

  it('반복 표시: 반복 없음은 빈 문자열, 종료 일시 정렬에서만 종료 안내가 붙는다', () => {
    const weekly: Recurrence = {
      frequency: 'WEEKLY',
      weekdays: ['MON'],
      end: { type: 'NONE', untilDate: null },
    };
    const until: Recurrence = {
      frequency: 'MONTHLY',
      weekdays: [],
      end: { type: 'UNTIL_DATE', untilDate: '2027-06-30' },
    };
    expect(formatRecurrenceMark(null, 'endAsc')).toBe('');
    expect(formatRecurrenceMark(weekly, 'startAsc')).toBe('매주 반복');
    expect(formatRecurrenceMark(weekly, 'startDesc')).toBe('매주 반복');
    expect(formatRecurrenceMark(weekly, 'endAsc')).toBe('매주 반복 무기한');
    expect(formatRecurrenceMark(until, 'endAsc')).toBe('매월 반복 ~2027-06-30까지');
  });

  it('카테고리: 공유받은 일정은 소유자 / 카테고리', () => {
    const base = {
      id: 'a',
      title: 't',
      access: 'OWNER',
      owner: null,
      category: { id: 'c', name: '출장', initial: '출' },
    } as unknown as ScheduleSummary;
    expect(formatRowCategory(base)).toBe('출장');
    expect(formatRowCategory({ ...base, owner: { displayName: '김민호', initial: '김' } })).toBe(
      '김민호 / 출장',
    );
  });

  it('AC-93: 쪽을 합칠 때 같은 일정은 먼저 나온 것만 남는다', () => {
    const s = (id: string) => ({ id }) as ScheduleSummary;
    expect(
      mergePages([{ items: [s('a'), s('b')] }, { items: [s('b'), s('c')] }]).map((x) => x.id),
    ).toEqual(['a', 'b', 'c']);
  });
});

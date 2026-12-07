import { describe, expect, it } from 'vitest';

import {
  addDays,
  addMonths,
  endOfMonth,
  endOfWeek,
  startOfMonth,
  startOfWeek,
  todayIn,
} from './index';

// 모든 입력은 고정 순간·달력 날짜 문자열이라 실행 TZ(process TZ)와 무관해야 한다.
describe('FE-06 todayIn: 회원 시간대 기준 오늘 (CODE-09)', () => {
  it('같은 순간이 시간대에 따라 다른 날짜가 된다', () => {
    const now = new Date('2027-01-01T20:00:00Z');
    expect(todayIn('Asia/Seoul', now)).toBe('2027-01-02'); // 05:00 KST
    expect(todayIn('America/Los_Angeles', now)).toBe('2027-01-01'); // 12:00 PST
    expect(todayIn('UTC', now)).toBe('2027-01-01');
  });

  it.each([
    ['2027-01-01T14:59:59Z', 'Asia/Seoul', '2027-01-01'],
    ['2027-01-01T15:00:00Z', 'Asia/Seoul', '2027-01-02'],
    ['2027-01-01T07:59:59Z', 'America/Los_Angeles', '2026-12-31'],
    ['2027-01-01T08:00:00Z', 'America/Los_Angeles', '2027-01-01'],
    ['2027-06-30T23:59:59Z', 'UTC', '2027-06-30'],
    ['2027-07-01T00:00:00Z', 'UTC', '2027-07-01'],
    ['2027-01-01T00:00:00Z', 'Pacific/Kiritimati', '2027-01-01'], // UTC+14
    ['2027-01-01T10:00:00Z', 'Pacific/Kiritimati', '2027-01-02'],
    ['2027-01-01T10:59:59Z', 'Pacific/Pago_Pago', '2026-12-31'], // UTC-11
  ])('%s @ %s → %s (자정 경계)', (iso, tz, expected) => {
    expect(todayIn(tz, new Date(iso))).toBe(expected);
  });

  describe('DST 전환일', () => {
    it('봄(2027-03-14 뉴욕, 23시간짜리 날): 자정 경계와 전환 직후', () => {
      expect(todayIn('America/New_York', new Date('2027-03-14T04:59:59Z'))).toBe('2027-03-13');
      expect(todayIn('America/New_York', new Date('2027-03-14T05:00:00Z'))).toBe('2027-03-14');
      expect(todayIn('America/New_York', new Date('2027-03-14T06:59:59Z'))).toBe('2027-03-14'); // 01:59:59 EST
      expect(todayIn('America/New_York', new Date('2027-03-14T07:00:00Z'))).toBe('2027-03-14'); // 03:00 EDT
      expect(todayIn('America/New_York', new Date('2027-03-15T03:59:59Z'))).toBe('2027-03-14'); // 23:59:59 EDT
      expect(todayIn('America/New_York', new Date('2027-03-15T04:00:00Z'))).toBe('2027-03-15');
    });

    it('가을(2027-11-07 뉴욕, 25시간짜리 날): 같은 벽시계 01시가 두 번', () => {
      expect(todayIn('America/New_York', new Date('2027-11-07T03:59:59Z'))).toBe('2027-11-06');
      expect(todayIn('America/New_York', new Date('2027-11-07T04:00:00Z'))).toBe('2027-11-07');
      expect(todayIn('America/New_York', new Date('2027-11-07T05:30:00Z'))).toBe('2027-11-07'); // 01:30 EDT
      expect(todayIn('America/New_York', new Date('2027-11-07T06:30:00Z'))).toBe('2027-11-07'); // 01:30 EST
      expect(todayIn('America/New_York', new Date('2027-11-08T04:59:59Z'))).toBe('2027-11-07');
      expect(todayIn('America/New_York', new Date('2027-11-08T05:00:00Z'))).toBe('2027-11-08');
    });

    it('시간대마다 전환일이 다르다(LA는 같은 순간 이미 전날)', () => {
      const now = new Date('2027-03-14T08:30:00Z');
      expect(todayIn('America/New_York', now)).toBe('2027-03-14');
      expect(todayIn('America/Los_Angeles', now)).toBe('2027-03-14'); // 00:30 PST
      expect(todayIn('America/Los_Angeles', new Date('2027-03-14T07:30:00Z'))).toBe('2027-03-13');
    });
  });

  it('윤일(2028-02-29)과 연말·연초', () => {
    expect(todayIn('Asia/Seoul', new Date('2028-02-28T15:00:00Z'))).toBe('2028-02-29');
    expect(todayIn('Asia/Seoul', new Date('2028-02-29T15:00:00Z'))).toBe('2028-03-01');
    expect(todayIn('Asia/Seoul', new Date('2027-12-31T15:00:00Z'))).toBe('2028-01-01');
  });

  it('now를 생략하면 현재 시각으로 YYYY-MM-DD를 돌려준다', () => {
    expect(todayIn('Asia/Seoul')).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});

describe('FE-06 addDays', () => {
  it.each([
    ['2027-03-09', 0, '2027-03-09'],
    ['2027-03-09', 1, '2027-03-10'],
    ['2027-03-09', -9, '2027-02-28'],
    ['2027-01-31', 1, '2027-02-01'],
    ['2027-12-31', 1, '2028-01-01'],
    ['2028-01-01', -1, '2027-12-31'],
    ['2027-02-28', 1, '2027-03-01'], // 평년
    ['2028-02-28', 1, '2028-02-29'], // 윤년
    ['2028-02-28', 2, '2028-03-01'],
    ['2028-03-01', -1, '2028-02-29'],
    ['2027-03-13', 1, '2027-03-14'], // 미국 DST 전환일을 지나도 하루씩
    ['2027-03-13', 2, '2027-03-15'],
    ['2027-11-06', 1, '2027-11-07'],
    ['2027-11-06', 2, '2027-11-08'],
    ['2027-01-01', 365, '2028-01-01'],
    ['2028-01-01', 366, '2029-01-01'],
    ['2027-03-09', 42, '2027-04-20'],
  ])('%s %+d일 → %s', (d, n, expected) => {
    expect(addDays(d, n)).toBe(expected);
  });

  it('왕복하면 원래 날짜', () => {
    for (const d of ['2027-03-14', '2027-11-07', '2028-02-29', '2027-12-31']) {
      expect(addDays(addDays(d, 100), -100)).toBe(d);
    }
  });
});

describe('FE-06 addMonths: 말일 보정', () => {
  it.each([
    ['2027-01-31', 1, '2027-02-28'],
    ['2028-01-31', 1, '2028-02-29'],
    ['2027-03-31', -1, '2027-02-28'],
    ['2027-03-31', 1, '2027-04-30'],
    ['2027-05-31', 1, '2027-06-30'],
    ['2028-02-29', 12, '2029-02-28'],
    ['2028-02-29', 48, '2032-02-29'],
    ['2027-01-15', 1, '2027-02-15'],
    ['2027-12-15', 1, '2028-01-15'],
    ['2027-01-15', -1, '2026-12-15'],
    ['2027-01-31', 0, '2027-01-31'],
    ['2027-01-31', 13, '2028-02-29'],
    ['2027-03-14', 8, '2027-11-14'], // DST 전환일에도 달력 날짜 그대로
  ])('%s %+d개월 → %s', (d, n, expected) => {
    expect(addMonths(d, n)).toBe(expected);
  });
});

describe('FE-06 주·월 경계 (주 시작 일요일, Q-91)', () => {
  it.each([
    ['2027-03-14', '2027-03-14', '2027-03-20'], // 일요일
    ['2027-03-17', '2027-03-14', '2027-03-20'], // 수요일
    ['2027-03-20', '2027-03-14', '2027-03-20'], // 토요일
    ['2027-03-21', '2027-03-21', '2027-03-27'],
    ['2027-01-01', '2026-12-27', '2027-01-02'], // 연도 걸침
    ['2028-02-29', '2028-02-27', '2028-03-04'], // 윤일
  ])('%s의 주는 %s ~ %s', (d, start, end) => {
    expect(startOfWeek(d)).toBe(start);
    expect(endOfWeek(d)).toBe(end);
  });

  it.each([
    ['2027-02-15', '2027-02-01', '2027-02-28'],
    ['2028-02-15', '2028-02-01', '2028-02-29'],
    ['2027-12-31', '2027-12-01', '2027-12-31'],
    ['2027-04-01', '2027-04-01', '2027-04-30'],
  ])('%s의 달은 %s ~ %s', (d, start, end) => {
    expect(startOfMonth(d)).toBe(start);
    expect(endOfMonth(d)).toBe(end);
  });
});

describe('FE-06 날짜 문자열 검증', () => {
  it.each(['', '2027-3-9', '2027/03/09', 'abc', '2027-03-09T00:00:00Z'])(
    '형식이 아니면 RangeError: %j',
    (d) => {
      expect(() => addDays(d, 1)).toThrow(RangeError);
      expect(() => addMonths(d, 1)).toThrow(RangeError);
      expect(() => startOfWeek(d)).toThrow(RangeError);
    },
  );
});

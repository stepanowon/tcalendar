// FE-19: 뷰·기준 날짜·보이는 범위·이동·제목(AC-46, Q-91, EP-50 기간 최대 42일)
import { describe, expect, it } from 'vitest';
import {
  calendarHref,
  daysBetween,
  isValidDate,
  parseCalendarParams,
  periodTitle,
  shiftDate,
  visibleRange,
  weekdayIndex,
  weekdayLabel,
} from './period';

const params = (q: string) => new URLSearchParams(q);

describe('parseCalendarParams', () => {
  it('AC46_주소의 뷰와 날짜를 읽는다', () => {
    expect(parseCalendarParams(params('view=week&date=2027-01-13'), '2027-01-11')).toEqual({
      view: 'week',
      date: '2027-01-13',
    });
  });

  it('AC46_없거나 올바르지 않으면 월뷰와 오늘로 본다', () => {
    const today = '2027-01-11';
    expect(parseCalendarParams(params(''), today)).toEqual({ view: 'month', date: today });
    expect(parseCalendarParams(params('view=year&date=2027-02-30'), today)).toEqual({
      view: 'month',
      date: today,
    });
    expect(parseCalendarParams(params('view=day&date=abc'), today)).toEqual({
      view: 'day',
      date: today,
    });
  });
});

describe('isValidDate', () => {
  it.each([
    ['2027-01-13', true],
    ['2028-02-29', true],
    ['2027-02-29', false],
    ['2027-13-01', false],
    ['2027-1-1', false],
  ])('%s → %s', (value, expected) => expect(isValidDate(value)).toBe(expected));
});

describe('visibleRange', () => {
  it('EP50_월뷰는 6주 격자 42일이며 API 설계의 예와 같다(2027-01 → 2026-12-27 ~ 2027-02-06)', () => {
    const r = visibleRange('month', '2027-01-13');
    expect(r).toEqual({ from: '2026-12-27', to: '2027-02-06' });
    expect(daysBetween(r.from, r.to) + 1).toBe(42);
  });

  it.each(['2027-01-01', '2027-02-28', '2027-03-01', '2028-02-29', '2027-08-31', '2027-12-31'])(
    'EP50_월뷰는 어느 달이든 일요일에 시작해 정확히 42일이다 (%s)',
    (date) => {
      const r = visibleRange('month', date);
      expect(weekdayIndex(r.from)).toBe(0);
      expect(daysBetween(r.from, r.to) + 1).toBe(42);
    },
  );

  it('AC46_주뷰는 일요일부터 토요일까지다', () => {
    expect(visibleRange('week', '2027-01-13')).toEqual({ from: '2027-01-10', to: '2027-01-16' });
    expect(visibleRange('week', '2027-01-10')).toEqual({ from: '2027-01-10', to: '2027-01-16' });
    expect(visibleRange('week', '2027-01-16')).toEqual({ from: '2027-01-10', to: '2027-01-16' });
  });

  it('일뷰는 그 날 하루다', () => {
    expect(visibleRange('day', '2027-01-13')).toEqual({ from: '2027-01-13', to: '2027-01-13' });
  });
});

describe('shiftDate', () => {
  it('AC46_월뷰는 달 단위로 옮기고 말일을 넘으면 그 달 말일로 맞춘다', () => {
    expect(shiftDate('month', '2027-01-31', 1)).toBe('2027-02-28');
    expect(shiftDate('month', '2027-03-15', -1)).toBe('2027-02-15');
  });

  it('AC46_주뷰는 7일, 일뷰는 1일 단위다', () => {
    expect(shiftDate('week', '2027-01-13', 1)).toBe('2027-01-20');
    expect(shiftDate('week', '2027-01-13', -1)).toBe('2027-01-06');
    expect(shiftDate('day', '2027-01-01', -1)).toBe('2026-12-31');
    expect(shiftDate('day', '2027-01-31', 1)).toBe('2027-02-01');
  });
});

describe('periodTitle·요일', () => {
  it('와이어프레임 5.7절 ① 제목 형식', () => {
    expect(periodTitle('month', '2027-01-13')).toBe('2027-01');
    expect(periodTitle('week', '2027-01-13')).toBe('2027-01-10 ~ 2027-01-16');
    expect(periodTitle('day', '2027-01-13')).toBe('2027-01-13 (수)');
  });

  it('요일 글자는 일요일부터다', () => {
    expect(['2027-01-10', '2027-01-11', '2027-01-16'].map(weekdayLabel)).toEqual([
      '일',
      '월',
      '토',
    ]);
  });
});

describe('calendarHref', () => {
  it('뷰와 날짜만 바꾸고 필터·오버레이 파라미터는 그대로 둔다', () => {
    expect(
      calendarHref('/calendar', '?sharer=me&status=OVERDUE&schedule=new', {
        view: 'week',
        date: '2027-01-13',
      }),
    ).toBe('/calendar?sharer=me&status=OVERDUE&schedule=new&view=week&date=2027-01-13');
    expect(
      calendarHref('/calendar', 'view=month&date=2027-01-01', { view: 'day', date: '2027-01-02' }),
    ).toBe('/calendar?view=day&date=2027-01-02');
  });
});

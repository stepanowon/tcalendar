// FE-16: SCR-09 표시 문자열과 상세 검색 파라미터
import { describe, expect, it } from 'vitest';
import { formatPeriod, formatRecurrence } from './detailView';
import {
  closeFormHref,
  openDetailHref,
  openFormHref,
  parseScheduleDetailTarget,
  parseScheduleFormTarget,
} from './overlayParams';

const ID = '0190f3a0-2000-7000-8000-000000000001';
const params = (q: string) => new URLSearchParams(q);
const timed = (start: string, end: string) => ({
  allDay: false,
  start,
  end,
  startDate: null,
  endDate: null,
});

describe('formatPeriod (BR-05, FR-28)', () => {
  it('서버가 준 오프셋 문자열의 현지 값을 변환 없이 시간대 이름과 보인다', () => {
    expect(
      formatPeriod(
        timed('2027-01-13T01:00:00-05:00', '2027-01-13T02:00:00-05:00'),
        'America/New_York',
      ),
    ).toBe('2027-01-13 01:00 ~ 02:00 (America/New_York)');
  });
  it('날짜가 다르면 종료에도 날짜를 쓴다', () => {
    expect(
      formatPeriod(timed('2027-03-13T23:00:00+09:00', '2027-03-14T01:30:00+09:00'), 'Asia/Seoul'),
    ).toBe('2027-03-13 23:00 ~ 2027-03-14 01:30 (Asia/Seoul)');
  });
  it('종일은 "종일"과 날짜만, 하루면 한 날짜', () => {
    const base = { allDay: true, start: null, end: null };
    expect(formatPeriod({ ...base, startDate: '2027-02-01', endDate: '2027-02-01' }, 'UTC')).toBe(
      '종일 2027-02-01 (UTC)',
    );
    expect(formatPeriod({ ...base, startDate: '2027-02-01', endDate: null }, 'UTC')).toBe(
      '종일 2027-02-01 (UTC)',
    );
  });
});

describe('formatRecurrence (BR-28)', () => {
  it('반복 없음, 주기, 요일, 종료 조건을 문장으로 쓴다', () => {
    expect(formatRecurrence(null)).toBe('없음');
    const end = { type: 'NONE', untilDate: null } as const;
    expect(formatRecurrence({ frequency: 'MONTHLY', weekdays: [], end })).toBe('매월, 무기한');
    expect(formatRecurrence({ frequency: 'YEARLY', weekdays: [], end })).toBe('매년, 무기한');
    expect(formatRecurrence({ frequency: 'WEEKLY', weekdays: ['MON', 'WED'], end })).toBe(
      '매주 월요일, 수요일, 무기한',
    );
    expect(
      formatRecurrence({
        frequency: 'DAILY',
        weekdays: [],
        end: { type: 'UNTIL_DATE', untilDate: '2027-12-31' },
      }),
    ).toBe('매일, 2027-12-31까지');
  });
});

describe('상세 검색 파라미터 (Q-166, Q-303)', () => {
  it('schedule=<id>는 상세, 회차는 occurrence', () => {
    expect(parseScheduleDetailTarget(params(`schedule=${ID}`))).toEqual({ id: ID });
    expect(parseScheduleDetailTarget(params(`schedule=${ID}&occurrence=2027-01-04`))).toEqual({
      id: ID,
      occurrence: '2027-01-04',
    });
  });
  it('잘못된 회차 값은 버리고, id가 아니거나 edit=1이면 상세가 아니다', () => {
    expect(parseScheduleDetailTarget(params(`schedule=${ID}&occurrence=2027-13-40`))).toEqual({
      id: ID,
    });
    expect(parseScheduleDetailTarget(params('schedule=new'))).toBeNull();
    expect(parseScheduleDetailTarget(params('schedule=abc'))).toBeNull();
    expect(parseScheduleDetailTarget(params(''))).toBeNull();
    expect(parseScheduleDetailTarget(params(`schedule=${ID}&edit=1`))).toBeNull();
    expect(parseScheduleFormTarget(params(`schedule=${ID}`))).toBeNull();
  });
  it('열기는 다른 파라미터를 보존하고, 닫기는 회차까지 지운다', () => {
    const open = openDetailHref('/calendar', 'status=DONE&occurrence=2027-01-04', {
      id: ID,
      occurrence: '2027-01-11',
    });
    expect(open).toBe(`/calendar?status=DONE&schedule=${ID}&occurrence=2027-01-11`);
    expect(closeFormHref('/calendar', open.split('?')[1]!)).toBe('/calendar?status=DONE');
    expect(
      openFormHref('/calendar', `schedule=${ID}&occurrence=2027-01-04`, { mode: 'edit', id: ID }),
    ).toBe(`/calendar?schedule=${ID}&edit=1`);
  });
});

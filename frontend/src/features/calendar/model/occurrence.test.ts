// FE-19: EP-50 회차 → 캘린더 이벤트, 낭독기 이름(AC-36, AC-47, AC-48, BR-17, NFR-33, NFR-41)
import { describe, expect, it } from 'vitest';
import { allDayOccurrence, occurrence, sharedOccurrence } from '../testkit';
import { formatTimeOfDay, utcDateString } from './gridDates';
import {
  accessibleName,
  badgeName,
  itemsOn,
  occurrenceKey,
  occursOn,
  periodText,
  timeRangeText,
  toCalendarEvent,
  toCalendarEvents,
  wallDateTime,
} from './occurrence';

describe('toCalendarEvent', () => {
  it('AC36_시각 일정은 오프셋을 떼고 현지 값 그대로 준다(변환하지 않는다)', () => {
    const a = toCalendarEvent(sharedOccurrence());
    expect(a).toMatchObject({
      start: '2027-01-13T01:00:00',
      end: '2027-01-13T02:00:00',
      allDay: false,
    });
    // 다른 오프셋이어도 적힌 현지 값이 그대로다
    const seoul = toCalendarEvent(
      occurrence({
        period: {
          allDay: false,
          start: '2027-01-13T15:00:00+09:00',
          end: '2027-01-13T16:00:00+09:00',
          startDate: null,
          endDate: null,
        },
      }),
    );
    expect(seoul).toMatchObject({ start: '2027-01-13T15:00:00', end: '2027-01-13T16:00:00' });
  });

  it('종일 일정은 종료일(포함)에 하루를 더해 배타적 끝으로 준다', () => {
    expect(toCalendarEvent(allDayOccurrence())).toMatchObject({
      start: '2027-01-12',
      end: '2027-01-15',
      allDay: true,
    });
  });

  it('기간 값이 비어 있으면 건너뛴다', () => {
    const broken = occurrence({
      period: { allDay: false, start: null, end: null, startDate: null, endDate: null },
    });
    const brokenAllDay = occurrence({
      period: { allDay: true, start: null, end: null, startDate: null, endDate: null },
    });
    expect(toCalendarEvent(broken)).toBeNull();
    expect(toCalendarEvent(brokenAllDay)).toBeNull();
    expect(toCalendarEvents([broken, occurrence(), brokenAllDay])).toHaveLength(1);
  });

  it('AC47_같은 일정의 회차는 서로 다른 키를 가진다', () => {
    const dates = ['2027-01-13', '2027-01-20', '2027-01-27'];
    const keys = dates.map((d) =>
      occurrenceKey(occurrence({ recurring: true, occurrenceStartDate: d })),
    );
    expect(new Set(keys).size).toBe(3);
    expect(occurrenceKey(occurrence())).not.toBe(keys[0]);
  });

  it('wallDateTime은 초 단위까지만 남긴다', () => {
    expect(wallDateTime('2027-03-14T03:00:00-04:00')).toBe('2027-03-14T03:00:00');
  });
});

describe('기간 문구와 낭독기 이름', () => {
  it('시각 일정 기간', () => {
    expect(periodText(occurrence())).toBe('2027-01-13 10:00 ~ 10:30');
    expect(timeRangeText(occurrence())).toBe('10:00 ~ 10:30');
  });

  it('날을 넘기면 끝에도 날짜를 쓴다', () => {
    const over = occurrence({
      period: {
        allDay: false,
        start: '2027-01-13T23:00:00-05:00',
        end: '2027-01-14T01:00:00-05:00',
        startDate: null,
        endDate: null,
      },
    });
    expect(periodText(over)).toBe('2027-01-13 23:00 ~ 2027-01-14 01:00');
  });

  it('종일 기간: 여러 날과 하루', () => {
    expect(periodText(allDayOccurrence())).toBe('2027-01-12 ~ 2027-01-14 종일');
    expect(timeRangeText(allDayOccurrence())).toBe('종일');
    const one = allDayOccurrence({
      period: {
        allDay: true,
        start: null,
        end: null,
        startDate: '2027-01-12',
        endDate: '2027-01-12',
      },
    });
    expect(periodText(one)).toBe('2027-01-12 종일');
  });

  it('기간 값이 없으면 빈 글자', () => {
    const broken = occurrence({
      period: { allDay: false, start: null, end: null, startDate: null, endDate: null },
    });
    expect(periodText(broken)).toBe('');
    expect(timeRangeText(broken)).toBe('종일');
  });

  it('AC48_내 일정 이름은 제목, 기간, 상태다. 반복이면 "반복"이 붙는다', () => {
    expect(accessibleName(occurrence({ progressStatus: 'OVERDUE' }))).toBe(
      '주간 1:1, 2027-01-13 10:00 ~ 10:30, 기한 초과',
    );
    expect(accessibleName(occurrence({ recurring: true, occurrenceStartDate: '2027-01-13' }))).toBe(
      '주간 1:1, 2027-01-13 10:00 ~ 10:30, 시작 전, 반복',
    );
  });

  it('NFR33_공유받은 일정 이름에 공유받은 일정, 소유자, 읽기 전용이 있다', () => {
    expect(accessibleName(sharedOccurrence({ progressStatus: 'IN_PROGRESS' }))).toBe(
      '고객사 화상 회의, 2027-01-13 01:00 ~ 02:00, 진행 중, 공유받은 일정, 김민호, 읽기 전용',
    );
    expect(accessibleName(sharedOccurrence({ owner: null }))).toContain('공유받은 일정, 읽기 전용');
  });

  it('BR17_배지 글자: 내 일정은 카테고리 첫 글자, 공유받은 일정은 소유자 이름', () => {
    expect(badgeName(occurrence())).toBe('기');
    expect(badgeName(occurrence({ category: { id: 'x', name: '운동', initial: null } }))).toBe(
      '운동',
    );
    expect(badgeName(sharedOccurrence())).toBe('김민호');
    expect(badgeName(sharedOccurrence({ owner: null }))).toBe('');
  });
});

describe('occursOn·itemsOn', () => {
  it('시각 일정은 시작일에, 종일은 시작~종료일 모두에 걸린다', () => {
    expect(occursOn(occurrence(), '2027-01-13')).toBe(true);
    expect(occursOn(occurrence(), '2027-01-14')).toBe(false);
    const allDay = allDayOccurrence();
    expect(
      ['2027-01-11', '2027-01-12', '2027-01-14', '2027-01-15'].map((d) => occursOn(allDay, d)),
    ).toEqual([false, true, true, false]);
  });

  it('날을 넘기는 일정은 두 날에 걸리고, 끝이 다음 날 00:00이면 그 날은 아니다', () => {
    const over = occurrence({
      period: {
        allDay: false,
        start: '2027-01-13T23:00:00-05:00',
        end: '2027-01-14T01:00:00-05:00',
        startDate: null,
        endDate: null,
      },
    });
    expect(occursOn(over, '2027-01-14')).toBe(true);
    const midnight = occurrence({
      period: {
        allDay: false,
        start: '2027-01-13T22:00:00-05:00',
        end: '2027-01-14T00:00:00-05:00',
        startDate: null,
        endDate: null,
      },
    });
    expect(occursOn(midnight, '2027-01-14')).toBe(false);
    expect(occursOn(midnight, '2027-01-13')).toBe(true);
  });

  it('기간 값이 없으면 어느 날에도 걸리지 않는다', () => {
    const broken = occurrence({
      period: { allDay: false, start: null, end: null, startDate: null, endDate: null },
    });
    const brokenAllDay = occurrence({
      period: { allDay: true, start: null, end: null, startDate: null, endDate: null },
    });
    expect(occursOn(broken, '2027-01-13')).toBe(false);
    expect(occursOn(brokenAllDay, '2027-01-13')).toBe(false);
  });

  it('itemsOn은 응답 순서를 유지해 그 날의 회차만 거른다', () => {
    const items = [allDayOccurrence(), sharedOccurrence(), occurrence()];
    expect(itemsOn(items, '2027-01-13').map((i) => i.title)).toEqual([
      '부산 출장',
      '고객사 화상 회의',
      '주간 1:1',
    ]);
    expect(itemsOn(items, '2027-01-12').map((i) => i.title)).toEqual(['부산 출장']);
  });
});

describe('gridDates', () => {
  it('UTC 필드로 읽는다(브라우저 시간대와 무관)', () => {
    const d = new Date(Date.UTC(2027, 0, 13, 9, 5));
    expect(utcDateString(d)).toBe('2027-01-13');
    expect(formatTimeOfDay(d)).toBe('09:05');
  });
});

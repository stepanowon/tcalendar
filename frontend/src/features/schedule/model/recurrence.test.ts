// FE-15 모델 시험: 반복 규칙(BR-28, Q-88, AC-21, AC-23), 검증 응답 → 안내(Q-112, AC-87, AC-88)
import { describe, expect, it } from 'vitest';
import type { ValidationResult } from '../api/scheduleApi';
import { detail } from '../testkit';
import { weekdayOf, withFixedWeekday, withoutFixedWeekday } from './recurrence';
import {
  emptyValues,
  formFieldOf,
  isPreviewable,
  scheduleFieldMessage,
  scheduleSchema,
  toRecurrence,
  toScheduleInput,
  valuesFromDetail,
  type ScheduleFormValues,
} from './scheduleSchema';
import { dstNotices, previewErrors } from './validationNotice';

const base = (over: Partial<ScheduleFormValues> = {}): ScheduleFormValues => ({
  ...emptyValues({ startDate: '2027-03-03' }),
  title: '헬스 PT',
  ...over,
});

describe('AC-21 시작일 요일(BR-28, Q-88)', () => {
  it('날짜의 요일을 구하고 틀린 날짜는 undefined이다', () => {
    expect(weekdayOf('2027-03-03')).toBe('WED');
    expect(weekdayOf('2027-03-07')).toBe('SUN');
    expect(weekdayOf('2028-02-29')).toBe('TUE');
    expect(weekdayOf('2027-02-29')).toBeUndefined();
    expect(weekdayOf('')).toBeUndefined();
  });

  it('고정 요일을 더해 요일 순서로 정렬하고 중복을 없앤다', () => {
    expect(withFixedWeekday(['FRI', 'WED'], '2027-03-03')).toEqual(['WED', 'FRI']);
    expect(withFixedWeekday(['MON'], '2027-03-03')).toEqual(['MON', 'WED']);
    expect(withFixedWeekday(['MON'], 'x')).toEqual(['MON']);
  });

  it('더 고른 요일에서 고정 요일을 뺀다', () => {
    expect(withoutFixedWeekday(['MON', 'WED', 'FRI'], '2027-03-03')).toEqual(['MON', 'FRI']);
    expect(withoutFixedWeekday(['MON'], 'x')).toEqual(['MON']);
  });
});

describe('폼 값 ↔ 반복 규칙', () => {
  it('반복 안 함은 null이다', () => {
    expect(toRecurrence(base())).toBeNull();
    expect(toScheduleInput(base()).recurrence).toBeNull();
  });

  it('매주는 시작일 요일을 더하고 종료일을 싣는다', () => {
    const v = base({
      recurrenceFrequency: 'WEEKLY',
      weekdays: ['FRI'],
      recurrenceEnd: 'UNTIL_DATE',
      untilDate: '2027-06-30',
    });
    expect(toRecurrence(v)).toEqual({
      frequency: 'WEEKLY',
      weekdays: ['WED', 'FRI'],
      end: { type: 'UNTIL_DATE', untilDate: '2027-06-30' },
    });
  });

  it.each(['DAILY', 'MONTHLY', 'YEARLY'] as const)(
    '%s는 요일이 비고 무기한은 종료일이 null이다',
    (f) => {
      expect(toRecurrence(base({ recurrenceFrequency: f, weekdays: ['FRI'] }))).toEqual({
        frequency: f,
        weekdays: [],
        end: { type: 'NONE', untilDate: null },
      });
    },
  );

  it('수정 모드는 기존 규칙에서 고정 요일을 뺀 값을 채운다', () => {
    const v = valuesFromDetail(
      detail({
        recurrence: {
          frequency: 'WEEKLY',
          weekdays: ['WED', 'FRI'],
          end: { type: 'UNTIL_DATE', untilDate: '2027-06-30' },
        },
        period: {
          allDay: true,
          start: null,
          end: null,
          startDate: '2027-03-03',
          endDate: '2027-03-03',
        },
      }),
    );
    expect(v).toMatchObject({
      recurrenceFrequency: 'WEEKLY',
      weekdays: ['FRI'],
      recurrenceEnd: 'UNTIL_DATE',
      untilDate: '2027-06-30',
    });
  });

  it('규칙을 직접 주면 그대로 보낸다(FE-14 호환)', () => {
    const rule = {
      frequency: 'DAILY' as const,
      weekdays: [],
      end: { type: 'NONE' as const, untilDate: null },
    };
    expect(toScheduleInput(base(), rule).recurrence).toBe(rule);
  });
});

describe('AC-23 반복 종료일 검증(BR-28, Q-70)', () => {
  const issue = (v: ScheduleFormValues) => {
    const r = scheduleSchema.safeParse(v);
    return r.success ? undefined : r.error.issues.find((i) => i.path[0] === 'untilDate')?.message;
  };
  const until = (untilDate: string, over: Partial<ScheduleFormValues> = {}) =>
    base({ recurrenceFrequency: 'DAILY', recurrenceEnd: 'UNTIL_DATE', untilDate, ...over });

  it('시작 일자보다 앞서면 안내하고 같거나 뒤면 통과한다', () => {
    expect(issue(until('2027-03-02'))).toBe('반복 종료일은 시작 일자와 같거나 뒤여야 합니다.');
    expect(issue(until('2027-03-03'))).toBeUndefined();
    expect(issue(until('2027-04-01'))).toBeUndefined();
  });
  it('비었거나 형식이 틀리면 안내한다', () => {
    expect(issue(until(''))).toBe('입력해 주세요.');
    expect(issue(until('2027-13-01'))).toBe('날짜를 YYYY-MM-DD 형식으로 입력해 주세요.');
  });
  it('무기한이거나 반복이 없으면 종료일을 보지 않는다', () => {
    expect(issue(until('2000-01-01', { recurrenceEnd: 'NONE' }))).toBeUndefined();
    expect(issue(until('2000-01-01', { recurrenceFrequency: 'NONE' }))).toBeUndefined();
  });
  it('종일이어도 검사한다', () => {
    expect(issue(until('2027-03-02', { allDay: true }))).toBeDefined();
  });
});

describe('서버 오류 문구·경로', () => {
  it('반복 종료일은 입력에 대응하고 요일·회차 겹침은 대응하지 않는다', () => {
    expect(formFieldOf('recurrence.end.untilDate')).toBe('untilDate');
    expect(formFieldOf('recurrence')).toBeUndefined();
  });
  it('회차 겹침·종료일 문구는 와이어프레임 문구, 나머지는 공용 문구이다', () => {
    expect(
      scheduleFieldMessage({ field: 'recurrence', code: 'RECURRENCE_OCCURRENCES_OVERLAP' }),
    ).toBe('반복 회차가 다음 회차와 겹칩니다. 기간을 줄이거나 반복 주기를 바꿔 주세요.');
    expect(
      scheduleFieldMessage({
        field: 'recurrence.end.untilDate',
        code: 'RECURRENCE_UNTIL_BEFORE_START',
      }),
    ).toBe('반복 종료일은 시작 일자와 같거나 뒤여야 합니다.');
    expect(
      scheduleFieldMessage({ field: 'recurrence.weekdays', code: 'RECURRENCE_WEEKDAYS_INVALID' }),
    ).toBe('반복 요일을 확인해 주세요.');
  });
});

describe('미리 검증 대상(isPreviewable)', () => {
  it('제목이 비어도 기간·반복이 올바르면 부른다', () => {
    expect(isPreviewable(base({ title: '' }))).toBe(true);
  });
  it('기간이 틀리거나 시각이 한쪽만 있으면 부르지 않는다', () => {
    expect(isPreviewable(base({ startTime: '10:00' }))).toBe(false);
    expect(isPreviewable(base({ endDate: '2027-03-02', startDate: '2027-03-03' }))).toBe(false);
    expect(isPreviewable(base({ recurrenceFrequency: 'DAILY', recurrenceEnd: 'UNTIL_DATE' }))).toBe(
      false,
    );
  });
});

const result = (over: Partial<ValidationResult> = {}): ValidationResult => ({
  valid: true,
  resolvedPeriod: {
    allDay: false,
    start: '2027-03-14T03:30:00-04:00',
    end: '2027-03-14T04:15:00-04:00',
    startDate: null,
    endDate: null,
  },
  dstAdjustments: [],
  errors: [],
  clearedCompletionCount: 0,
  ...over,
});
const NY = 'America/New_York';

describe('AC-87 일광 절약 시간 안내(Q-112, BR-61)', () => {
  it('조정이 없거나 결과가 없으면 안내가 없다', () => {
    expect(dstNotices(null, { timeZone: NY, recurring: false })).toEqual([]);
    expect(dstNotices(result(), { timeZone: NY, recurring: false })).toEqual([]);
  });

  it('없는 시각은 입력한 시각과 정해진 시각을 서버 응답 그대로 보인다', () => {
    const r = result({
      dstAdjustments: [
        {
          field: 'period.startTime',
          localDateTime: '2027-03-14T02:30',
          resolved: '2027-03-14T03:30:00-04:00',
          reason: 'NONEXISTENT_LOCAL_TIME',
        },
        {
          field: 'period.endTime',
          localDateTime: '2027-03-14T02:45',
          resolved: '2027-03-14T03:45:00-04:00',
          reason: 'NONEXISTENT_LOCAL_TIME',
        },
      ],
    });
    expect(dstNotices(r, { timeZone: NY, recurring: false })).toEqual([
      {
        kind: 'info',
        text: '시작 2027-03-14 02:30: America/New_York의 일광 절약 시간 시작으로 존재하지 않는 시각입니다. 저장되는 시각은 03:30입니다.',
      },
      {
        kind: 'info',
        text: '종료 2027-03-14 02:45: America/New_York의 일광 절약 시간 시작으로 존재하지 않는 시각입니다. 저장되는 시각은 03:45입니다.',
      },
    ]);
  });

  it('정해진 일시가 다른 날이면 날짜도 보이고, 밀린 종료는 별도 문장이다', () => {
    const r = result({
      dstAdjustments: [
        {
          field: 'period.endTime',
          localDateTime: '2027-03-14T02:30',
          resolved: '2027-03-15T03:30:00-04:00',
          reason: 'SHIFTED_WITH_START',
        },
      ],
    });
    expect(dstNotices(r, { timeZone: NY, recurring: false })[0]?.text).toBe(
      '정해진 종료 시각은 시작과 같은 폭만큼 밀려 2027-03-15 03:30입니다.',
    );
    const other = result({
      dstAdjustments: [
        {
          field: 'period.startTime',
          localDateTime: '2027-03-14T02:30',
          resolved: '2027-03-15T03:30:00-04:00',
          reason: 'NONEXISTENT_LOCAL_TIME',
        },
      ],
    });
    expect(dstNotices(other, { timeZone: NY, recurring: false })[0]?.text).toContain(
      '저장되는 시각은 2027-03-15 03:30입니다.',
    );
  });

  it('AC-88 반복은 첫 회차의 정해진 기간과 전환일 회차 규칙을 한 번에 안내한다', () => {
    const r = result({
      dstAdjustments: [
        {
          field: 'period.startTime',
          localDateTime: '2027-03-14T02:30',
          resolved: '2027-03-14T03:30:00-04:00',
          reason: 'NONEXISTENT_LOCAL_TIME',
        },
      ],
    });
    const [n, ...rest] = dstNotices(r, { timeZone: NY, recurring: true });
    expect(rest).toEqual([]);
    expect(n?.text).toContain('첫 회차의 정해진 기간은 2027-03-14 03:30 ~ 2027-03-14 04:15입니다.');
    expect(n?.text).toContain('종료도 같은 폭만큼 밀립니다');
  });

  it('반복이어도 정해진 기간이 없으면 조정별 안내로 돌아간다', () => {
    const r = result({
      resolvedPeriod: null,
      dstAdjustments: [
        {
          field: 'period.startTime',
          localDateTime: '2027-03-14T02:30',
          resolved: '2027-03-14T03:30:00-04:00',
          reason: 'NONEXISTENT_LOCAL_TIME',
        },
      ],
    });
    expect(dstNotices(r, { timeZone: NY, recurring: true })).toHaveLength(1);
    expect(dstNotices(r, { timeZone: NY, recurring: true })[0]?.text).toContain(
      '시작 2027-03-14 02:30',
    );
  });
});

describe('검증이 알린 위반 중 기간·반복(BR-28, NFR-51)', () => {
  const r = result({
    valid: false,
    errors: [
      { field: 'title', code: 'REQUIRED' },
      {
        field: 'period.endTime',
        code: 'START_AFTER_END',
        params: {
          resolvedStart: '2027-03-14T03:30:00-04:00',
          resolvedEnd: '2027-03-14T03:15:00-04:00',
        },
      },
      { field: 'recurrence', code: 'RECURRENCE_OCCURRENCES_OVERLAP' },
    ],
  });
  it('기간은 시각 입력 가까이, 반복은 반복 입력 가까이로 나누고 제목 등은 뺀다', () => {
    expect(previewErrors(r, 'period')).toEqual([
      { kind: 'error', text: '정해진 시작 03:30이 종료 03:15보다 늦어 저장할 수 없습니다.' },
    ]);
    expect(previewErrors(r, 'recurrence')).toEqual([
      {
        kind: 'error',
        text: '반복 회차가 다음 회차와 겹칩니다. 기간을 줄이거나 반복 주기를 바꿔 주세요.',
      },
    ]);
    expect(previewErrors(null, 'period')).toEqual([]);
  });
});

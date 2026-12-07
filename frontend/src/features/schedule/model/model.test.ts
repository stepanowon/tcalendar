// FE-14 모델 시험: 입력 검증(AC-18, AC-19, BR-21, BR-22), 요청 변환(BR-11), 오버레이 파라미터(Q-166)
import { describe, expect, it } from 'vitest';
import { detail } from '../testkit';
import { closeFormHref, openFormHref, parseScheduleFormTarget } from './overlayParams';
import {
  emptyValues,
  formFieldOf,
  isCalendarDate,
  isLocalTime,
  scheduleSchema,
  toScheduleInput,
  valuesFromDetail,
  type ScheduleFormValues,
} from './scheduleSchema';

const base = (over: Partial<ScheduleFormValues> = {}): ScheduleFormValues => ({
  ...emptyValues({ startDate: '2027-03-01' }),
  title: '헬스 PT',
  ...over,
});

/** 필드 → 첫 오류 문구 */
function issues(values: ScheduleFormValues): Record<string, string> {
  const r = scheduleSchema.safeParse(values);
  if (r.success) return {};
  const out: Record<string, string> = {};
  for (const i of r.error.issues) out[String(i.path[0])] ??= i.message;
  return out;
}

describe('AC-18 제목·메모 길이(BR-21, Q-85)', () => {
  it.each([
    ['제목 100자', { title: '가'.repeat(100) }, {}],
    ['제목 101자', { title: '가'.repeat(101) }, { title: '1~100자로 입력해 주세요.' }],
    ['제목 공백만', { title: '   ' }, { title: '제목을 입력해 주세요.' }],
    ['제목 앞뒤 공백 제거 후 100자', { title: ` ${'가'.repeat(100)} ` }, {}],
    ['메모 1000자', { memo: '나'.repeat(1000) }, {}],
    ['메모 1001자', { memo: '나'.repeat(1001) }, { memo: '1000자 이하로 입력해 주세요.' }],
    ['이모지는 코드 포인트 1자', { title: '😀'.repeat(100) }, {}],
  ])('%s', (_name, over, expected) => {
    expect(issues(base(over))).toEqual(expected);
  });
});

describe('AC-19 기간 입력(BR-22, NFR-51)', () => {
  it('시작 시간만 입력하면 종료 시각 입력에 안내한다', () => {
    expect(issues(base({ startTime: '10:00' }))).toEqual({
      endTime: '시작 시각과 종료 시각을 함께 입력해 주세요.',
    });
  });
  it('종료 시간만 입력하면 시작 시각 입력에 안내한다', () => {
    expect(issues(base({ endTime: '10:00' }))).toEqual({
      startTime: '시작 시각과 종료 시각을 함께 입력해 주세요.',
    });
  });
  it('종료 일자가 시작보다 앞서면 종료 일자에 안내한다', () => {
    expect(issues(base({ startDate: '2027-03-02', endDate: '2027-03-01' }))).toEqual({
      endDate: '종료가 시작보다 앞설 수 없습니다.',
    });
  });
  it('같은 날 종료 시각이 시작보다 앞서면 종료 시각에 안내한다', () => {
    expect(issues(base({ startTime: '10:00', endTime: '09:59' }))).toEqual({
      endTime: '종료가 시작보다 앞설 수 없습니다.',
    });
  });
  it('시작 = 종료(길이 0)는 허용된다', () => {
    expect(issues(base({ startTime: '10:00', endTime: '10:00' }))).toEqual({});
  });
  it('시각 없이 같은 날은 종일로 허용된다', () => {
    expect(issues(base())).toEqual({});
  });
  it('종일을 켜면 시각 입력의 잘못된 값은 보지 않는다', () => {
    expect(issues(base({ allDay: true, startTime: '99:99', endTime: '' }))).toEqual({});
  });
  it('날짜가 비었거나 달력에 없으면 안내한다', () => {
    expect(issues(base({ startDate: '', endDate: '2027-02-30' }))).toEqual({
      startDate: '입력해 주세요.',
      endDate: '날짜를 YYYY-MM-DD 형식으로 입력해 주세요.',
    });
  });
  it('시각 형식이 틀리면 안내한다(24시간제)', () => {
    expect(issues(base({ startTime: '24:00', endTime: '9:30' }))).toEqual({
      startTime: '시각을 24시간제 HH:mm 형식으로 입력해 주세요.',
      endTime: '시각을 24시간제 HH:mm 형식으로 입력해 주세요.',
    });
  });
});

describe('형식 판정', () => {
  it('달력 날짜: 윤년을 안다', () => {
    expect(isCalendarDate('2028-02-29')).toBe(true);
    expect(isCalendarDate('2027-02-29')).toBe(false);
    expect(isCalendarDate('2027-2-1')).toBe(false);
  });
  it('시각: 00:00~23:59', () => {
    expect(['00:00', '23:59'].every(isLocalTime)).toBe(true);
    expect(['24:00', '12:60', '1:00'].some(isLocalTime)).toBe(false);
  });
});

describe('BR-11 요청 변환', () => {
  it('카테고리를 고르지 않으면 categoryId를 보내지 않고 시각이 없으면 종일(null)이다', () => {
    expect(toScheduleInput(base())).toEqual({
      title: '헬스 PT',
      memo: null,
      period: { startDate: '2027-03-01', startTime: null, endDate: '2027-03-01', endTime: null },
      recurrence: null,
    });
  });
  it('제목은 공백을 제거하고 시각·카테고리·메모를 싣는다', () => {
    const input = toScheduleInput(
      base({
        title: '  헬스  ',
        categoryId: 'c1',
        startTime: '07:00',
        endTime: '08:00',
        memo: '메모',
      }),
    );
    expect(input).toMatchObject({
      categoryId: 'c1',
      title: '헬스',
      memo: '메모',
      period: { startTime: '07:00', endTime: '08:00' },
    });
  });
  it('종일을 켜면 입력해 둔 시각은 보내지 않는다', () => {
    const input = toScheduleInput(base({ allDay: true, startTime: '07:00', endTime: '08:00' }));
    expect(input.period).toMatchObject({ startTime: null, endTime: null });
  });
  it('공백뿐인 메모는 null, 기존 반복 규칙은 그대로 돌려보낸다', () => {
    const recurrence = {
      frequency: 'WEEKLY' as const,
      weekdays: ['MON' as const],
      end: { type: 'NONE' as const, untilDate: null },
    };
    const input = toScheduleInput(base({ memo: '  \n ' }), recurrence);
    expect(input.memo).toBeNull();
    expect(input.recurrence).toBe(recurrence);
  });
});

describe('수정 모드 값(FE-14)', () => {
  it('응답의 현지 일시를 적힌 그대로 일자·시각으로 나눈다', () => {
    expect(valuesFromDetail(detail())).toEqual({
      title: '헬스 PT',
      categoryId: detail().category.id,
      startDate: '2027-03-01',
      startTime: '07:00',
      endDate: '2027-03-01',
      endTime: '08:00',
      allDay: false,
      recurrenceFrequency: 'NONE',
      weekdays: [],
      recurrenceEnd: 'NONE',
      untilDate: '',
      memo: '스쿼트',
    });
  });
  it('종일 일정은 일자만 채우고 종일을 켠다', () => {
    const v = valuesFromDetail(
      detail({
        memo: null,
        period: {
          allDay: true,
          start: null,
          end: null,
          startDate: '2027-03-01',
          endDate: '2027-03-02',
        },
      }),
    );
    expect(v).toMatchObject({
      allDay: true,
      startDate: '2027-03-01',
      endDate: '2027-03-02',
      startTime: '',
      memo: '',
    });
  });
});

describe('서버 필드 경로', () => {
  it('폼 입력에 대응하고 반복 규칙 등은 없다', () => {
    expect(formFieldOf('period.endTime')).toBe('endTime');
    expect(formFieldOf('title')).toBe('title');
    expect(formFieldOf('recurrence.weekdays')).toBeUndefined();
  });
});

describe('Q-166 오버레이 검색 파라미터', () => {
  const parse = (s: string) => parseScheduleFormTarget(new URLSearchParams(s));
  const ID = '0190f3a0-2000-7000-8000-000000000001';

  it('schedule=new는 등록, 일자·시각 채움은 올바를 때만 쓴다', () => {
    expect(parse('schedule=new')).toEqual({ mode: 'create' });
    expect(parse('schedule=new&startDate=2027-03-01&startTime=07:00')).toEqual({
      mode: 'create',
      startDate: '2027-03-01',
      startTime: '07:00',
    });
    expect(parse('schedule=new&startDate=2027-02-30&startTime=07:00')).toEqual({ mode: 'create' });
    expect(parse('schedule=new&startTime=07:00')).toEqual({ mode: 'create' });
    expect(parse('schedule=new&startDate=2027-03-01&startTime=7am')).toEqual({
      mode: 'create',
      startDate: '2027-03-01',
    });
  });
  it('schedule=<id>&edit=1은 수정, edit이 없거나 id가 아니면 열지 않는다', () => {
    expect(parse(`schedule=${ID}&edit=1`)).toEqual({ mode: 'edit', id: ID });
    expect(parse(`schedule=${ID}`)).toBeNull();
    expect(parse('schedule=abc&edit=1')).toBeNull();
    expect(parse('')).toBeNull();
  });
  it('열고 닫아도 다른 파라미터는 보존한다', () => {
    expect(openFormHref('/calendar', '?view=month&schedule=x', { mode: 'create' })).toBe(
      '/calendar?view=month&schedule=new',
    );
    expect(
      openFormHref('/calendar', '', {
        mode: 'create',
        startDate: '2027-03-01',
        startTime: '07:00',
      }),
    ).toBe('/calendar?schedule=new&startDate=2027-03-01&startTime=07%3A00');
    expect(openFormHref('/schedules', 'status=DONE', { mode: 'edit', id: ID })).toBe(
      `/schedules?status=DONE&schedule=${ID}&edit=1`,
    );
    expect(closeFormHref('/calendar', `?view=month&schedule=${ID}&edit=1`)).toBe(
      '/calendar?view=month',
    );
    expect(closeFormHref('/calendar', '?schedule=new&startDate=2027-03-01')).toBe('/calendar');
  });
});

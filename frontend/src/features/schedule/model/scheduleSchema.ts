// SCR-10 입력 검증과 EP-41/EP-44 요청 변환(BR-11, BR-21, BR-22, NFR-43, NFR-51).
// 화면 검증은 서버와 같은 규칙의 앞단이며 최종 판정은 서버가 한다.
import { z } from 'zod';
import { codePointLength, formatDate, formatTime } from '@/shared/lib';
import { messageForFieldError, messages } from '@/shared/messages';
import type { Recurrence, ScheduleDetail, ScheduleInput } from '../api/scheduleApi';
import { scheduleLabels } from '../labels';
import {
  FREQUENCIES,
  RECURRENCE_END_CHOICES,
  WEEKDAYS,
  withFixedWeekday,
  withoutFixedWeekday,
} from './recurrence';

export const TITLE_MAX = 100;
export const MEMO_MAX = 1000;

export const FORM_FIELDS = [
  'title',
  'categoryId',
  'startDate',
  'startTime',
  'endDate',
  'endTime',
  'untilDate',
  'memo',
] as const;
export type ScheduleField = (typeof FORM_FIELDS)[number];

const lengthMessage = (min: number | undefined, max: number): string =>
  messageForFieldError({
    field: '',
    code: 'LENGTH_OUT_OF_RANGE',
    params: min === undefined ? { max } : { min, max },
  });

/** 'YYYY-MM-DD'가 실제 달력 날짜인지(윤년 포함) */
export function isCalendarDate(value: string): boolean {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!m) return false;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(Date.UTC(y, mo - 1, d));
  return date.getUTCFullYear() === y && date.getUTCMonth() === mo - 1 && date.getUTCDate() === d;
}

/** 24시간제 'HH:mm'(00:00~23:59) */
export const isLocalTime = (value: string): boolean => /^([01]\d|2[0-3]):[0-5]\d$/.test(value);

export const scheduleSchema = z
  .object({
    title: z
      .string()
      .trim()
      .min(1, messages.titleRequired)
      .refine((s) => codePointLength(s) <= TITLE_MAX, lengthMessage(1, TITLE_MAX)),
    categoryId: z.string().optional(),
    startDate: z.string().trim(),
    startTime: z.string().trim(),
    endDate: z.string().trim(),
    endTime: z.string().trim(),
    allDay: z.boolean(),
    /** 반복 주기. NONE이면 반복 없음(BR-28) */
    recurrenceFrequency: z.enum(FREQUENCIES),
    /** 매주일 때 시작일 요일(고정)을 뺀, 더 고른 요일. 고정 요일은 보낼 때 더한다(Q-88) */
    weekdays: z.array(z.enum(WEEKDAYS)),
    recurrenceEnd: z.enum(RECURRENCE_END_CHOICES),
    untilDate: z.string().trim(),
    memo: z
      .string()
      .refine((s) => codePointLength(s) <= MEMO_MAX, lengthMessage(undefined, MEMO_MAX)),
  })
  .superRefine((v, ctx) => {
    const add = (path: ScheduleField, message: string) =>
      ctx.addIssue({ code: 'custom', path: [path], message });

    for (const key of ['startDate', 'endDate'] as const) {
      if (v[key] === '') add(key, messages.required);
      else if (!isCalendarDate(v[key])) add(key, scheduleLabels.dateInvalid);
    }
    // 반복 종료일은 시작 일자와 같거나 뒤여야 한다(BR-28, Q-70, AC-23)
    if (v.recurrenceFrequency !== 'NONE' && v.recurrenceEnd === 'UNTIL_DATE') {
      if (v.untilDate === '') add('untilDate', messages.required);
      else if (!isCalendarDate(v.untilDate)) add('untilDate', scheduleLabels.dateInvalid);
      else if (isCalendarDate(v.startDate) && v.untilDate < v.startDate) {
        add('untilDate', scheduleLabels.untilBeforeStart);
      }
    }
    if (v.allDay) return;

    let timesValid = true;
    for (const key of ['startTime', 'endTime'] as const) {
      if (v[key] !== '' && !isLocalTime(v[key])) {
        add(key, scheduleLabels.timeInvalid);
        timesValid = false;
      }
    }
    // 시각은 둘 다 입력하거나 둘 다 비운다(BR-22, AC-19). 빠진 쪽 입력 아래에 안내한다
    if ((v.startTime === '') !== (v.endTime === '')) {
      add(
        v.startTime === '' ? 'startTime' : 'endTime',
        messageForFieldError({ field: '', code: 'TIME_PAIR_INCOMPLETE' }),
      );
      return;
    }
    if (!timesValid) return;
    // 같은 형식(YYYY-MM-DD, HH:mm)은 문자열 비교가 시간 순서다. 시작 = 종료(길이 0)는 허용된다
    if (!isCalendarDate(v.startDate) || !isCalendarDate(v.endDate)) return;
    if (v.endDate < v.startDate) add('endDate', messages.endBeforeStart);
    else if (v.endDate === v.startDate && v.startTime !== '' && v.endTime < v.startTime) {
      add('endTime', messages.endBeforeStart);
    }
  });

export type ScheduleFormValues = z.infer<typeof scheduleSchema>;

/** 새 일정의 처음 값. 일자는 회원 시간대의 오늘이나 열 때 채워 준 값이다. */
export function emptyValues(prefill: {
  startDate: string;
  startTime?: string | undefined;
}): ScheduleFormValues {
  return {
    title: '',
    categoryId: undefined,
    startDate: prefill.startDate,
    startTime: prefill.startTime ?? '',
    endDate: prefill.startDate,
    endTime: '',
    allDay: false,
    ...recurrenceValues(null, prefill.startDate),
    memo: '',
  };
}

type RecurrenceValues = Pick<
  ScheduleFormValues,
  'recurrenceFrequency' | 'weekdays' | 'recurrenceEnd' | 'untilDate'
>;

/** 반복 규칙 → 폼 값. 시작일 요일(고정)은 따로 두지 않는다 */
function recurrenceValues(recurrence: Recurrence | null, startDate: string): RecurrenceValues {
  if (!recurrence) {
    return { recurrenceFrequency: 'NONE', weekdays: [], recurrenceEnd: 'NONE', untilDate: '' };
  }
  return {
    recurrenceFrequency: recurrence.frequency,
    weekdays: withoutFixedWeekday(recurrence.weekdays, startDate),
    recurrenceEnd: recurrence.end.type,
    untilDate: recurrence.end.untilDate ?? '',
  };
}

/** 폼 값 → 반복 규칙. 매주는 시작일 요일을 더하고, 매주가 아니면 요일은 비운다(BR-28, Q-88) */
export function toRecurrence(values: ScheduleFormValues): Recurrence | null {
  if (values.recurrenceFrequency === 'NONE') return null;
  return {
    frequency: values.recurrenceFrequency,
    weekdays:
      values.recurrenceFrequency === 'WEEKLY'
        ? withFixedWeekday(values.weekdays, values.startDate)
        : [],
    end:
      values.recurrenceEnd === 'UNTIL_DATE'
        ? { type: 'UNTIL_DATE', untilDate: values.untilDate }
        : { type: 'NONE', untilDate: null },
  };
}

/** 수정 모드의 처음 값. 응답의 일시는 회원 시간대의 현지 값이라 적힌 값을 그대로 읽는다(API 2.3절). */
export function valuesFromDetail(detail: ScheduleDetail): ScheduleFormValues {
  const { period } = detail;
  const allDay = period.allDay || period.start === null || period.end === null;
  return {
    title: detail.title,
    categoryId: detail.category.id,
    startDate: allDay ? (period.startDate ?? '') : formatDate(period.start ?? ''),
    startTime: allDay ? '' : formatTime(period.start ?? ''),
    endDate: allDay ? (period.endDate ?? '') : formatDate(period.end ?? ''),
    endTime: allDay ? '' : formatTime(period.end ?? ''),
    allDay,
    ...recurrenceValues(
      detail.recurrence,
      allDay ? (period.startDate ?? '') : formatDate(period.start ?? ''),
    ),
    memo: detail.memo ?? '',
  };
}

/**
 * 폼 값 → 요청 본문. 카테고리를 고르지 않았으면 보내지 않아 서버가 '기본'에 넣는다(BR-11, AC-18).
 * 종일이거나 시각을 모두 비웠으면 두 시각 모두 null이다(BR-22).
 * 반복 규칙은 폼 값(주기·요일·종료)에서 만든다. `recurrence`를 주면 그 규칙을 그대로 보낸다(FE-14 호환).
 */
export function toScheduleInput(
  values: ScheduleFormValues,
  recurrence: Recurrence | null = null,
): ScheduleInput {
  const noTime = values.allDay || (values.startTime === '' && values.endTime === '');
  return {
    ...(values.categoryId ? { categoryId: values.categoryId } : {}),
    title: values.title.trim(),
    memo: values.memo.trim() === '' ? null : values.memo,
    period: {
      startDate: values.startDate,
      startTime: noTime ? null : values.startTime,
      endDate: values.endDate,
      endTime: noTime ? null : values.endTime,
    },
    recurrence: recurrence ?? toRecurrence(values),
  };
}

const SERVER_FIELD: Record<string, ScheduleField> = {
  title: 'title',
  memo: 'memo',
  categoryId: 'categoryId',
  'period.startDate': 'startDate',
  'period.startTime': 'startTime',
  'period.endDate': 'endDate',
  'period.endTime': 'endTime',
  'recurrence.end.untilDate': 'untilDate',
};

/** 서버 필드 오류 경로(`period.endTime` 등)에 대응하는 폼 입력. 요일·회차 겹침 등 입력 하나에 대응하지 않는 경로는 undefined. */
export function formFieldOf(serverField: string): ScheduleField | undefined {
  return SERVER_FIELD[serverField];
}

/**
 * 필드 오류 1건의 문구. 반복 종료일·회차 겹침은 와이어프레임 5.10절 ⑧·⑩의 문구를 쓰고
 * 나머지는 공용 문구(`messageForFieldError`)다.
 */
export function scheduleFieldMessage(e: Parameters<typeof messageForFieldError>[0]): string {
  if (e.code === 'RECURRENCE_UNTIL_BEFORE_START') return scheduleLabels.untilBeforeStart;
  if (e.code === 'RECURRENCE_OCCURRENCES_OVERLAP') return scheduleLabels.occurrencesOverlap;
  return messageForFieldError(e);
}

/** 미리 검증(EP-42, EP-45)을 부를 만큼 기간·반복 입력이 올바른지. 제목·메모는 보지 않는다 */
export function isPreviewable(values: ScheduleFormValues): boolean {
  return scheduleSchema.safeParse({ ...values, title: '-', memo: '' }).success;
}

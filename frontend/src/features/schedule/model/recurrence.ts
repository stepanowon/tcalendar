// SCR-10 반복 규칙 입력의 순수 규칙(BR-28, Q-88). 일광 절약 시간 계산은 하지 않는다(서버가 한다, BR-61).
import type { Recurrence } from '../api/scheduleApi';

export type Weekday = Recurrence['weekdays'][number];
export type RecurrenceFrequency = Recurrence['frequency'];

/** 입력의 주기. NONE은 반복 안 함(요청에서는 `recurrence: null`) */
export const FREQUENCIES = ['NONE', 'DAILY', 'WEEKLY', 'MONTHLY', 'YEARLY'] as const;
export type FrequencyChoice = (typeof FREQUENCIES)[number];

export const RECURRENCE_END_CHOICES = ['NONE', 'UNTIL_DATE'] as const;
export type RecurrenceEndChoice = (typeof RECURRENCE_END_CHOICES)[number];

/** 일요일부터(와이어프레임 5.10절 ⑦ 순서). `Date#getUTCDay()` 값이 곧 색인이다 */
export const WEEKDAYS = [
  'SUN',
  'MON',
  'TUE',
  'WED',
  'THU',
  'FRI',
  'SAT',
] as const satisfies readonly Weekday[];

/** 'YYYY-MM-DD' 달력 날짜의 요일. 형식이 틀리면 undefined. 시각·시간대와 무관한 달력 계산이다 */
export function weekdayOf(date: string): Weekday | undefined {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) return undefined;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const value = new Date(Date.UTC(y, mo - 1, d));
  if (value.getUTCFullYear() !== y || value.getUTCMonth() !== mo - 1 || value.getUTCDate() !== d) {
    return undefined;
  }
  return WEEKDAYS[value.getUTCDay()];
}

/** 시작일 요일을 고정으로 더해 요일 순서로 정렬한 요일 목록(중복 없음) */
export function withFixedWeekday(extra: readonly Weekday[], startDate: string): Weekday[] {
  const fixed = weekdayOf(startDate);
  const set = new Set<Weekday>(extra);
  if (fixed) set.add(fixed);
  return WEEKDAYS.filter((d) => set.has(d));
}

/** 시작일 요일(고정)을 뺀, 사용자가 더 고른 요일 */
export function withoutFixedWeekday(weekdays: readonly Weekday[], startDate: string): Weekday[] {
  const fixed = weekdayOf(startDate);
  return WEEKDAYS.filter((d) => d !== fixed && weekdays.includes(d));
}

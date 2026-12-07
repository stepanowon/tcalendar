// 검증 전용 응답(EP-42, EP-45) → 입력 가까이의 안내 문장(와이어프레임 6.4절, Q-112, Q-153).
// 정해진 시각은 서버 응답을 그대로 쓰며 클라이언트에서 일광 절약 시간을 계산하지 않는다(BR-61).
import { formatDate, formatTime } from '@/shared/lib';
import { scheduleLabels } from '../labels';
import type { ValidationResult } from '../api/scheduleApi';
import { scheduleFieldMessage } from './scheduleSchema';

export type Notice = { kind: 'info' | 'error'; text: string };

const fieldName = (field: string) =>
  field === 'period.startTime' ? scheduleLabels.dstStart : scheduleLabels.dstEnd;

/** `YYYY-MM-DDTHH:mm`(입력한 현지 일시) → `YYYY-MM-DD HH:mm` */
const dateTime = (value: string) => `${formatDate(value)} ${formatTime(value)}`;

/** 정해진 일시. 입력과 같은 날이면 시각만 보인다 */
const resolvedText = (localDateTime: string, resolved: string) =>
  formatDate(localDateTime) === formatDate(resolved) ? formatTime(resolved) : dateTime(resolved);

/**
 * 일광 절약 시간으로 정해진 시각 안내. 반복 일정은 첫 회차의 정해진 기간과 전환일 회차 규칙을 한 번에 안내하고,
 * 단일 일정은 정해진 입력(시작·종료)마다 한 줄이다. 조정이 없으면 안내가 없다.
 */
export function dstNotices(
  result: ValidationResult | null,
  options: { timeZone: string; recurring: boolean },
): Notice[] {
  if (!result || result.dstAdjustments.length === 0) return [];
  const { start, end } = result.resolvedPeriod ?? {};
  if (options.recurring && start && end) {
    return [
      {
        kind: 'info',
        text: `${scheduleLabels.dstRecurringFirst(`${dateTime(start)} ~ ${dateTime(end)}`)} ${scheduleLabels.dstRecurringShift}`,
      },
    ];
  }
  return result.dstAdjustments.map((a) => ({
    kind: 'info',
    text:
      a.reason === 'NONEXISTENT_LOCAL_TIME'
        ? scheduleLabels.dstNonexistent(
            fieldName(a.field),
            dateTime(a.localDateTime),
            options.timeZone,
            resolvedText(a.localDateTime, a.resolved),
          )
        : scheduleLabels.dstShifted(fieldName(a.field), dateTime(a.resolved)),
  }));
}

/**
 * 검증이 알린 위반 중 기간(`period.*`)·반복(`recurrence*`)에 관한 것. 제목·메모·카테고리는 화면 검증이 맡는다.
 * `scope`로 시각 입력 가까이(period)와 반복 입력 가까이(recurrence)를 나눈다.
 */
export function previewErrors(
  result: ValidationResult | null,
  scope: 'period' | 'recurrence',
): Notice[] {
  if (!result) return [];
  return result.errors
    .filter((e) => e.field === scope || e.field.startsWith(`${scope}.`))
    .map((e) => ({ kind: 'error', text: scheduleFieldMessage(e) }));
}

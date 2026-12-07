// 드래그 이동의 규칙과 글자(와이어프레임 6.6절, BR-23, BR-40, Q-87, Q-157). 달력은 UTC 고정이라
// 라이브러리가 주는 Date의 UTC 필드가 현지 값이다(변환 없음).
import { ApiError } from '@/shared/api';
import { addDays } from '@/shared/lib/date';
import { messageForError, messageForFieldError } from '@/shared/messages';
import { calendarLabels } from '../labels';
import type { RescheduleRequest } from '../api/moveApi';
import { formatTimeOfDay, utcDateString } from './gridDates';

/** 놓은 새 시작 → EP-47 본문. 종일은 `startTime`이 null이다 */
export function toRescheduleRequest(start: Date, allDay: boolean): RescheduleRequest {
  return { startDate: utcDateString(start), startTime: allDay ? null : formatTimeOfDay(start) };
}

/**
 * 이동 라벨의 기간 글자(와이어프레임 6.6절 ④): `2027-03-09 10:00 ~ 11:00`, 날을 넘기면 끝에도 날짜,
 * 종일은 날짜만(`2027-03-05` 또는 `2027-03-05 ~ 2027-03-06`). 종일의 end는 배타적이라 하루를 뺀다.
 */
export function movePeriodText(span: { start: Date; end: Date | null; allDay: boolean }): string {
  const startDate = utcDateString(span.start);
  if (span.allDay) {
    const last = span.end ? addDays(utcDateString(span.end), -1) : startDate;
    return last > startDate ? `${startDate} ~ ${last}` : startDate;
  }
  const start = `${startDate} ${formatTimeOfDay(span.start)}`;
  if (!span.end) return start;
  const endDate = utcDateString(span.end);
  const end = formatTimeOfDay(span.end);
  return `${start} ~ ${endDate === startDate ? '' : `${endDate} `}${end}`;
}

/**
 * 실패 사유(토스트 괄호 안). 문구는 API 오류 코드 표(CODE-07)를 따르고, 이동에서만 뜻이 다른 코드만 따로 정한다.
 * 검증 실패는 첫 필드 오류의 문구다(예: 정해진 시작이 종료보다 늦음, Q-140).
 */
export function moveFailureReason(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === 'SCHEDULE_NOT_MOVABLE') return calendarLabels.moveNotMovable;
    if (err.code === 'CONCURRENT_MODIFICATION') return calendarLabels.moveConflict;
    const first = err.code === 'VALIDATION_FAILED' ? err.errors[0] : undefined;
    if (first) return messageForFieldError(first);
  }
  return messageForError(err);
}

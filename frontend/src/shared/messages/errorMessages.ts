// API 설계 7.1절(최상위 코드)·7.2절(필드 코드) → 화면 문구(CODE-07). 서버 title·detail은 쓰지 않는다.
import { ApiError } from '@/shared/api';
import type { FieldErrorItem, components } from '@/shared/api';

import { currentPasswordLockedMessage, messages } from './messages';

export type ErrorCode = components['schemas']['ErrorCode'];
export type FieldErrorCode = components['schemas']['FieldErrorCode'];
export type FieldErrorParams = Record<string, unknown> | undefined;

// 7.1절. 문구는 6.7절과 7.1절 "화면 처리 방향"의 인용을 따르고, 없는 항목은 일반 오류 문구다
export const errorMessages: Record<ErrorCode, string> = {
  MALFORMED_REQUEST: messages.genericError,
  INVALID_CURSOR: messages.genericError,
  LINK_INVALID: messages.linkInvalid,
  UNAUTHENTICATED: messages.loginRequired,
  INVALID_CREDENTIALS: messages.loginFailed,
  REFRESH_TOKEN_INVALID: messages.loginRequired,
  EMAIL_VERIFICATION_REQUIRED: messages.emailVerificationRequired,
  CURRENT_PASSWORD_INCORRECT: '현재 비밀번호가 올바르지 않습니다.',
  CSRF_REJECTED: '화면을 새로고침한 뒤 다시 시도해 주세요.',
  SCHEDULE_NOT_FOUND: messages.scheduleNotFound,
  CATEGORY_NOT_FOUND: '카테고리를 찾을 수 없습니다.',
  SHARE_REQUEST_NOT_FOUND: '요청을 찾을 수 없습니다.',
  SHARE_NOT_FOUND: '공유 관계를 찾을 수 없습니다.',
  SHARE_TARGET_NOT_FOUND: messages.shareTargetNotFound,
  NOT_FOUND: messages.genericError,
  LOGIN_ID_UNAVAILABLE: messages.loginIdUnavailable,
  ALREADY_VERIFIED: messages.alreadyVerified,
  CATEGORY_NAME_DUPLICATE:
    '같은 이름의 카테고리가 이미 있습니다. 영문 대소문자는 구분하지 않습니다.',
  SHARE_REQUEST_ALREADY_PENDING: messages.shareRequestAlreadyPending,
  SHARE_REQUEST_NOT_PENDING: messages.shareRequestNotPending,
  SHARE_REQUEST_EXPIRED: messages.shareRequestExpired,
  SHARE_CATEGORY_UNAVAILABLE: messages.shareCategoryUnavailable,
  SHARE_ALREADY_REVOKED: messages.shareAlreadyRevoked,
  COMPLETION_DELETION_CONFIRMATION_REQUIRED: '삭제될 완료 기록이 달라졌습니다. 다시 확인해 주세요.',
  CONCURRENT_MODIFICATION: messages.rateLimited,
  VALIDATION_FAILED: messages.validationSummary,
  DEFAULT_CATEGORY_PROTECTED: "'기본' 카테고리는 이름을 바꾸거나 삭제할 수 없습니다.",
  SELF_SHARE_REQUEST: messages.selfShareRequest,
  SCHEDULE_NOT_MOVABLE: messages.genericError,
  COMPLETION_TARGET_MISMATCH: messages.genericError,
  LOGIN_LOCKED: messages.loginLocked,
  // retryAfterSeconds가 있으면 messageForError가 분을 채운 문구를 쓴다. 이 값은 시간을 모를 때의 대체 문구다
  CURRENT_PASSWORD_LOCKED: currentPasswordLockedMessage(15),
  EMAIL_REQUEST_LIMITED: messages.emailRequestLimited,
  RATE_LIMITED: messages.rateLimited,
  INTERNAL_ERROR: messages.genericError,
};

const num = (v: unknown): number | undefined =>
  typeof v === 'number' && Number.isFinite(v) ? v : undefined;

// RFC 3339 문자열의 현지 벽시계 시각(HH:mm)을 그대로 읽는다(변환하지 않음)
const wallClock = (v: unknown): string | undefined => {
  if (typeof v !== 'string') return undefined;
  const m = /T(\d{2}:\d{2})/.exec(v);
  return m?.[1];
};

const range = (p: FieldErrorParams): string => {
  const min = num(p?.min);
  const max = num(p?.max);
  if (min !== undefined && max !== undefined) return `${min}~${max}자로 입력해 주세요.`;
  if (max !== undefined) return `${max}자 이하로 입력해 주세요.`;
  if (min !== undefined) return `${min}자 이상으로 입력해 주세요.`;
  return '입력 길이를 확인해 주세요.';
};

// 7.2절. params로 숫자를 채우는 항목은 함수다
export const fieldErrorMessages: Record<
  FieldErrorCode,
  string | ((params: FieldErrorParams) => string)
> = {
  REQUIRED: messages.required,
  LENGTH_OUT_OF_RANGE: range,
  FORMAT_INVALID: '형식을 확인해 주세요.',
  PASSWORD_POLICY_VIOLATION: (p) => {
    const min = num(p?.minLength);
    const max = num(p?.maxLength);
    return min !== undefined && max !== undefined
      ? `비밀번호는 ${min}~${max}자로 입력해 주세요.`
      : '비밀번호 규칙을 확인해 주세요.';
  },
  PASSWORD_SAME_AS_LOGIN_ID: '비밀번호는 로그인 식별자와 같을 수 없습니다.',
  LOGIN_ID_UNAVAILABLE: messages.loginIdUnavailable,
  CATEGORY_NAME_DUPLICATE: (p) => {
    const name = typeof p?.name === 'string' ? p.name : undefined;
    const tail = '카테고리가 이미 있습니다. 영문 대소문자는 구분하지 않습니다.';
    return name ? `'${name}'와 같은 이름의 ${tail}` : `같은 이름의 ${tail}`;
  },
  TIME_ZONE_UNSUPPORTED: '지원하지 않는 시간대입니다.',
  UNKNOWN_CATEGORY: '카테고리를 다시 선택해 주세요.',
  TIME_PAIR_INCOMPLETE: '시작 시각과 종료 시각을 함께 입력해 주세요.',
  START_AFTER_END: (p) => {
    const s = wallClock(p?.resolvedStart);
    const e = wallClock(p?.resolvedEnd);
    return s && e
      ? `정해진 시작 ${s}이 종료 ${e}보다 늦어 저장할 수 없습니다.`
      : messages.endBeforeStart;
  },
  RECURRENCE_UNTIL_BEFORE_START: '반복 종료일은 시작 일자보다 빠를 수 없습니다.',
  RECURRENCE_WEEKDAYS_INVALID: '반복 요일을 확인해 주세요.',
  RECURRENCE_OCCURRENCES_OVERLAP: '반복 회차가 다음 회차와 겹칩니다. 반복 주기를 늘려 주세요.',
  ALL_DAY_CONVERSION_NOT_ALLOWED: '종일과 시각 지정은 일정 수정에서 바꿀 수 있습니다.',
  NOT_AN_OCCURRENCE: '그 날짜에 시작하는 회차가 없습니다.',
  QUERY_PERIOD_INVALID: '시작일과 종료일을 함께, 시작일이 종료일보다 늦지 않게 입력해 주세요.',
  QUERY_PERIOD_TOO_LONG: '조회 기간이 너무 깁니다.',
  SHARE_SCOPE_EMPTY: '카테고리를 1개 이상 선택하세요.',
};

const hasOwn = <T extends object>(o: T, k: string): k is Extract<keyof T, string> =>
  Object.prototype.hasOwnProperty.call(o, k);

/** 필드 오류 1건의 문구. 모르는 코드는 일반 오류 문구. */
export function messageForFieldError(e: FieldErrorItem): string {
  if (!hasOwn(fieldErrorMessages, e.code)) return messages.genericError;
  const m = fieldErrorMessages[e.code];
  return typeof m === 'function' ? m(e.params) : m;
}

/**
 * 오류 하나의 화면 문구. ApiError가 아니거나 모르는 코드면 일반 오류 문구다.
 * 서버 title·detail은 쓰지 않는다(CODE-07).
 */
export function messageForError(err: unknown): string {
  if (!(err instanceof ApiError)) return messages.genericError;
  if (err.code === 'NETWORK_ERROR') return messages.networkError;
  if (err.code === 'CURRENT_PASSWORD_LOCKED' && err.retryAfterSeconds !== undefined) {
    return currentPasswordLockedMessage(Math.max(1, Math.ceil(err.retryAfterSeconds / 60)));
  }
  return hasOwn(errorMessages, err.code) ? errorMessages[err.code] : messages.genericError;
}

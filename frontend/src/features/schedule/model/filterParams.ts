// 목록(SCR-08)·캘린더(SCR-07)의 필터를 주소 검색 파라미터로 읽고 쓰는 규칙(API 설계 2.6절, 와이어프레임 6.3절, NFR-04).
//   ?sharer=me&sharer=<회원 ID>&category=<카테고리 ID>&status=OVERDUE&from=YYYY-MM-DD&to=YYYY-MM-DD
// 여러 값은 같은 이름을 반복한다. 오버레이 파라미터(schedule, edit, occurrence, ...)·view·date·sort 같은 다른 파라미터는 그대로 보존한다(Q-303, Q-305).
import type { ProgressStatus } from '@/shared/ui';
import { isCalendarDate } from './scheduleSchema';

export const SHARER_PARAM = 'sharer';
export const CATEGORY_PARAM = 'category';
export const STATUS_PARAM = 'status';
export const FROM_PARAM = 'from';
export const TO_PARAM = 'to';
/** 조건이 바뀌면 이어 받던 커서는 더 쓸 수 없으므로 함께 지운다(API 설계 2.5절) */
const CURSOR_PARAM = 'cursor';

/** 진행 상태 열거(도메인 4.4절). 화면 순서: 시작 전, 진행 중, 완료, 기한 초과 */
export const PROGRESS_STATUSES: readonly ProgressStatus[] = [
  'NOT_STARTED',
  'IN_PROGRESS',
  'COMPLETED',
  'OVERDUE',
];

/** '나'를 가리키는 공유자 필터 값(EP-51) */
export const SHARER_ME = 'me';

export type ScheduleFilterValue = {
  /** `me` 또는 공유자 회원 ID */
  sharer: string[];
  category: string[];
  status: ProgressStatus[];
  /** 기간(목록만). 둘 다 있을 때만 쓴다(API 설계 2.6절) */
  period: { from: string; to: string } | null;
};

export const EMPTY_FILTER: ScheduleFilterValue = {
  sharer: [],
  category: [],
  status: [],
  period: null,
};

/** `meta.ignoredFilters`(EP-40, EP-50): 선택지에 없어 빼고 적용한 값 */
export type IgnoredFilters = { sharer: readonly string[]; category: readonly string[] };

type ParamsReader = { getAll(name: string): string[]; get(name: string): string | null };

const unique = <T>(values: T[]): T[] => Array.from(new Set(values));

/**
 * 검색 파라미터에서 필터를 읽는다. 중복은 하나로 합치고, 모르는 상태 값과 형식이 틀린 기간은 없는 것으로 본다.
 * `sharer`·`category` 값은 선택지에 있는지 알 수 없으므로 그대로 둔다(서버가 빼고 알려 준다, Q-216).
 */
export function parseFilters(params: ParamsReader): ScheduleFilterValue {
  const from = params.get(FROM_PARAM);
  const to = params.get(TO_PARAM);
  const period =
    from && to && isCalendarDate(from) && isCalendarDate(to) && from <= to ? { from, to } : null;
  return {
    sharer: unique(params.getAll(SHARER_PARAM).filter((v) => v !== '')),
    category: unique(params.getAll(CATEGORY_PARAM).filter((v) => v !== '')),
    status: unique(
      params
        .getAll(STATUS_PARAM)
        .filter((v): v is ProgressStatus => (PROGRESS_STATUSES as readonly string[]).includes(v)),
    ),
    period,
  };
}

/** 선택한 값의 개수 합(와이어프레임 4.4절). 기간을 걸었으면 1을 더해 "전체"로 보이지 않게 한다. 0이면 "전체"다(Q-164). */
export function filterCount(filter: ScheduleFilterValue): number {
  return (
    filter.sharer.length + filter.category.length + filter.status.length + (filter.period ? 1 : 0)
  );
}

/** 조회(EP-40, EP-50)에 보낼 쿼리. 같은 이름 반복은 배열로 준다(shared/api가 반복해 붙인다). */
export function filterQuery(filter: ScheduleFilterValue): Record<string, string[] | string> {
  return {
    ...(filter.sharer.length ? { [SHARER_PARAM]: filter.sharer } : {}),
    ...(filter.category.length ? { [CATEGORY_PARAM]: filter.category } : {}),
    ...(filter.status.length ? { [STATUS_PARAM]: filter.status } : {}),
    ...(filter.period ? { [FROM_PARAM]: filter.period.from, [TO_PARAM]: filter.period.to } : {}),
  };
}

const OWN_PARAMS = [
  SHARER_PARAM,
  CATEGORY_PARAM,
  STATUS_PARAM,
  FROM_PARAM,
  TO_PARAM,
  CURSOR_PARAM,
] as const;

/**
 * 필터를 바꾼 주소. `search`는 `?`로 시작해도 된다. 필터가 아닌 파라미터는 순서와 값을 그대로 둔다.
 * `period`를 주지 않으면 `from`·`to`는 건드리지 않는다(캘린더는 기간 입력이 없다).
 */
export function filterHref(
  pathname: string,
  search: string,
  next: Pick<ScheduleFilterValue, 'sharer' | 'category' | 'status'> & {
    period?: ScheduleFilterValue['period'];
  },
): string {
  const params = new URLSearchParams(search);
  const keepPeriod =
    next.period === undefined ? [params.get(FROM_PARAM), params.get(TO_PARAM)] : null;
  for (const k of OWN_PARAMS) params.delete(k);
  for (const v of unique(next.sharer)) params.append(SHARER_PARAM, v);
  for (const v of unique(next.category)) params.append(CATEGORY_PARAM, v);
  for (const v of unique(next.status)) params.append(STATUS_PARAM, v);
  if (next.period) {
    params.set(FROM_PARAM, next.period.from);
    params.set(TO_PARAM, next.period.to);
  } else if (keepPeriod?.[0] != null && keepPeriod[1] != null) {
    params.set(FROM_PARAM, keepPeriod[0]);
    params.set(TO_PARAM, keepPeriod[1]);
  }
  const rest = params.toString();
  return rest ? `${pathname}?${rest}` : pathname;
}

/** 모든 종류를 비운 주소(`[ 초기화 ]`). 정렬 같은 필터가 아닌 파라미터는 남는다(와이어프레임 6.3절). */
export function clearFiltersHref(pathname: string, search: string): string {
  return filterHref(pathname, search, { ...EMPTY_FILTER, period: null });
}

/**
 * `meta.ignoredFilters`에 든 값을 뺀 필터. 한 종류가 모두 빠지면 그 종류는 전체가 된다(Q-216).
 * 뺄 것이 없으면 같은 객체를 돌려준다(불필요한 주소 바꿈을 피한다).
 */
export function withoutIgnored(
  filter: ScheduleFilterValue,
  ignored: IgnoredFilters | undefined,
): ScheduleFilterValue {
  if (!ignored) return filter;
  const sharer = filter.sharer.filter((v) => !ignored.sharer.includes(v));
  const category = filter.category.filter((v) => !ignored.category.includes(v));
  if (sharer.length === filter.sharer.length && category.length === filter.category.length) {
    return filter;
  }
  return { ...filter, sharer, category };
}

// 일정 목록(SCR-08)의 정렬을 주소 검색 파라미터 `sort`로 읽고 쓰는 규칙(Q-173, Q-177, 와이어프레임 5.8절 ③).
// 정렬은 필터가 아니라서 `[필터 (n)]`·초기화에 들지 않고, 필터를 바꿔도 그대로 남는다(filterParams가 보존한다).
import type { ScheduleSort } from '../api/scheduleApi';

export const SORT_PARAM = 'sort';
export const DEFAULT_SORT: ScheduleSort = 'startAsc';
export const SCHEDULE_SORTS: readonly ScheduleSort[] = ['startAsc', 'startDesc', 'endAsc'];

/** 모르는 값은 기본 정렬로 본다(서버는 모르는 값을 422로 거부하므로 보내지 않는다) */
export function parseSort(params: { get(name: string): string | null }): ScheduleSort {
  const raw = params.get(SORT_PARAM);
  return SCHEDULE_SORTS.find((s) => s === raw) ?? DEFAULT_SORT;
}

/**
 * 정렬을 바꾼 주소. 기본 정렬은 파라미터를 지워 주소를 짧게 둔다. 이어 받던 `cursor`는 더 쓸 수 없어 함께 지우고,
 * 그 밖의 파라미터(필터, 오버레이)는 순서와 값을 그대로 둔다.
 */
export function sortHref(pathname: string, search: string, sort: ScheduleSort): string {
  const params = new URLSearchParams(search);
  params.delete('cursor');
  if (sort === DEFAULT_SORT) params.delete(SORT_PARAM);
  else params.set(SORT_PARAM, sort);
  const rest = params.toString();
  return rest ? `${pathname}?${rest}` : pathname;
}

/** 일정 쿼리 키. 등록·수정·삭제 뒤에는 `all`을 무효화한다. */
export const scheduleKeys = {
  all: ['schedules'] as const,
  /** EP-51 필터 선택지 */
  filters: () => [...scheduleKeys.all, 'filters'] as const,
  /** SCR-08 목록(EP-40). 정렬·필터가 키에 들어 바뀌면 처음부터 다시 불러오고, `all` 무효화에 함께 걸린다 */
  list: (sort: string, filter: Record<string, string[] | string>) =>
    [...scheduleKeys.all, 'list', sort, filter] as const,
  detail: (id: string) => [...scheduleKeys.all, 'detail', id] as const,
  /** SCR-09 상세(반복은 회차별). `detail(id)` 아래라 같은 일정의 무효화에 함께 걸린다 */
  view: (id: string, occurrence: string | undefined) =>
    [...scheduleKeys.all, 'detail', id, 'view', occurrence ?? 'default'] as const,
};

import { scheduleKeys } from '@/features/schedule';

/**
 * 캘린더 쿼리 키. 일정 등록·수정·삭제 뒤의 `scheduleKeys.all` 무효화에 함께 걸려 다시 조회된다(Q-90).
 * 뷰·기간·필터가 바뀌면 다른 키라 이전 일정은 보이지 않고 새로 불러온다.
 */
export const calendarKeys = {
  range: (
    from: string,
    to: string,
    filter: { sharer: readonly string[]; category: readonly string[]; status: readonly string[] },
  ) =>
    [
      ...scheduleKeys.all,
      'calendar',
      from,
      to,
      filter.sharer,
      filter.category,
      filter.status,
    ] as const,
};

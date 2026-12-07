'use client';

import { useQuery } from '@tanstack/react-query';
import { getScheduleFilters } from '../api/scheduleApi';
import { scheduleKeys } from '../api/queryKeys';

/** EP-51 공유자·카테고리 선택지. 실패해도 진행 상태는 고정이라 쓸 수 있고, `refetch`로 다시 시도한다. */
export function useScheduleFilterOptions() {
  return useQuery({
    queryKey: scheduleKeys.filters(),
    queryFn: getScheduleFilters,
    retry: false,
  });
}

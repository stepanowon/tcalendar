'use client';

import { useQuery } from '@tanstack/react-query';
import { listOccurrences } from '../api/calendarApi';
import { calendarKeys } from '../api/queryKeys';

type Filter = { sharer: string[]; category: string[]; status: string[] };

/**
 * EP-50 조회. 키가 기간·필터로 정해져 바꾸면 이전 일정을 버리고 새로 불러온다(와이어프레임 5.7절 "불러오는 중").
 * 실패해도 자동으로 다시 시도하지 않고 `[다시 시도]`가 `refetch`를 부른다.
 */
export function useCalendarOccurrences(range: { from: string; to: string }, filter: Filter) {
  return useQuery({
    queryKey: calendarKeys.range(range.from, range.to, filter),
    queryFn: () => listOccurrences({ ...range, ...filter }),
    retry: false,
  });
}

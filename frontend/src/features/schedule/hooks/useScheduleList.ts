'use client';

import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo } from 'react';
import { ApiError } from '@/shared/api';
import { listSchedules } from '../api/scheduleApi';
import { scheduleKeys } from '../api/queryKeys';
import { filterQuery } from '../model/filterParams';
import { mergePages } from '../model/listView';
import { useScheduleFilters } from './useScheduleFilters';
import { useScheduleSort } from './useScheduleSort';

/**
 * SCR-08 일정 목록(EP-40). 주소의 필터·정렬로 조회하고 `nextCursor`로 100건씩 이어 붙인다(Q-167).
 * 필터·정렬이 바뀌면 쿼리 키가 바뀌어 처음부터 다시 불러온다. 이어 받다가 400 `INVALID_CURSOR`면 처음부터 다시 불러온다.
 * 응답의 `meta.ignoredFilters`는 주소에서 지운다(Q-216).
 */
export function useScheduleList() {
  const queryClient = useQueryClient();
  const filters = useScheduleFilters();
  const { sort, setSort } = useScheduleSort();
  const filter = useMemo(() => ({ ...filterQuery(filters.value), sort }), [filters.value, sort]);
  const queryKey = scheduleKeys.list(sort, filterQuery(filters.value));

  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam }) => listSchedules(filter, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    retry: false,
  });

  const { dropIgnored } = filters;
  const ignored = query.data?.pages[0]?.meta.ignoredFilters;
  useEffect(() => {
    if (ignored) dropIgnored(ignored);
  }, [ignored, dropIgnored]);

  const loadMore = async () => {
    const result = await query.fetchNextPage();
    if (result.error instanceof ApiError && result.error.code === 'INVALID_CURSOR') {
      // 커서가 조건과 맞지 않는다: 이어 붙이지 않고 같은 조건으로 처음부터 다시 불러온다
      await queryClient.resetQueries({ queryKey });
    }
  };

  const items = useMemo(() => mergePages(query.data?.pages ?? []), [query.data]);

  return {
    sort,
    setSort,
    filters,
    items,
    /** 처음 불러오는 중(필터·정렬을 바꾼 뒤 포함) */
    isPending: query.isPending,
    /** 불러온 것이 없는 채로 실패 */
    isFailed: query.isError && !query.data,
    /** 이어 받기만 실패(불러온 목록은 유지) */
    isLoadMoreFailed: query.isError && !!query.data,
    isFetchingMore: query.isFetchingNextPage,
    hasMore: query.hasNextPage,
    loadMore,
    refetch: query.refetch,
  };
}

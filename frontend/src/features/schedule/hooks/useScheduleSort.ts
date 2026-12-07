'use client';

import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useCallback, useMemo } from 'react';
import type { ScheduleSort } from '../api/scheduleApi';
import { parseSort, sortHref } from '../model/listParams';

/**
 * 목록 정렬을 주소 `sort`로 읽고 쓴다(Q-177, NFR-04). 바꾸면 기록을 쌓지 않고 같은 자리를 바꾼다(`replace`).
 * 쓸 때는 지금 주소에서 시작해 필터·오버레이 파라미터를 보존한다.
 */
export function useScheduleSort() {
  const router = useRouter();
  const pathname = usePathname();
  const query = useSearchParams().toString();
  const sort = useMemo(() => parseSort(new URLSearchParams(query)), [query]);
  const setSort = useCallback(
    (next: ScheduleSort) => router.replace(sortHref(pathname, window.location.search, next)),
    [router, pathname],
  );
  return { sort, setSort };
}

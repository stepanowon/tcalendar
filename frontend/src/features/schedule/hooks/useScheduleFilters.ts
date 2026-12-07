'use client';

import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useCallback, useMemo } from 'react';
import {
  clearFiltersHref,
  filterCount,
  filterHref,
  parseFilters,
  withoutIgnored,
  type IgnoredFilters,
  type ScheduleFilterValue,
} from '../model/filterParams';
import type { ProgressStatus } from '@/shared/ui';

const toggle = <T>(list: readonly T[], value: T): T[] =>
  list.includes(value) ? list.filter((v) => v !== value) : [...list, value];

/**
 * 필터 상태를 주소 검색 파라미터로 읽고 쓴다(NFR-04). 바꾸면 기록을 쌓지 않고 같은 자리를 바꾼다(`replace`).
 * 쓸 때는 지금 주소(`window.location.search`)에서 시작해 오버레이·보기·정렬 파라미터를 보존한다(Q-303, Q-305).
 */
export function useScheduleFilters() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const query = params.toString();
  const value = useMemo(() => parseFilters(new URLSearchParams(query)), [query]);

  /** 쓰는 순간의 주소에서 바꾼 필터를 계산해 이동한다(같은 틱의 연속 선택도 잃지 않는다) */
  const update = useCallback(
    (change: (current: ScheduleFilterValue) => ScheduleFilterValue) => {
      const search = window.location.search;
      const current = parseFilters(new URLSearchParams(search));
      const next = change(current);
      router.replace(filterHref(pathname, search, next));
    },
    [router, pathname],
  );

  return useMemo(
    () => ({
      value,
      /** `[필터 (n)]`의 n. 0이면 전체다(Q-164) */
      count: filterCount(value),
      toggleSharer: (v: string) => update((c) => ({ ...c, sharer: toggle(c.sharer, v) })),
      toggleCategory: (id: string) => update((c) => ({ ...c, category: toggle(c.category, id) })),
      toggleStatus: (s: ProgressStatus) => update((c) => ({ ...c, status: toggle(c.status, s) })),
      /** 기간(목록만). `null`이면 기간을 푼다 */
      setPeriod: (period: ScheduleFilterValue['period']) => update((c) => ({ ...c, period })),
      /** `[ 초기화 ]`: 모든 종류를 비운다. 필터가 아닌 파라미터는 남는다 */
      reset: () => router.replace(clearFiltersHref(pathname, window.location.search)),
      /**
       * 조회 응답의 `meta.ignoredFilters`를 받아 그 값을 주소에서 지운다(Q-216).
       * 지울 것이 없으면 이동하지 않는다. FE-18·FE-19가 응답마다 부른다.
       */
      dropIgnored: (ignored: IgnoredFilters | undefined) => {
        const search = window.location.search;
        const current = parseFilters(new URLSearchParams(search));
        const next = withoutIgnored(current, ignored);
        if (next !== current) router.replace(filterHref(pathname, search, next));
      },
    }),
    [value, update, router, pathname],
  );
}

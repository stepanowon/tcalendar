'use client';

import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useCallback, useMemo } from 'react';
import {
  calendarHref,
  parseCalendarParams,
  visibleRange,
  type CalendarView,
} from '../model/period';

/**
 * 뷰와 기준 날짜를 주소 검색 파라미터로 읽고 쓴다(NFR-04, 아키텍처 6.3절). 바꾸면 같은 자리를 바꾼다(`replace`).
 * 쓸 때는 지금 주소에서 시작해 필터·오버레이 파라미터를 보존한다.
 * `today`는 회원 시간대의 오늘이며 `date`가 없을 때의 기준 날짜다.
 */
export function useCalendarParams(today: string) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const query = params.toString();
  const { view, date } = useMemo(
    () => parseCalendarParams(new URLSearchParams(query), today),
    [query, today],
  );
  const range = useMemo(() => visibleRange(view, date), [view, date]);

  const go = useCallback(
    (next: { view?: CalendarView; date?: string }) =>
      router.replace(
        calendarHref(pathname, window.location.search, {
          view: next.view ?? view,
          date: next.date ?? date,
        }),
      ),
    [router, pathname, view, date],
  );

  return { view, date, range, go };
}

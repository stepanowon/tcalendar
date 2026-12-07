'use client';

import { usePathname, useRouter } from 'next/navigation';
import { useMemo } from 'react';
import {
  closeFormHref,
  openDetailHref,
  openFormHref,
  type ScheduleDetailTarget,
} from '../model/overlayParams';

/**
 * SCR-09 상세 오버레이를 열고 닫는 이동(Q-166, Q-303). 열 때는 기록을 남기고(뒤로 가기로 닫힘),
 * 닫을 때와 회차를 옮길 때는 같은 자리를 바꾼다. 수정(SCR-10)은 폼 쪽 규칙대로 기록을 남긴다.
 */
export function useScheduleDetailNavigation() {
  const router = useRouter();
  const pathname = usePathname();
  return useMemo(
    () => ({
      open: (target: ScheduleDetailTarget) =>
        router.push(openDetailHref(pathname, window.location.search, target)),
      /** 보고 있는 회차를 바꾼다 */
      moveTo: (target: ScheduleDetailTarget) =>
        router.replace(openDetailHref(pathname, window.location.search, target)),
      /** 상세의 [수정]: SCR-10 수정 폼을 연다 */
      edit: (id: string) =>
        router.push(openFormHref(pathname, window.location.search, { mode: 'edit', id })),
      close: () => router.replace(closeFormHref(pathname, window.location.search)),
    }),
    [router, pathname],
  );
}

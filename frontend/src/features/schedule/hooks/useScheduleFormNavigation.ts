'use client';

import { usePathname, useRouter } from 'next/navigation';
import { useMemo } from 'react';
import { closeFormHref, openFormHref, type ScheduleFormTarget } from '../model/overlayParams';

/**
 * SCR-10 오버레이를 열고 닫는 이동(Q-166). 현재 검색 파라미터는 브라우저 주소에서 읽어
 * `useSearchParams`(정적 내보내기에서 Suspense 경계 필요)를 쓰지 않고도 라우트 틀에서 쓸 수 있다.
 */
export function useScheduleFormNavigation() {
  const router = useRouter();
  const pathname = usePathname();
  return useMemo(
    () => ({
      /** 등록 폼 열기. 열기는 기록을 남겨 뒤로 가기로 닫을 수 있다 */
      openCreate: (prefill?: { startDate?: string; startTime?: string }) =>
        router.push(openFormHref(pathname, window.location.search, { mode: 'create', ...prefill })),
      openEdit: (id: string) =>
        router.push(openFormHref(pathname, window.location.search, { mode: 'edit', id })),
      /** 닫기. 같은 자리를 바꿔 닫은 뒤 뒤로 가기가 폼을 다시 열지 않게 한다 */
      close: () => router.replace(closeFormHref(pathname, window.location.search)),
    }),
    [router, pathname],
  );
}

export type { ScheduleFormTarget };

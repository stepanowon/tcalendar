'use client';

import { useSyncExternalStore } from 'react';
import { breakpoints } from '@/shared/ui';

const QUERY = `(min-width: ${breakpoints.desktop}px)`;

function subscribe(onChange: () => void): () => void {
  if (typeof window === 'undefined' || !window.matchMedia) return () => undefined;
  const mql = window.matchMedia(QUERY);
  mql.addEventListener('change', onChange);
  return () => mql.removeEventListener('change', onChange);
}

const snapshot = (): boolean =>
  typeof window !== 'undefined' && !!window.matchMedia && window.matchMedia(QUERY).matches;

/**
 * 데스크톱 폭(1024px 이상, 와이어프레임 4.3절)인지. 구간이 바뀌어도 컴포넌트 트리는 그대로이고
 * 월뷰 칸의 칩 수와 날짜를 눌렀을 때의 동작만 바뀐다(NFR-04). 서버·측정 불가 환경에서는 모바일로 본다.
 */
export function useIsDesktop(): boolean {
  return useSyncExternalStore(subscribe, snapshot, () => false);
}

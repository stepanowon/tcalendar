// next/navigation 대역(주소는 jsdom 기록과 함께 바뀐다). 컴포넌트를 가져오지 않아 vi.mock 팩토리에서 안전하다
import { useSyncExternalStore } from 'react';
import { vi } from 'vitest';

export const PATHNAME = '/calendar';

const listeners = new Set<() => void>();
let search = '';
const emit = () => listeners.forEach((l) => l());

/** 주소의 검색 부분을 정한다(시험 시작 전·이동 때) */
export function setSearch(next: string) {
  search = next.replace(/^\?/, '');
  window.history.replaceState({}, '', search ? `${PATHNAME}?${search}` : PATHNAME);
  emit();
}

export const push = vi.fn((href: string) => setSearch(href.split('?')[1] ?? ''));
export const replace = vi.fn((href: string) => setSearch(href.split('?')[1] ?? ''));

const snapshot = () => search;
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};

/** `vi.mock('next/navigation', ...)`의 본문 */
export const navMock = {
  usePathname: () => PATHNAME,
  useRouter: () => ({ push, replace }),
  useSearchParams: () => new URLSearchParams(useSyncExternalStore(subscribe, snapshot, snapshot)),
};

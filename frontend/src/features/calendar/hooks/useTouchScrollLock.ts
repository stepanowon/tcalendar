'use client';

import { useEffect } from 'react';

/**
 * 터치로 끌고 있는 동안 화면 스크롤을 멈춘다(AC-30, Q-87, 와이어프레임 6.6절 ①).
 * 라이브러리도 길게 누른 뒤의 터치 이동을 막지만, 끌기 시작·끝 알림에 맞춰 문서 수준의 보호를 한 겹 더한다.
 * 길게 누르기 전의 쓸기는 막지 않는다(`active`가 아니므로 화면 스크롤).
 */
export function useTouchScrollLock(active: boolean): void {
  useEffect(() => {
    if (!active) return;
    const stop = (ev: TouchEvent) => {
      if (ev.cancelable) ev.preventDefault();
    };
    document.addEventListener('touchmove', stop, { passive: false });
    return () => document.removeEventListener('touchmove', stop);
  }, [active]);
}

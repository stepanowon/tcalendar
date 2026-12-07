// FE-20: 터치 끌기 중 화면 스크롤 멈춤(AC-30, Q-87)
import { renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useTouchScrollLock } from './useTouchScrollLock';

const touchMove = (cancelable = true) => {
  const ev = new Event('touchmove', { bubbles: true, cancelable });
  document.body.dispatchEvent(ev);
  return ev;
};

describe('useTouchScrollLock', () => {
  it('AC30_끌기 중에는 터치 이동이 화면을 스크롤하지 않는다', () => {
    renderHook(() => useTouchScrollLock(true));
    expect(touchMove().defaultPrevented).toBe(true);
  });

  it('AC30_끌기 전(길게 누르기 전의 쓸기)에는 막지 않아 화면이 스크롤된다', () => {
    renderHook(() => useTouchScrollLock(false));
    expect(touchMove().defaultPrevented).toBe(false);
  });

  it('끌기가 끝나면 다시 스크롤할 수 있다', () => {
    const { rerender } = renderHook(({ on }) => useTouchScrollLock(on), {
      initialProps: { on: true },
    });
    rerender({ on: false });
    expect(touchMove().defaultPrevented).toBe(false);
  });

  it('취소할 수 없는 이동은 건드리지 않는다', () => {
    renderHook(() => useTouchScrollLock(true));
    expect(touchMove(false).defaultPrevented).toBe(false);
  });

  it('화면에서 사라지면 막지 않는다', () => {
    const { unmount } = renderHook(() => useTouchScrollLock(true));
    unmount();
    expect(touchMove().defaultPrevented).toBe(false);
  });
});

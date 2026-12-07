// FE-19: 시계와 화면 폭 훅(Q-298 분 단위 갱신, 와이어프레임 4.3절 구간)
import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useIsDesktop } from './useIsDesktop';
import { useWallClock } from './useWallClock';

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('useWallClock', () => {
  it('Q298_회원 시간대의 지금을 주고 1분마다 다시 읽는다', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2027-01-11T13:00:30Z'));
    const { result } = renderHook(() => useWallClock('America/New_York'));
    expect(result.current).toMatchObject({ date: '2027-01-11', time: '08:00' });
    act(() => {
      vi.advanceTimersByTime(60_000);
    });
    expect(result.current.time).toBe('08:01');
  });

  it('시간대가 바뀌면 바로 다시 읽는다', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2027-01-11T20:00:00Z'));
    const { result, rerender } = renderHook(({ tz }) => useWallClock(tz), {
      initialProps: { tz: 'America/New_York' },
    });
    expect(result.current.date).toBe('2027-01-11');
    rerender({ tz: 'Asia/Seoul' });
    expect(result.current.date).toBe('2027-01-12');
  });
});

describe('useIsDesktop', () => {
  it('폭 측정이 없으면 모바일로 본다', () => {
    vi.stubGlobal('matchMedia', undefined);
    const { result } = renderHook(() => useIsDesktop());
    expect(result.current).toBe(false);
  });

  it('1024px 이상이면 데스크톱이고, 구간이 바뀌면 같은 트리에서 값만 바뀐다', () => {
    let matches = true;
    let onChange: () => void = () => {};
    vi.stubGlobal(
      'matchMedia',
      vi.fn((query: string) => ({
        get matches() {
          return matches;
        },
        media: query,
        addEventListener: (_: string, cb: () => void) => (onChange = cb),
        removeEventListener: vi.fn(),
      })),
    );
    const { result } = renderHook(() => useIsDesktop());
    expect(result.current).toBe(true);
    expect(matchMedia).toHaveBeenCalledWith('(min-width: 1024px)');
    matches = false;
    act(() => onChange());
    expect(result.current).toBe(false);
  });
});

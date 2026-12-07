// FE-04 완료조건 2: 세션 게이트(AC-11, FR-07, 아키텍처 6.2절)
import { StrictMode, type ReactNode } from 'react';
import { act, renderHook, waitFor, cleanup } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession, setSession, type Session } from '@/shared/api';
import { useSessionGate } from './useSessionGate';

afterEach(cleanup);

const session = {
  accessToken: 't',
  member: { displayName: '김민호' },
} as unknown as Session;

const wrapper = ({ children }: { children: ReactNode }) => (
  <StrictMode>
    <SessionProvider>{children}</SessionProvider>
  </StrictMode>
);

afterEach(() => clearSession());

describe('FE-04 완료조건2 (AC-11, FR-07) useSessionGate', () => {
  it('세션이 없으면 갱신을 1회(StrictMode에서도) 시도하고 실패하면 anonymous', async () => {
    const refresh = vi.fn(() => Promise.resolve(false));
    const { result } = renderHook(() => useSessionGate(refresh), { wrapper });
    expect(result.current).toBe('checking');
    await waitFor(() => expect(result.current).toBe('anonymous'));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('갱신이 세션을 저장하면 authenticated', async () => {
    const refresh = vi.fn(() => {
      setSession(session);
      return Promise.resolve(true);
    });
    const { result } = renderHook(() => useSessionGate(refresh), { wrapper });
    await waitFor(() => expect(result.current).toBe('authenticated'));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('이미 세션이 있으면 갱신을 호출하지 않는다', () => {
    setSession(session);
    const refresh = vi.fn(() => Promise.resolve(true));
    const { result } = renderHook(() => useSessionGate(refresh), { wrapper });
    expect(result.current).toBe('authenticated');
    expect(refresh).not.toHaveBeenCalled();
  });

  it('갱신이 예외를 던져도 anonymous', async () => {
    const refresh = vi.fn(() => Promise.reject(new Error('x')));
    const { result } = renderHook(() => useSessionGate(refresh), { wrapper });
    await waitFor(() => expect(result.current).toBe('anonymous'));
  });

  it('갱신 함수가 없으면 시도 없이 anonymous', async () => {
    const { result } = renderHook(() => useSessionGate(), { wrapper });
    await waitFor(() => expect(result.current).toBe('anonymous'));
  });

  it('로그인 중 세션이 사라지면 authenticated가 아니다', () => {
    setSession(session);
    const { result } = renderHook(() => useSessionGate(vi.fn(() => Promise.resolve(false))), {
      wrapper,
    });
    expect(result.current).toBe('authenticated');
    act(() => clearSession());
    expect(['checking', 'anonymous']).toContain(result.current);
  });
});

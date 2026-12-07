// 루트 진입(/): 로그인 상태면 캘린더, 아니면 안내 없는 로그인 화면으로 보낸다(와이어프레임 2.1절 SCR-07 "로그인 후 기본 화면").
import { render, waitFor, cleanup } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession, setSession, type Session } from '@/shared/api';
import { RootRedirect } from './RootRedirect';

afterEach(cleanup);

const replace = vi.fn();
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace }),
  usePathname: () => '/',
  useSearchParams: () => new URLSearchParams(),
}));

const refreshSession = vi.hoisted(() => vi.fn<() => Promise<boolean>>());
vi.mock('@/shared/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/shared/api')>()),
  refreshSession,
}));

const session = { accessToken: 't', member: { displayName: '김민호' } } as unknown as Session;

beforeEach(() => {
  replace.mockReset();
  refreshSession.mockReset();
  clearSession();
});

function renderRoot() {
  return render(
    <SessionProvider>
      <RootRedirect />
    </SessionProvider>,
  );
}

describe('루트 진입', () => {
  it('세션이 있으면 갱신 없이 캘린더로 간다', async () => {
    setSession(session);
    renderRoot();
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/calendar'));
    expect(refreshSession).not.toHaveBeenCalled();
  });

  it('갱신에 성공하면 캘린더로 간다', async () => {
    refreshSession.mockImplementation(() => {
      setSession(session);
      return Promise.resolve(true);
    });
    renderRoot();
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/calendar'));
  });

  it('로그인 상태가 아니면 안내 없이 로그인 화면으로 간다', async () => {
    refreshSession.mockResolvedValue(false);
    renderRoot();
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/login'));
    expect(replace).not.toHaveBeenCalledWith(expect.stringContaining('done='));
  });
});

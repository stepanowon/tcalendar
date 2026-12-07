// FE-04 완료조건 2 (AC-11, FR-07): 로그인 없이 보호 화면을 열면 갱신 1회 후 /login
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, cleanup } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession, setSession, type Session } from '@/shared/api';
import MemberLayout from './layout';

afterEach(cleanup);

const replace = vi.fn();
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace }),
  usePathname: () => '/calendar',
  useSearchParams: () => new URLSearchParams(),
}));

const refreshSession = vi.hoisted(() => vi.fn<() => Promise<boolean>>());
vi.mock('@/shared/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/shared/api')>()),
  refreshSession,
}));

const session = {
  accessToken: 't',
  member: { displayName: '김민호' },
} as unknown as Session;

function renderLayout() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <SessionProvider>
        <MemberLayout>
          <p>캘린더 본문</p>
        </MemberLayout>
      </SessionProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  replace.mockClear();
  refreshSession.mockReset();
  clearSession();
});
afterEach(() => clearSession());

describe('FE-04 완료조건2 (AC-11, FR-07) (member) 레이아웃', () => {
  it('세션이 없고 갱신이 실패하면 /login으로 replace를 1회 호출하고 본문을 그리지 않는다', async () => {
    refreshSession.mockResolvedValue(false);
    renderLayout();
    expect(screen.getByRole('status')).toHaveTextContent('불러오는 중');
    await waitFor(() =>
      expect(replace).toHaveBeenCalledWith('/login?next=%2Fcalendar&done=required'),
    );
    expect(replace).toHaveBeenCalledTimes(1);
    expect(refreshSession).toHaveBeenCalledTimes(1);
    expect(screen.queryByText('캘린더 본문')).not.toBeInTheDocument();
  });

  it('갱신이 성공하면 틀과 자식을 그리고 replace는 없다', async () => {
    refreshSession.mockImplementation(() => {
      setSession(session);
      return Promise.resolve(true);
    });
    renderLayout();
    expect(await screen.findByText('캘린더 본문')).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: '주 탐색' })).toBeInTheDocument();
    expect(screen.getAllByText('김민호').length).toBeGreaterThan(0);
    expect(replace).not.toHaveBeenCalled();
    expect(refreshSession).toHaveBeenCalledTimes(1);
  });

  it('이미 세션이 있으면 갱신을 호출하지 않고 바로 그린다', () => {
    setSession(session);
    renderLayout();
    expect(screen.getByText('캘린더 본문')).toBeInTheDocument();
    expect(refreshSession).not.toHaveBeenCalled();
    expect(replace).not.toHaveBeenCalled();
  });
});

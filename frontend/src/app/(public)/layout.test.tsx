// FE-04 (public) 레이아웃: 로그인 상태면 /calendar (Q-172, 와이어프레임 3.1절)
import { render, screen, cleanup } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession, setSession, type Session } from '@/shared/api';
import PublicLayout from './layout';

afterEach(cleanup);

const replace = vi.fn();
let pathname: string | null = '/login';
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace }),
  usePathname: () => pathname,
}));

const session = {
  accessToken: 't',
  member: { displayName: '김민호' },
} as unknown as Session;

function renderLayout() {
  return render(
    <SessionProvider>
      <PublicLayout>
        <p>로그인 폼</p>
      </PublicLayout>
    </SessionProvider>,
  );
}

beforeEach(() => {
  replace.mockClear();
  pathname = '/login';
  clearSession();
});
afterEach(() => clearSession());

describe('FE-07 (public) 레이아웃 next 복귀 (Q-172)', () => {
  it.each([
    ['?next=%2Fcategories', '/categories'],
    ['?next=https%3A%2F%2Fevil.example', '/calendar'],
    ['?next=%2F%2Fevil.example', '/calendar'],
  ])('세션이 생기면 %s는 %s로 replace한다', (search, target) => {
    window.history.replaceState(null, '', `/login${search}`);
    setSession(session);
    renderLayout();
    expect(replace).toHaveBeenCalledWith(target);
    window.history.replaceState(null, '', '/');
  });
});

describe('FE-04 (public) 레이아웃 (Q-172)', () => {
  it('세션이 없으면 단순 틀로 자식을 그리고 이동하지 않는다', () => {
    renderLayout();
    expect(screen.getByText('로그인 폼')).toBeInTheDocument();
    expect(screen.getByText('TCalendar')).toBeInTheDocument();
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
  });

  it.each(['/login', '/signup', '/forgot-password', '/resend-verification', '/login/'])(
    '세션이 있고 %s이면 /calendar로 replace 1회, 자식은 그리지 않는다',
    (path) => {
      pathname = path;
      setSession(session);
      renderLayout();
      expect(replace).toHaveBeenCalledTimes(1);
      expect(replace).toHaveBeenCalledWith('/calendar');
      expect(screen.queryByText('로그인 폼')).not.toBeInTheDocument();
      expect(screen.getByRole('status')).toBeInTheDocument();
    },
  );

  it.each(['/verify-email', '/verify-email-change', '/reset-password', '/reset-password/'])(
    '메일 링크 화면 %s은 세션이 있어도 이동하지 않는다',
    (path) => {
      pathname = path;
      setSession(session);
      renderLayout();
      expect(replace).not.toHaveBeenCalled();
      expect(screen.getByText('로그인 폼')).toBeInTheDocument();
    },
  );

  it('경로를 알 수 없고 세션이 있으면 /calendar로 보낸다', () => {
    pathname = null;
    setSession(session);
    renderLayout();
    expect(replace).toHaveBeenCalledWith('/calendar');
  });
});

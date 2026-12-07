'use client';

import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import type { ReactNode } from 'react';
import {
  createScheduleHref,
  isCurrent,
  navItems,
  shareBadgeLabel,
  shellLabels,
  type NavItem,
} from './nav';
import { UserMenu } from './UserMenu';

export type MemberShellProps = {
  /** 본문(화면마다 다름, ⑧) */
  children: ReactNode;
  /** 사용자 메뉴의 표시 이름(④) */
  memberName: string;
  /** 안내 띠 ⑤⑥ 자리. 위쪽 받은 요청 띠, 아래 시간대 띠 순으로 넘긴다(내용은 FE-11, FE-24) */
  banners?: ReactNode;
  /** 토스트 ⑨ 자리. 영역 자체는 항상 있어 화면 낭독기가 변화를 알린다 */
  toasts?: ReactNode;
  /** 받은 대기 요청 수. 1 이상이면 "공유" 항목에 숫자 배지를 붙인다(Q-151) */
  pendingShareCount?: number;
  /** `[+ 일정]` 클릭(SCR-10 열기, FR-20). 없으면 지금 화면 위에 등록 오버레이를 연다(검색 파라미터, Q-166) */
  onCreateSchedule?: () => void;
  /** 사용자 메뉴의 로그아웃 */
  onLogout?: () => void;
};

function ShareBadge({ count }: { count: number }) {
  if (count < 1) return null;
  return (
    <>
      <span
        aria-hidden="true"
        className="tabular inline-flex h-[1.125rem] min-w-[1.125rem] items-center justify-center rounded-full bg-accent px-1 text-xs leading-none font-bold text-text-inverse"
      >
        {count > 99 ? '99+' : count}
      </span>
      <span className="sr-only">{shareBadgeLabel(count)}</span>
    </>
  );
}

function TopNavLink({ item, current, count }: { item: NavItem; current: boolean; count: number }) {
  return (
    <Link
      href={item.href}
      aria-current={current ? 'page' : undefined}
      className={`inline-flex min-h-(--size-touch) items-center gap-1 border-b-2 px-3 text-sm lg:min-h-(--size-topbar) ${
        current
          ? 'border-accent font-bold text-text-primary'
          : 'border-transparent font-medium text-text-secondary hover:bg-bg-subtle'
      }`}
    >
      {item.label}
      {item.badge === 'share' ? <ShareBadge count={count} /> : null}
    </Link>
  );
}

function TabBarLink({ item, current, count }: { item: NavItem; current: boolean; count: number }) {
  return (
    <Link
      href={item.href}
      aria-current={current ? 'page' : undefined}
      className={`flex min-h-(--size-tabbar) min-w-0 flex-col items-center justify-center gap-0.5 border-t-2 px-1 text-xs ${
        current
          ? 'border-accent font-bold text-text-primary'
          : 'border-transparent font-medium text-text-secondary'
      }`}
    >
      <span className="inline-flex items-center gap-1">
        {item.label}
        {item.badge === 'share' ? <ShareBadge count={count} /> : null}
      </span>
    </Link>
  );
}

/**
 * 로그인 후 화면(SCR-07~SCR-17)의 공통 틀(와이어프레임 4.1절).
 * 1024px 이상은 상단 바 탐색, 그 미만은 하단 탭 바(Q-161). 둘 다 DOM에 있고 CSS(`lg:`)로 전환하므로
 * 화면 폭이 바뀌어도 본문을 다시 마운트하지 않는다(NFR-04). DOM 순서가 탭 순서다: 상단 바, 안내 띠, 본문(필터 포함).
 */
export function MemberShell({
  children,
  memberName,
  banners,
  toasts,
  pendingShareCount = 0,
  onCreateSchedule,
  onLogout,
}: MemberShellProps) {
  const pathname = usePathname();
  const router = useRouter();
  const createSchedule =
    onCreateSchedule ?? (() => router.push(createScheduleHref(pathname, window.location.search)));

  return (
    <div className="flex min-h-dvh flex-col bg-bg-page">
      <header className="sticky top-0 z-20 h-(--size-topbar) border-b border-border-subtle bg-bg-surface">
        <div className="flex h-full items-center gap-2 px-4 md:px-6 lg:gap-4">
          <Link
            href="/calendar"
            className="inline-flex min-h-(--size-touch) items-center text-lg font-bold text-text-primary"
          >
            {shellLabels.brand}
          </Link>
          <nav aria-label={shellLabels.topNav} className="hidden lg:block">
            <ul className="flex items-center">
              {navItems.map((item) => (
                <li key={item.href}>
                  <TopNavLink
                    item={item}
                    current={isCurrent(pathname, item.href)}
                    count={pendingShareCount}
                  />
                </li>
              ))}
            </ul>
          </nav>
          <div className="ml-auto flex items-center gap-2">
            <button
              type="button"
              aria-label={shellLabels.createSchedule}
              onClick={createSchedule}
              className="inline-flex h-(--size-control-md) min-w-(--size-touch) items-center justify-center gap-1 rounded-md border border-accent bg-accent px-3 text-control font-medium text-text-inverse hover:border-accent-hover hover:bg-accent-hover active:border-accent-active active:bg-accent-active"
            >
              <span aria-hidden="true">+</span>
              <span aria-hidden="true">{shellLabels.createScheduleVisible}</span>
            </button>
            <div className="hidden lg:block">
              <UserMenu memberName={memberName} onLogout={onLogout} />
            </div>
          </div>
        </div>
      </header>

      <div>{banners}</div>

      <main
        id="main"
        aria-label={shellLabels.mainRegion}
        className="min-w-0 flex-1 px-4 pt-4 pb-[calc(var(--size-tabbar)+env(safe-area-inset-bottom)+1rem)] md:px-6 md:pt-6 lg:pb-6"
      >
        {children}
      </main>

      <div
        role="status"
        aria-live="polite"
        className="pointer-events-none fixed inset-x-0 bottom-[calc(var(--size-tabbar)+env(safe-area-inset-bottom)+0.5rem)] z-60 flex flex-col items-center gap-2 px-4 lg:bottom-6 [&>*]:pointer-events-auto"
      >
        {toasts}
      </div>

      <nav
        aria-label={shellLabels.tabBar}
        className="fixed inset-x-0 bottom-0 z-20 border-t border-border-subtle bg-bg-surface pb-[env(safe-area-inset-bottom)] lg:hidden"
      >
        <ul className="grid grid-cols-5">
          {navItems.map((item) => (
            <li key={item.href} className="min-w-0">
              <TabBarLink
                item={item}
                current={isCurrent(pathname, item.href)}
                count={pendingShareCount}
              />
            </li>
          ))}
        </ul>
      </nav>
    </div>
  );
}

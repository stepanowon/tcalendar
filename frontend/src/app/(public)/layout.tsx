'use client';

import { usePathname, useRouter } from 'next/navigation';
import { useEffect, type ReactNode } from 'react';
import { safeNextPath } from '@/features/auth';
import { useSession } from '@/shared/api';
import { LoadingScreen, PublicShell } from '@/shared/ui';

// 메일 링크 화면(SCR-04, SCR-06)은 로그인 상태와 관계없이 연다(와이어프레임 3.1절)
const LINK_SCREENS = ['/verify-email', '/verify-email-change', '/reset-password'];

function isLinkScreen(pathname: string | null): boolean {
  if (!pathname) return false;
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname;
  return LINK_SCREENS.includes(path);
}

/** 로그인 전 화면의 단순 틀. 이미 로그인한 회원이 SCR-01~03, SCR-05에 오면 SCR-07로 보낸다(Q-172). */
export default function PublicLayout({ children }: { children: ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const session = useSession();
  const redirect = session !== null && !isLinkScreen(pathname);

  useEffect(() => {
    if (redirect) {
      // 로그인 직후에는 원래 가려던 화면(next)으로 보낸다(Q-172)
      const next = safeNextPath(new URLSearchParams(window.location.search).get('next'));
      router.replace(next ?? '/calendar');
    }
  }, [redirect, router]);

  if (redirect) return <LoadingScreen />;
  return <PublicShell>{children}</PublicShell>;
}

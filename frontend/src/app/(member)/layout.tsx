'use client';

import { usePathname, useRouter } from 'next/navigation';
import { Suspense, useEffect, type ReactNode } from 'react';
import { loginPath } from '@/features/auth';
import { MemberFrame, isLoggingOut } from '@/features/member';
import { ScheduleDetailOverlay, ScheduleFormOverlay } from '@/features/schedule';
import { ReceivedRequestsBanner, useShareBadgeCount } from '@/features/sharing';
import { refreshSession, useSession } from '@/shared/api';
import { LoadingScreen, useSessionGate } from '@/shared/ui';

/** 탐색 "공유" 배지와 안내 띠 ⑤를 받은 대기 요청 수(EP-64)로 연결한 공통 틀(FE-24) */
function SharingAwareFrame({ memberName, children }: { memberName: string; children: ReactNode }) {
  const pendingShareCount = useShareBadgeCount();
  return (
    <MemberFrame
      memberName={memberName}
      pendingShareCount={pendingShareCount}
      leadingBanners={<ReceivedRequestsBanner count={pendingShareCount} />}
    >
      {children}
    </MemberFrame>
  );
}

/**
 * 로그인 후 화면의 틀과 인증 확인(아키텍처 6.2절, FR-07, AC-11).
 * 메모리에 세션이 없으면 갱신을 1회 시도하고, 실패하면 로그인 화면으로 보낸다.
 */
export default function MemberLayout({ children }: { children: ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const session = useSession();
  const status = useSessionGate(refreshSession);

  useEffect(() => {
    // 원래 가려던 화면(쿼리 포함)을 next로 싣고 "로그인이 필요합니다."를 보이게 한다(Q-172, AC-11)
    // 로그아웃으로 세션이 비워진 경우는 로그아웃 쪽이 /login으로 보낸다(AC-06)
    if (status === 'anonymous' && !isLoggingOut()) {
      const next = `${pathname}${window.location.search}`;
      router.replace(loginPath({ next, done: 'required' }));
    }
  }, [status, router, pathname]);

  if (status !== 'authenticated' || !session) return <LoadingScreen />;
  return (
    <SharingAwareFrame memberName={session.member.displayName}>
      {children}
      {/* SCR-09 상세·SCR-10 등록·수정은 검색 파라미터로 지금 화면 위에 열린다(Q-166) */}
      <Suspense fallback={null}>
        <ScheduleDetailOverlay />
        <ScheduleFormOverlay />
      </Suspense>
    </SharingAwareFrame>
  );
}

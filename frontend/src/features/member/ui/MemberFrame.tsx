'use client';

import type { ReactNode } from 'react';
import { MemberShell, ToastList, ToastProvider } from '@/shared/ui';
import { useLogout } from '../hooks/useLogout';
import { TimeZoneBanner } from './TimeZoneBanner';

type FrameProps = {
  memberName: string;
  children: ReactNode;
  /** 시간대 띠 ⑥ 위에 쌓을 안내 띠(받은 요청 ⑤, FE-24). member는 sharing을 가져오지 않아 라우트가 넘긴다 */
  leadingBanners?: ReactNode;
  /** 탐색 "공유" 배지의 받은 대기 요청 수(Q-151) */
  pendingShareCount?: number;
};

function Frame({ memberName, children, leadingBanners, pendingShareCount }: FrameProps) {
  const { logout } = useLogout();
  return (
    <MemberShell
      memberName={memberName}
      pendingShareCount={pendingShareCount}
      banners={
        <>
          {leadingBanners}
          <TimeZoneBanner />
        </>
      }
      toasts={<ToastList />}
      onLogout={() => void logout()}
    >
      {children}
    </MemberShell>
  );
}

/** 로그인 후 화면의 공통 틀에 토스트, 시간대 안내 띠 ⑥, 사용자 메뉴 로그아웃을 연결한다. */
export function MemberFrame(props: FrameProps) {
  return (
    <ToastProvider>
      <Frame {...props} />
    </ToastProvider>
  );
}

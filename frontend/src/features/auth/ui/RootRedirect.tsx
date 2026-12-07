'use client';

import { useRouter } from 'next/navigation';
import { useEffect } from 'react';
import { loginPath } from '../model/safeNext';
import { refreshSession } from '@/shared/api';
import { LoadingScreen, useSessionGate } from '@/shared/ui';

/** 캘린더(SCR-07)는 로그인 후 기본 화면이다(와이어프레임 2.1절). */
const HOME_PATH = '/calendar';

/**
 * 루트(`/`) 진입. 세션 갱신을 1회 시도해 로그인 상태면 캘린더로, 아니면 로그인 화면으로 보낸다.
 * 처음 들어온 사람에게 "로그인이 필요합니다." 안내를 붙이지 않으려고 보호 화면을 거치지 않는다.
 * 정적 내보내기라 서버 리다이렉트 대신 클라이언트에서 이동한다(ADR-02, OPS-02).
 */
export function RootRedirect() {
  const router = useRouter();
  const status = useSessionGate(refreshSession);

  useEffect(() => {
    if (status === 'authenticated') router.replace(HOME_PATH);
    else if (status === 'anonymous') router.replace(loginPath());
  }, [status, router]);

  return <LoadingScreen />;
}

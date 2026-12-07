'use client';

import { useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'next/navigation';
import { useCallback, useRef, useState } from 'react';
import { clearSession } from '@/shared/api';
import { logoutRequest } from '../api/memberApi';
import { beginLogout } from '../model/logoutState';

/**
 * 로그아웃(FR-03, AC-06): EP-03 호출 → 메모리 세션 비우기 → /login으로 replace.
 * EP-03이 실패해도 세션은 비운다(이 기기에서는 더 쓰지 못하게). 서버 쿠키 폐기 여부와 무관하게 화면은 로그아웃된다.
 */
export function useLogout(): { logout: () => Promise<void>; pending: boolean } {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState(false);
  const running = useRef(false);

  const logout = useCallback(async () => {
    if (running.current) return;
    running.current = true;
    setPending(true);
    beginLogout();
    try {
      await logoutRequest();
    } catch {
      // 실패해도 이 기기의 세션은 비운다
    }
    clearSession();
    queryClient.clear();
    router.replace('/login');
  }, [queryClient, router]);

  return { logout, pending };
}

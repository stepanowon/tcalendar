'use client';

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'next/navigation';
import { clearSession, setSession } from '@/shared/api';
import {
  changePassword,
  requestEmailChange,
  withdraw,
  type ChangePasswordRequest,
  type EmailChangeRequest,
  type TokenResponse,
  type WithdrawalRequest,
} from '../api/memberApi';
import { beginLogout } from '../model/logoutState';
import { memberKeys } from './useMember';

/** 탈퇴 뒤 로그인 화면(결과 안내 `done=withdrawn`, SCR-01 ⑧). features/auth의 loginPath와 같은 모양이다 */
export const WITHDRAWN_LOGIN_PATH = '/login?done=withdrawn';

/** EP-22. 성공하면 응답의 새 Access Token으로 메모리 세션을 바꾼다(이 기기는 로그인 유지, Q-79) */
export function useChangePassword() {
  const queryClient = useQueryClient();
  return useMutation<TokenResponse, unknown, ChangePasswordRequest>({
    mutationFn: changePassword,
    onSuccess: (res) => {
      setSession({ accessToken: res.accessToken, member: res.member });
      queryClient.setQueryData(memberKeys.me, res.member);
    },
  });
}

/** EP-23. 응답이 항상 같으므로 캐시를 바꾸지 않는다(이메일은 링크를 열 때까지 그대로, BR-54) */
export function useRequestEmailChange() {
  return useMutation<void, unknown, EmailChangeRequest>({ mutationFn: requestEmailChange });
}

/** EP-24. 성공하면 세션과 조회 캐시를 비우고 `/login`(탈퇴 완료 안내)으로 replace한다 */
export function useWithdraw() {
  const router = useRouter();
  const queryClient = useQueryClient();
  return useMutation<void, unknown, WithdrawalRequest>({
    mutationFn: withdraw,
    onSuccess: () => {
      beginLogout(); // 세션이 비워질 때 "로그인이 필요합니다" 이동을 막는다
      clearSession();
      queryClient.clear();
      router.replace(WITHDRAWN_LOGIN_PATH);
    },
  });
}

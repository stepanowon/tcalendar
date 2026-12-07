'use client';

import { useCallback, useState } from 'react';
import { ApiError, apiClient } from '@/shared/api';

export type PasswordResetRequestState = 'idle' | 'done' | 'network-error';

/**
 * EP-14 호출(UC-24, FR-09). 어떤 입력이든 같은 결과다(BR-52, AC-74).
 * 서버가 무엇을 돌려주든(요청 제한 429, 검증 422, 서버 오류 포함) 네트워크 실패만 아니면 같은 안내가 된다.
 */
export function useRequestPasswordReset() {
  const [pending, setPending] = useState(false);
  const [state, setState] = useState<PasswordResetRequestState>('idle');

  const request = useCallback(
    async (loginIdOrEmail: string): Promise<PasswordResetRequestState> => {
      setPending(true);
      setState('idle');
      let next: PasswordResetRequestState = 'done';
      try {
        await apiClient.request<void>('POST', '/password-resets', { body: { loginIdOrEmail } });
      } catch (err) {
        if (err instanceof ApiError && err.code === 'NETWORK_ERROR') next = 'network-error';
      }
      setState(next);
      setPending(false);
      return next;
    },
    [],
  );

  return { request, pending, state };
}

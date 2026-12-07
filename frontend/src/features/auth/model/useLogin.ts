'use client';

import { useRouter } from 'next/navigation';
import { useCallback, useState } from 'react';
import { ApiError, apiClient, setSession, type components } from '@/shared/api';
import { messageForError } from '@/shared/messages';
import { setPendingVerification } from './pendingVerification';
import { safeNextPath } from './safeNext';
import type { LoginValues } from './loginSchema';

type TokenResponse = components['schemas']['TokenResponse'];

/** 인증 대기 가입의 SCR-03 경로(와이어프레임 3.1절, FE-08). */
export const VERIFICATION_NOTICE_PATH = '/resend-verification';
/** 로그인 성공 뒤 기본 이동 화면(Q-172). */
export const DEFAULT_AFTER_LOGIN = '/calendar';

export type LoginOutcome = 'success' | 'verification' | 'failure';

/** EP-01 호출과 이동(UC-02, FR-02). 실패 문구는 코드와 무관하게 `messageForError`의 고정 문구만 쓴다. */
export function useLogin(next: string | null | undefined) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const login = useCallback(
    async (values: LoginValues): Promise<LoginOutcome> => {
      setPending(true);
      setError(null);
      try {
        const data = await apiClient.request<TokenResponse>('POST', '/auth/sessions', {
          body: { loginId: values.loginId, password: values.password },
        });
        setSession({ accessToken: data.accessToken, member: data.member });
        router.replace(safeNextPath(next) ?? DEFAULT_AFTER_LOGIN);
        return 'success';
      } catch (err) {
        if (err instanceof ApiError && err.code === 'EMAIL_VERIFICATION_REQUIRED') {
          const email = err.extensions.email;
          const loginId = err.extensions.loginId;
          setPendingVerification({
            loginId: typeof loginId === 'string' ? loginId : values.loginId,
            email: typeof email === 'string' ? email : '',
          });
          router.push(VERIFICATION_NOTICE_PATH);
          return 'verification';
        }
        setError(messageForError(err));
        setPending(false);
        return 'failure';
      }
    },
    [router, next],
  );

  return { login, pending, error };
}

'use client';

import { useCallback, useState } from 'react';
import { ApiError, apiClient, type components } from '@/shared/api';
import { messageForError, messages } from '@/shared/messages';
import { getPendingVerification, setPendingVerification } from './pendingVerification';
import type { LoginValues } from './loginSchema';

type ResendAccepted = components['schemas']['ResendSignupVerificationAccepted'];

export type ResendResult =
  | { kind: 'idle' }
  | { kind: 'sent' }
  | { kind: 'already-verified'; message: string }
  | { kind: 'error'; message: string };

/** EP-11 호출(UC-21, FR-08). 본인 확인 실패는 비밀번호 아래, 나머지는 결과 안내 자리에 둔다. */
export function useResendVerification(onSent: (email: string) => void) {
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ResendResult>({ kind: 'idle' });
  const [passwordError, setPasswordError] = useState<string | null>(null);

  const resend = useCallback(
    async (values: LoginValues): Promise<void> => {
      setPending(true);
      setResult({ kind: 'idle' });
      setPasswordError(null);
      try {
        const data = await apiClient.request<ResendAccepted>(
          'POST',
          '/signups/verification-emails',
          {
            body: { loginId: values.loginId, password: values.password },
          },
        );
        const source = getPendingVerification()?.source;
        setPendingVerification({
          loginId: values.loginId,
          email: data.email,
          ...(source ? { source } : {}),
        });
        onSent(data.email);
        setResult({ kind: 'sent' });
      } catch (err) {
        if (err instanceof ApiError && err.code === 'INVALID_CREDENTIALS') {
          setPasswordError(messages.loginFailed);
        } else if (err instanceof ApiError && err.code === 'ALREADY_VERIFIED') {
          setResult({ kind: 'already-verified', message: messages.alreadyVerified });
        } else {
          // EMAIL_REQUEST_LIMITED는 "잠시 뒤 다시 시도해 주세요."(6.7절). 남은 시간은 문서에 없어 보이지 않는다
          setResult({ kind: 'error', message: messageForError(err) });
        }
      } finally {
        setPending(false);
      }
    },
    [onSent],
  );

  return { resend, pending, result, passwordError };
}

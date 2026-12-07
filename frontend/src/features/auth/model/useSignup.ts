'use client';

import { useRouter } from 'next/navigation';
import { useCallback, useState } from 'react';
import { ApiError, apiClient, type components } from '@/shared/api';
import { messageForError, messageForFieldError, messages } from '@/shared/messages';
import { setPendingVerification } from './pendingVerification';
import type { SignupValues } from './signupSchema';

type SignupAccepted = components['schemas']['SignupAccepted'];

export const SIGNUP_FIELDS = ['loginId', 'email', 'password', 'displayName'] as const;
export type SignupField = (typeof SIGNUP_FIELDS)[number];
export type SignupFieldErrors = Partial<Record<SignupField, string>>;

/** 브라우저 IANA 시간대. 얻지 못하면 빈 문자열(서버가 UTC로 정한다, BR-04, Q-69). */
export function detectTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
  } catch {
    return '';
  }
}

const isField = (f: string): f is SignupField => (SIGNUP_FIELDS as readonly string[]).includes(f);

/** EP-10 호출과 SCR-03 이동(UC-01, FR-01). 서버가 거부한 입력은 필드별 문구로 돌려준다. */
export function useSignup() {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<SignupFieldErrors>({});

  const signup = useCallback(
    async (values: SignupValues): Promise<boolean> => {
      setPending(true);
      setFormError(null);
      setFieldErrors({});
      const timeZone = detectTimeZone();
      try {
        const data = await apiClient.request<SignupAccepted>('POST', '/signups', {
          body: { ...values, ...(timeZone ? { timeZone } : {}) },
        });
        setPendingVerification({
          loginId: data.loginId || values.loginId,
          email: data.email,
          source: 'signup',
        });
        router.push('/resend-verification');
        return true;
      } catch (err) {
        if (err instanceof ApiError && err.code === 'LOGIN_ID_UNAVAILABLE') {
          setFieldErrors({ loginId: messages.loginIdUnavailable });
        } else if (err instanceof ApiError && err.code === 'VALIDATION_FAILED') {
          const mapped: SignupFieldErrors = {};
          for (const e of err.errors) {
            if (isField(e.field) && !mapped[e.field]) mapped[e.field] = messageForFieldError(e);
          }
          if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
          else setFormError(messageForError(err));
        } else if (err instanceof ApiError && err.code === 'NETWORK_ERROR') {
          setFormError(messages.signupNetworkError);
        } else {
          setFormError(messageForError(err));
        }
        setPending(false);
        return false;
      }
    },
    [router],
  );

  return { signup, pending, formError, fieldErrors };
}

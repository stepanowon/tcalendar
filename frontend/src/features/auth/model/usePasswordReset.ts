'use client';

import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError, apiClient } from '@/shared/api';
import { messageForError, messageForFieldError } from '@/shared/messages';
import { loginPath } from './safeNext';
import { takeLinkTokenFromHash } from './resetLinkToken';

/** 열 때 링크 확인(EP-15) 결과. `error`는 링크 문제가 아닌 확인 실패(네트워크, 요청 제한 등). */
export type ResetLinkStatus = 'checking' | 'valid' | 'invalid' | 'error';

const isLinkInvalid = (err: unknown) => err instanceof ApiError && err.code === 'LINK_INVALID';

/**
 * SCR-06의 링크 확인(EP-15, 소모하지 않음)과 제출(EP-16)(UC-24, FR-09).
 * 링크 값은 이 훅의 메모리(ref)에만 있고, 읽자마자 주소에서 지운다.
 */
export function usePasswordReset() {
  const router = useRouter();
  const tokenRef = useRef<string | null>(null);
  const [status, setStatus] = useState<ResetLinkStatus>('checking');
  const [checkError, setCheckError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [fieldError, setFieldError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    // StrictMode의 이중 실행에서도 값이 사라지지 않도록 처음 한 번만 읽는다
    tokenRef.current ??= takeLinkTokenFromHash();
    const token = tokenRef.current;
    if (!token) {
      setStatus('invalid');
      return;
    }
    let cancelled = false;
    setStatus('checking');
    setCheckError(null);
    apiClient
      .request<void>('POST', '/password-resets/token-checks', { body: { token } })
      .then(() => {
        if (!cancelled) setStatus('valid');
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        if (isLinkInvalid(err)) {
          setStatus('invalid');
        } else {
          setCheckError(messageForError(err));
          setStatus('error');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  /** 링크 확인을 다시 시도한다(링크 문제가 아닌 확인 실패일 때). */
  const recheck = useCallback(() => setAttempt((n) => n + 1), []);

  const submit = useCallback(
    async (newPassword: string): Promise<boolean> => {
      const token = tokenRef.current;
      if (!token) {
        setStatus('invalid');
        return false;
      }
      setPending(true);
      setFieldError(null);
      setFormError(null);
      try {
        await apiClient.request<void>('POST', '/password-resets/completions', {
          body: { token, newPassword },
        });
        tokenRef.current = null;
        router.replace(loginPath({ done: 'reset' }));
        return true;
      } catch (err) {
        if (isLinkInvalid(err)) {
          // 제출 시점 판정이 최종이다(BR-53). 링크 값은 버린다
          tokenRef.current = null;
          setStatus('invalid');
        } else if (err instanceof ApiError && err.code === 'VALIDATION_FAILED') {
          const item = err.errors.find((e) => e.field === 'newPassword') ?? err.errors[0];
          if (item) setFieldError(messageForFieldError(item));
          else setFormError(messageForError(err));
        } else {
          setFormError(messageForError(err));
        }
        setPending(false);
        return false;
      }
    },
    [router],
  );

  return { status, checkError, recheck, submit, pending, fieldError, formError };
}

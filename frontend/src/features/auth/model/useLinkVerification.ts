'use client';

import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError, apiClient } from '@/shared/api';
import { messageForError } from '@/shared/messages';
import { loginPath } from './safeNext';
import { takeLinkTokenFromHash } from './resetLinkToken';

/** 메일 링크의 용도. 화면 주소가 구별한다(Q-163). */
export type VerificationKind = 'signup' | 'email-change';

/**
 * 링크 확인 결과. `success`는 이메일 변경 성공(상태 A')이고, 가입 인증 성공은 곧바로 로그인 화면으로 보낸다(Q-114).
 * `error`는 링크 문제가 아닌 확인 실패(네트워크, 요청 제한 등).
 */
export type LinkVerificationStatus = 'checking' | 'success' | 'invalid' | 'error';

const endpoints: Record<VerificationKind, string> = {
  signup: '/signups/verifications', // EP-12
  'email-change': '/email-changes/verifications', // EP-13
};

/**
 * SCR-04의 링크 확인(EP-12, EP-13)(UC-21, UC-23, FR-08).
 * 링크 값은 읽자마자 주소에서 지우고 이 훅의 메모리(ref)에만 둔다(Q-207, NFR-28).
 * 같은 값으로 두 번 호출하지 않는다: StrictMode의 이중 effect도 요청 하나를 공유한다.
 */
export function useLinkVerification(kind: VerificationKind) {
  const router = useRouter();
  const tokenRef = useRef<string | null>(null);
  const requestRef = useRef<Promise<void> | null>(null);
  const [status, setStatus] = useState<LinkVerificationStatus>('checking');
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    tokenRef.current ??= takeLinkTokenFromHash();
    const token = tokenRef.current;
    if (!token) {
      setStatus('invalid');
      return;
    }
    requestRef.current ??= apiClient.request<void>('POST', endpoints[kind], { body: { token } });
    let cancelled = false;
    setStatus('checking');
    setError(null);
    requestRef.current
      .then(() => {
        // 링크는 한 번만 쓸 수 있다. 값은 바로 버린다
        tokenRef.current = null;
        if (cancelled) return;
        if (kind === 'signup') {
          router.replace(loginPath({ done: 'verified' }));
        } else {
          setStatus('success');
        }
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        if (err instanceof ApiError && err.code === 'LINK_INVALID') {
          tokenRef.current = null;
          setStatus('invalid');
        } else {
          setError(messageForError(err));
          setStatus('error');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [kind, router, attempt]);

  /** 링크 문제가 아닌 확인 실패일 때 같은 링크로 다시 확인한다. */
  const retry = useCallback(() => {
    requestRef.current = null;
    setAttempt((n) => n + 1);
  }, []);

  return { status, error, retry };
}

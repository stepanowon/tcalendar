'use client';

import { useEffect, useRef, useState } from 'react';
import { getSession, useSession } from '@/shared/api';

/** 세션 확인 상태. checking = 갱신 시도 중, anonymous = 세션 없음. */
export type SessionGateStatus = 'checking' | 'authenticated' | 'anonymous';

/** 토큰 갱신 함수. 성공해 세션을 저장했으면 true. */
export type SessionRefresher = () => Promise<boolean>;

/**
 * (member) 레이아웃용 세션 게이트(아키텍처 6.2절, FR-07).
 * 메모리에 세션이 없으면 갱신을 1회 시도하고, 실패하면 anonymous를 돌려준다.
 * 갱신 함수가 없으면(shared/api가 아직 공개하지 않음) 시도 없이 anonymous가 된다.
 */
export function useSessionGate(refresh?: SessionRefresher): SessionGateStatus {
  const session = useSession();
  const [attempt, setAttempt] = useState<'pending' | 'done'>('pending');
  const started = useRef<Promise<boolean> | null>(null);

  useEffect(() => {
    // 이미 세션이 있으면 갱신하지 않는다(상태는 session으로 판정)
    if (getSession()) return;
    // StrictMode의 이중 실행에도 갱신은 1회
    started.current ??= refresh ? refresh().catch(() => false) : Promise.resolve(false);
    let cancelled = false;
    void started.current.then(() => {
      if (!cancelled) setAttempt('done');
    });
    return () => {
      cancelled = true;
    };
  }, [refresh]);

  if (session) return 'authenticated';
  return attempt === 'pending' ? 'checking' : 'anonymous';
}

'use client';

import { createContext, useContext, useSyncExternalStore, type ReactNode } from 'react';
import { getSession, subscribe, type Session } from './session';

const SessionContext = createContext<Session | null>(null);

const getServerSnapshot = (): Session | null => null;

/** 메모리 세션 저장소를 React Context로 제공한다. 세션이 바뀌면 구독자가 다시 그려진다. */
export function SessionProvider({ children }: { children: ReactNode }) {
  const session = useSyncExternalStore(subscribe, getSession, getServerSnapshot);
  return <SessionContext.Provider value={session}>{children}</SessionContext.Provider>;
}

/** 현재 세션(Access Token·회원 정보). 없으면 null. */
export function useSession(): Session | null {
  return useContext(SessionContext);
}

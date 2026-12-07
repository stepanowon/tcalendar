// 메모리 전용 세션 저장소(NFR-24, OPS-03). 브라우저 저장소를 쓰지 않는다.
import type { components } from './generated/schema';

export type SessionMember = components['schemas']['Member'];
export type Session = { accessToken: string; member: SessionMember };

type Listener = () => void;

let current: Session | null = null;
const listeners = new Set<Listener>();

export function getSession(): Session | null {
  return current;
}

export function getAccessToken(): string | undefined {
  return current?.accessToken;
}

export function setSession(session: Session): void {
  current = session;
  listeners.forEach((l) => l());
}

export function clearSession(): void {
  if (current === null) return;
  current = null;
  listeners.forEach((l) => l());
}

export function subscribe(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

// 시간대 불일치 안내 띠 ⑥의 닫기 기억(와이어프레임 4.1절): 메모리에만 두고, 세션이 비워지면(로그아웃·만료) 잊는다.
// 그래서 닫아도 다음 로그인에 다시 보인다. 브라우저 저장소는 쓰지 않는다.
import { getSession, subscribe as subscribeSession } from '@/shared/api';

let dismissed = false;
const listeners = new Set<() => void>();

function emit(): void {
  listeners.forEach((l) => l());
}

export function dismissTimeZoneNotice(): void {
  if (dismissed) return;
  dismissed = true;
  emit();
}

export function isTimeZoneNoticeDismissed(): boolean {
  return dismissed;
}

export function subscribeTimeZoneNotice(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

subscribeSession(() => {
  if (!getSession() && dismissed) {
    dismissed = false;
    emit();
  }
});

/** 브라우저(Intl)의 시간대 이름. 얻지 못하면 undefined */
export function browserTimeZone(): string | undefined {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || undefined;
  } catch {
    return undefined;
  }
}

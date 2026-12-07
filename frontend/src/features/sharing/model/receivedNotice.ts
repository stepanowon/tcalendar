// 받은 요청 안내 띠 ⑤의 닫기 기억(와이어프레임 4.1절, Q-151): 닫은 순간의 건수를 메모리에만 둔다.
// 건수가 그보다 늘면 다시 보이고, 세션이 비워지면(로그아웃·만료) 잊는다. 브라우저 저장소는 쓰지 않는다.
import { getSession, subscribe as subscribeSession } from '@/shared/api';

let dismissedAt: number | null = null;
const listeners = new Set<() => void>();

function emit(): void {
  listeners.forEach((l) => l());
}

/** 지금 건수에서 안내 띠를 닫았다고 기억한다 */
export function dismissReceivedNotice(count: number): void {
  if (dismissedAt === count) return;
  dismissedAt = count;
  emit();
}

/** 닫았던 순간의 건수(닫지 않았으면 null). `useSyncExternalStore`의 스냅샷 */
export function receivedNoticeDismissedAt(): number | null {
  return dismissedAt;
}

export function subscribeReceivedNotice(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * 새로 읽은 건수를 반영한다. 건수가 닫았을 때보다 줄었다면(요청을 처리함) 기준을 낮춰,
 * 이후 새 요청으로 건수가 다시 늘 때 띠가 보이게 한다.
 */
export function observeReceivedCount(count: number): void {
  if (dismissedAt !== null && count < dismissedAt) {
    dismissedAt = count;
    emit();
  }
}

/** 띠를 보일지: 대기 요청이 있고, 닫은 적이 없거나 닫은 뒤 건수가 늘었을 때 */
export function isReceivedNoticeVisible(count: number, dismissed: number | null): boolean {
  return count >= 1 && (dismissed === null || count > dismissed);
}

subscribeSession(() => {
  if (!getSession() && dismissedAt !== null) {
    dismissedAt = null;
    emit();
  }
});

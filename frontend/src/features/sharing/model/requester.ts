import { messages } from '@/shared/messages';

/** 요청자 표시 이름. 탈퇴한 회원이거나 이름이 없으면 '탈퇴한 회원'(Q-231) */
export function requesterName(m: { displayName: string | null; withdrawn: boolean }): string {
  return m.withdrawn || !m.displayName ? messages.withdrawnSender : m.displayName;
}

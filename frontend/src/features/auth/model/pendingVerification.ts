// SCR-01 → SCR-03 사이에 입력 이메일을 넘기는 메모리 상태(Q-115). 이메일을 주소에 싣지 않고 브라우저 저장소에도 두지 않는다(NFR-24).

/** source: 가입 직후이면 'signup'(제목 "인증 메일을 보냈습니다"), 없으면 로그인 시도("이메일 인증이 필요합니다"). */
export type PendingVerification = { loginId: string; email: string; source?: 'signup' };

let pending: PendingVerification | null = null;

/** 인증이 필요한 가입의 식별자와 입력 이메일을 기억한다. */
export function setPendingVerification(value: PendingVerification): void {
  pending = value;
}

/** SCR-03이 읽는다. 새로고침하면 사라진다. */
export function getPendingVerification(): PendingVerification | null {
  return pending;
}

export function clearPendingVerification(): void {
  pending = null;
}

/** 공유 쿼리 키. 요청을 만들거나 취소한 뒤에는 `sent`를, 공유를 취소·해제한 뒤에는 `shares`를 무효화한다. */
export const sharingKeys = {
  all: ['sharing'] as const,
  sent: () => [...sharingKeys.all, 'sent'] as const,
  /** 받은 요청 목록과 건수 키의 공통 앞부분. 승인·거절 뒤 이것을 무효화하면 둘 다 다시 불러온다 */
  received: () => [...sharingKeys.all, 'received'] as const,
  receivedList: () => [...sharingKeys.received(), 'list'] as const,
  receivedCount: () => [...sharingKeys.received(), 'count'] as const,
  shares: () => [...sharingKeys.all, 'shares'] as const,
};

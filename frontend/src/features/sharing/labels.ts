// SCR-12~SCR-15 화면 문구(와이어프레임 5.12절, 5.14절). 고정 문구와 오류 문구는 shared/messages가 맡는다.
import type { RevokeReason, ShareRequestStatus } from './api/sharingApi';

export const sharingLabels = {
  heading: '공유',
  tabsLabel: '공유 하위 탭',
  tabReceived: '받은 요청',
  tabReceivedShort: '받은',
  tabSent: '보낸 요청',
  tabSentShort: '보낸 요청',
  tabShares: '공유 관계',
  tabSharesShort: '관계',
} as const;

/** 받은 요청 안내 띠 ⑤(와이어프레임 4.1절). 건수 앞뒤 문장은 데스크톱 문구를 모바일에도 쓴다([결정] 후보) */
export const receivedBannerLabels = {
  confirm: '확인',
} as const;

export function receivedBannerMessage(count: number): string {
  return `받은 공유 요청 ${count}건이 기다립니다.`;
}

export const requestFormLabels = {
  heading: '공유 요청 보내기',
  loginId: '상대의 로그인 식별자',
  loginIdHint: '로그인 식별자를 정확히 입력해야 찾을 수 있습니다.',
  find: '찾기',
  finding: '찾는 중',
  foundPrefix: '찾은 사용자:',
  message: '요청 메시지',
  cancel: '취소',
  send: '요청 보내기',
  sending: '보내는 중',
} as const;

export const sentLabels = {
  newRequest: '+ 공유 요청',
  emptyGuide: "'+ 공유 요청'으로 일정을 공유받고 싶은 사람에게 요청해 보세요.",
  loadFailed: '요청을 불러오지 못했습니다.',
  loadMore: '더 보기',
  loadingMore: '불러오는 중',
  listLabel: '보낸 요청',
  requestedAt: '요청 시각',
  expiresAt: '만료',
  cancel: '요청 취소',
  canceling: '취소 중',
  canceled: '요청을 취소했습니다.',
} as const;

/** SCR-13 받은 요청 화면 문구(와이어프레임 5.13절). 문서에 없는 토스트·버튼 글자는 [결정] 후보다 */
export const receivedLabels = {
  loadFailed: '요청을 불러오지 못했습니다.',
  loadMoreFailed: '요청을 더 불러오지 못했습니다.',
  loadMore: '더 보기',
  loadingMore: '불러오는 중',
  retry: '다시 시도',
  listLabel: '받은 요청',
  expiresAt: '만료',
  expiresSoon: '곧 만료',
  requestedAt: '요청 시각',
  currentScope: '현재 공유 범위:',
  noScope: '없음',
  reject: '거절',
  rejecting: '거절 중',
  approve: '승인',
  categoriesLegend: '공유할 카테고리',
  categoriesLoadFailed: '카테고리를 불러오지 못했습니다.',
  cancel: '취소',
  confirm: '승인하기',
  confirming: '승인 중',
} as const;

/** ① 대기 건수 헤더 */
export function receivedCountHeader(count: number): string {
  return `받은 요청 ${count}건이 응답을 기다립니다`;
}

/** ⑧ 제목 옆 안내(승인하면 읽기 전용으로 공유된다) */
export function approveHeading(name: string): string {
  return `${receivedLabels.categoriesLegend} (${name} 님에게 읽기 전용으로 공유됩니다)`;
}

/** 승인 대화상자 제목 */
export function approveTitle(name: string): string {
  return `${name} 님의 공유 요청 승인`;
}

/** 이름 목록을 `'출장', '교육'` 꼴로 쓴다 */
export function quoteNames(names: string[]): string {
  return names.map((n) => `'${n}'`).join(', ');
}

/** ⑨ 승인 영향 안내. ACTIVE 관계가 있으면 교체(합쳐지지 않음), 없으면 읽기 전용 안내 */
export function approveNotice(name: string, currentScope: string[]): string {
  if (currentScope.length > 0) {
    return `현재 범위는 ${quoteNames(currentScope)}입니다. 승인하면 선택한 카테고리로 교체됩니다(합쳐지지 않습니다).`;
  }
  return `승인하면 선택한 카테고리의 일정을 ${name} 님이 읽기 전용으로 봅니다.`;
}

/** ⑪ 승인 성공 토스트 */
export function approvedMessage(name: string, scope: string[]): string {
  return `${name} 님에게 ${quoteNames(scope)} 카테고리를 공유합니다.`;
}

/** 거절 성공 토스트 */
export function rejectedMessage(name: string): string {
  return `${name} 님의 요청을 거절했습니다.`;
}

/** 승인·거절 버튼의 읽기 이름(표시 글자를 포함한다) */
export function receivedActionLabel(action: string, name: string): string {
  return `${name} ${action}`;
}

/** 상태는 색에 기대지 않고 글자로 쓴다(5.14절 ③) */
export const statusLabels: Record<ShareRequestStatus, string> = {
  PENDING: '대기 중',
  APPROVED: '승인됨',
  REJECTED: '거절됨',
  CANCELED: '취소됨',
  EXPIRED: '만료됨',
};

/** 요청 보내기 성공 토스트(5.12절 ⑧). 만료 시각은 요청자 시간대의 `YYYY-MM-DD HH:mm` */
export function requestSentMessage(expiresAt: string): string {
  return `공유 요청을 보냈습니다. 만료 시각 ${expiresAt}`;
}

/** 요청 취소 버튼의 읽기 이름(표시 글자 "요청 취소"를 포함한다) */
export function cancelLabel(name: string): string {
  return `${name} ${sentLabels.cancel}`;
}

/** SCR-15 공유 관계 화면 문구(와이어프레임 5.15절, 6.7절) */
export const sharesLabels = {
  loadFailed: '공유 관계를 불러오지 못했습니다.',
  allEmptyAction: '공유 요청 보내기',
  receivingHeading: '공유받는 중',
  givingHeading: '내가 공유 중',
  revokedHeading: '철회된 관계 기록',
  scope: '범위:',
  givingNotice: '범위를 바꾸려면 상대의 새 요청을 승인하세요.',
  release: '공유 해제',
  releasing: '해제 중',
  released: '공유를 해제했습니다.',
  cancelShare: '공유 취소',
  cancelingShare: '취소 중',
  shareCanceled: '공유를 취소했습니다.',
  revoked: '철회됨',
  revokedAt: '철회 시각',
  reasonPrefix: '종료 사유:',
  irreversible: '이 작업은 되돌릴 수 없습니다.',
} as const;

/** 종료 사유 글자(5.15절 ⑤) */
export const revokeReasonLabels: Record<RevokeReason, string> = {
  SHARER_CANCELED: '공유자 취소',
  REQUESTER_RELEASED: '요청자 해제',
  SCOPE_EMPTIED: '범위 소멸',
  MEMBER_WITHDRAWN: '회원 탈퇴',
};

/** 공유 해제 대화상자 제목(6.7절) */
export function releaseTitle(name: string): string {
  return `${name} 님의 공유받기를 그만둘까요?`;
}

/** 공유 취소 대화상자 제목(6.7절) */
export function cancelShareTitle(name: string): string {
  return `${name} 님과의 공유를 취소할까요?`;
}

/** 해제·취소 버튼의 읽기 이름(표시 글자를 포함한다) */
export function shareActionLabel(action: string, name: string): string {
  return `${name} ${action}`;
}

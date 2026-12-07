'use client';

import { useRedirectToDefaultSharingTab } from '../hooks/useReceivedNotice';

/**
 * `/sharing` 진입점(Q-168). 받은 대기 요청이 있으면 "받은 요청", 없으면 "공유 관계" 탭으로 바꿔 보낸다.
 * 건수를 읽는 동안은 비워 둔다(곧 이동하며 어느 탭의 내용도 먼저 보이지 않게 한다).
 */
export function SharingEntry() {
  useRedirectToDefaultSharingTab();
  return null;
}

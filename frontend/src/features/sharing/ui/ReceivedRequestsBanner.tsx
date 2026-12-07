'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useSyncExternalStore } from 'react';
import { InlineMessage } from '@/shared/ui';
import { receivedBannerLabels, receivedBannerMessage } from '../labels';
import {
  dismissReceivedNotice,
  isReceivedNoticeVisible,
  receivedNoticeDismissedAt,
  subscribeReceivedNotice,
} from '../model/receivedNotice';

/** 안내 띠 ⑤가 붙는 화면: SCR-07 캘린더, SCR-08 목록(와이어프레임 4.1절) */
const NOTICE_PATHS = ['/calendar', '/schedules'];

function onNoticeScreen(pathname: string | null): boolean {
  if (!pathname) return false;
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname;
  return NOTICE_PATHS.includes(path);
}

/**
 * 받은 요청 안내 띠 ⑤(와이어프레임 4.1절, FR-52, Q-116, Q-151).
 * 대기 요청이 1건 이상이면 캘린더·목록 상단에 보이고 "확인"은 SCR-13으로 간다.
 * 닫으면 이 로그인 세션 동안 숨기고, 건수가 늘면 다시 보인다. `count`는 `useShareBadgeCount`(조회 실패 시 0).
 */
export function ReceivedRequestsBanner({ count }: { count: number }) {
  const pathname = usePathname();
  const dismissedAt = useSyncExternalStore(
    subscribeReceivedNotice,
    receivedNoticeDismissedAt,
    () => null,
  );
  if (!onNoticeScreen(pathname) || !isReceivedNoticeVisible(count, dismissedAt)) return null;

  return (
    <InlineMessage
      kind="info"
      onDismiss={() => dismissReceivedNotice(count)}
      action={
        <Link
          href="/sharing/received"
          className="inline-flex h-(--size-control-md) shrink-0 items-center rounded-md px-2 text-sm font-medium text-text-link hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          {receivedBannerLabels.confirm}
        </Link>
      }
    >
      {receivedBannerMessage(count)}
    </InlineMessage>
  );
}

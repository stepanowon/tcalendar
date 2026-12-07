'use client';

import Link from 'next/link';
import { useSyncExternalStore } from 'react';
import { useSession } from '@/shared/api';
import { InlineMessage } from '@/shared/ui';
import { memberLabels, timeZoneMismatchMessage } from '../labels';
import {
  browserTimeZone,
  dismissTimeZoneNotice,
  isTimeZoneNoticeDismissed,
  subscribeTimeZoneNotice,
} from '../model/timeZoneNotice';

/**
 * 시간대 불일치 안내 띠 ⑥(와이어프레임 4.1절, FR-28, Q-84).
 * 세션의 회원 시간대와 브라우저 시간대 이름이 다르면 보인다. 시간대를 자동으로 바꾸지 않고 "회원 정보"로만 안내한다.
 * 닫으면 이 로그인 동안 숨기고 다음 로그인에 다시 보인다. 시간대가 같아지면 사라진다.
 */
export function TimeZoneBanner() {
  const session = useSession();
  const dismissed = useSyncExternalStore(
    subscribeTimeZoneNotice,
    isTimeZoneNoticeDismissed,
    () => false,
  );
  const browser = browserTimeZone();
  if (!session || !browser || dismissed || browser === session.member.timeZone) return null;

  return (
    <InlineMessage
      kind="info"
      onDismiss={dismissTimeZoneNotice}
      action={
        <Link
          href="/account"
          className="inline-flex h-(--size-control-md) shrink-0 items-center rounded-md px-2 text-sm font-medium text-text-link hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          {memberLabels.bannerLink}
        </Link>
      }
    >
      {timeZoneMismatchMessage(browser)}
    </InlineMessage>
  );
}

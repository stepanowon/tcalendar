'use client';

import { usePathname, useRouter } from 'next/navigation';
import { useEffect, useRef } from 'react';
import { useQuery } from '@tanstack/react-query';
import { countReceivedShareRequests } from '../api/sharingApi';
import { sharingKeys } from '../api/queryKeys';
import { useReceivedCount } from './useSharing';
import { observeReceivedCount } from '../model/receivedNotice';

export type DefaultSharingTab = 'received' | 'shares';

/**
 * 탐색 "공유" 배지와 안내 띠 ⑤가 쓰는 받은 대기 요청 수(EP-64).
 * 화면 진입·뷰 전환(경로 변경) 때 다시 읽고 실시간으로 밀지 않는다(Q-151).
 * 조회 중이거나 실패하면 0이라 배지와 띠를 조용히 숨긴다.
 */
export function useShareBadgeCount(): number {
  const pathname = usePathname();
  const { data, isSuccess, refetch } = useReceivedCount();
  const first = useRef(true);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    void refetch();
  }, [pathname, refetch]);

  const count = isSuccess ? data.pendingCount : 0;
  useEffect(() => {
    if (isSuccess) observeReceivedCount(count);
  }, [isSuccess, count]);
  return count;
}

/**
 * 공유 메뉴의 기본 탭(Q-168): 받은 대기 요청이 있으면 "받은 요청", 없거나 건수를 못 읽으면 "공유 관계".
 * 들어올 때마다 건수를 새로 읽고, 읽는 동안은 undefined다.
 */
export function useDefaultSharingTab(): DefaultSharingTab | undefined {
  const { data, isFetching, isError } = useQuery({
    queryKey: sharingKeys.receivedCount(),
    queryFn: countReceivedShareRequests,
    refetchOnMount: 'always',
  });
  if (isFetching) return undefined;
  return !isError && data && data.pendingCount > 0 ? 'received' : 'shares';
}

/** `/sharing`에 들어오면 기본 탭으로 바꾼다(history에 남기지 않는다). 화면에는 아무것도 그리지 않는다 */
export function useRedirectToDefaultSharingTab(): void {
  const router = useRouter();
  const tab = useDefaultSharingTab();
  useEffect(() => {
    if (tab) router.replace(`/sharing/${tab}`);
  }, [tab, router]);
}

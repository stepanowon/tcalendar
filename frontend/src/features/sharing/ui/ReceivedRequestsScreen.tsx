'use client';

import { useState } from 'react';
import { messageForError, messages } from '@/shared/messages';
import { Button, EmptyState, ErrorState, Loading, useToast } from '@/shared/ui';
import type { ReceivedShareRequest } from '../api/sharingApi';
import {
  useReceivedCount,
  useReceivedShareRequests,
  useRejectShareRequest,
} from '../hooks/useSharing';
import { receivedCountHeader, receivedLabels, rejectedMessage, sharingLabels } from '../labels';
import { requesterName } from '../model/requester';
import { ApproveSheet } from './ApproveSheet';
import { ReceivedRequestItem } from './ReceivedRequestItem';
import { SharingTabs } from './SharingTabs';

/**
 * SCR-13 받은 요청(와이어프레임 5.13절). 대기 요청을 요청 시각 오름차순으로 보이고 `[ 더 보기 ]`로 이어 붙인다.
 * 거절은 사유 없이 확인 대화상자 없이 즉시 처리하고 토스트로 알린다(Q-169). 승인은 카테고리를 고르는 시트를 연다.
 * 이미 처리됨·만료(409)이면 안내하고 목록과 건수를 다시 불러온다.
 */
export function ReceivedRequestsScreen() {
  const toast = useToast();
  const query = useReceivedShareRequests();
  const count = useReceivedCount();
  const reject = useRejectShareRequest();
  // 열려 있는 승인 영역. 이어 붙이거나 목록을 다시 불러와도 열린 채로 둔다(요청 스냅샷을 쥔다)
  const [approving, setApproving] = useState<ReceivedShareRequest | null>(null);
  const items = query.data?.pages.flatMap((p) => p.items) ?? [];

  const onReject = (r: ReceivedShareRequest) => {
    reject.mutate(r.id, {
      onSuccess: () => toast.success(rejectedMessage(requesterName(r.requester))),
      onError: (err) => toast.error(messageForError(err)),
    });
  };

  // ① 전체 대기 건수. 건수 조회가 아직이거나 실패하면 불러온 건수로 대신한다
  const total = count.data?.pendingCount ?? items.length;

  return (
    <div className="mx-auto w-full max-w-3xl space-y-4">
      <h1 className="text-xl font-semibold text-text-primary">{sharingLabels.heading}</h1>
      <SharingTabs current="received" />

      {query.isPending ? <Loading lines={3} /> : null}
      {query.isError && items.length === 0 ? (
        <ErrorState message={receivedLabels.loadFailed} onRetry={() => void query.refetch()} />
      ) : null}

      {query.isSuccess && items.length === 0 ? (
        <EmptyState message={messages.receivedRequestsEmpty} />
      ) : null}

      {items.length > 0 ? (
        <>
          <p role="status" className="text-body font-medium text-text-primary">
            {receivedCountHeader(total)}
          </p>
          <ul aria-label={receivedLabels.listLabel} className="space-y-3">
            {items.map((r) => (
              <ReceivedRequestItem
                key={r.id}
                request={r}
                rejecting={reject.isPending && reject.variables === r.id}
                onReject={onReject}
                onApprove={setApproving}
              />
            ))}
          </ul>
        </>
      ) : null}

      {query.isError && items.length > 0 ? (
        <ErrorState
          message={receivedLabels.loadMoreFailed}
          {...(query.isFetchNextPageError ? {} : { onRetry: () => void query.refetch() })}
        />
      ) : null}

      {query.hasNextPage ? (
        <div className="flex justify-center">
          <Button
            pending={query.isFetchingNextPage}
            pendingLabel={receivedLabels.loadingMore}
            onClick={() => void query.fetchNextPage()}
          >
            {query.isFetchNextPageError ? receivedLabels.retry : receivedLabels.loadMore}
          </Button>
        </div>
      ) : null}

      {approving ? <ApproveSheet request={approving} onClose={() => setApproving(null)} /> : null}
    </div>
  );
}

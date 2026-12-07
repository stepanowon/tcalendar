'use client';

import Link from 'next/link';
import { messageForError, messages } from '@/shared/messages';
import { Button, EmptyState, ErrorState, Loading, useToast } from '@/shared/ui';
import { useCancelShareRequest, useSentShareRequests } from '../hooks/useSharing';
import { sentLabels, sharingLabels } from '../labels';
import { SentRequestItem } from './SentRequestItem';
import { SharingTabs } from './SharingTabs';

const primaryLink =
  'inline-flex h-(--size-control-md) min-w-(--size-touch) items-center justify-center rounded-md border border-accent bg-accent px-3 text-control font-medium text-text-inverse hover:border-accent-hover hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

function NewRequestLink() {
  return (
    <Link href="/sharing/new" className={primaryLink}>
      {sentLabels.newRequest}
    </Link>
  );
}

/** SCR-14 보낸 요청(와이어프레임 5.14절). 요청 시각 최신순, `[ 더 보기 ]`로 이어 붙이고 대기 중 요청은 확인 없이 취소한다(Q-169) */
export function SentRequestsScreen() {
  const toast = useToast();
  const query = useSentShareRequests();
  const cancel = useCancelShareRequest();
  const items = query.data?.pages.flatMap((p) => p.items) ?? [];

  const onCancel = (id: string) => {
    cancel.mutate(id, {
      onSuccess: () => toast.success(sentLabels.canceled),
      // 이미 처리된 요청이면 문구를 안내하고 목록은 갱신된다(onSettled)
      onError: (err) => toast.error(messageForError(err)),
    });
  };

  return (
    <div className="mx-auto w-full max-w-3xl space-y-4">
      <h1 className="text-xl font-semibold text-text-primary">{sharingLabels.heading}</h1>

      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <SharingTabs current="sent" />
        <NewRequestLink />
      </div>

      {query.isPending ? <Loading lines={3} /> : null}
      {query.isError && items.length === 0 ? (
        <ErrorState message={sentLabels.loadFailed} onRetry={() => void query.refetch()} />
      ) : null}

      {query.isSuccess && items.length === 0 ? (
        <EmptyState
          message={`${messages.sentRequestsEmpty} ${sentLabels.emptyGuide}`}
          action={<NewRequestLink />}
        />
      ) : null}

      {items.length > 0 ? (
        <ul aria-label={sentLabels.listLabel} className="space-y-3">
          {items.map((r) => (
            <SentRequestItem
              key={r.id}
              request={r}
              canceling={cancel.isPending && cancel.variables === r.id}
              onCancel={onCancel}
            />
          ))}
        </ul>
      ) : null}

      {query.isError && items.length > 0 ? (
        <ErrorState
          message={sentLabels.loadFailed}
          onRetry={() =>
            void (query.isFetchNextPageError ? query.fetchNextPage() : query.refetch())
          }
        />
      ) : null}

      {query.hasNextPage ? (
        <div className="flex justify-center">
          <Button
            pending={query.isFetchingNextPage}
            pendingLabel={sentLabels.loadingMore}
            onClick={() => void query.fetchNextPage()}
          >
            {sentLabels.loadMore}
          </Button>
        </div>
      ) : null}
    </div>
  );
}

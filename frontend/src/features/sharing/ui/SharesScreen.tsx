'use client';

import Link from 'next/link';
import { useState } from 'react';
import { ApiError } from '@/shared/api';
import { messageForError, messages } from '@/shared/messages';
import { Button, ConfirmDialog, EmptyState, ErrorState, Loading, useToast } from '@/shared/ui';
import type { GivingShare, ReceivingShare, RevokedShare } from '../api/sharingApi';
import { useCancelShare, useReleaseShare, useShares } from '../hooks/useSharing';
import {
  cancelShareTitle,
  releaseTitle,
  revokeReasonLabels,
  shareActionLabel,
  sharesLabels,
  sharingLabels,
} from '../labels';
import { formatDateTime } from '../model/time';
import { SharingTabs } from './SharingTabs';

type Pending = { kind: 'release' | 'cancel'; id: string; name: string };

const rowClass =
  'flex flex-col gap-2 rounded-md border border-border-subtle bg-bg-surface p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4';
const primaryLink =
  'inline-flex h-(--size-control-md) min-w-(--size-touch) items-center justify-center rounded-md border border-accent bg-accent px-3 text-control font-medium text-text-inverse hover:border-accent-hover hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

/** 탈퇴한 상대는 이름이 없고 '탈퇴한 회원'으로 쓴다(BR-07) */
function memberName(m: { displayName: string | null; withdrawn: boolean }): string {
  return m.withdrawn || !m.displayName ? messages.withdrawnSender : m.displayName;
}

function Section({
  headingId,
  title,
  count,
  empty,
  children,
}: {
  headingId: string;
  title: string;
  count: number;
  empty: string;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={headingId} className="space-y-2">
      <h2 id={headingId} className="text-base font-semibold text-text-primary">
        {title} ({count})
      </h2>
      {count === 0 ? <p className="px-1 text-body text-text-secondary">{empty}</p> : children}
    </section>
  );
}

function ScopeText({ scope }: { scope: { id: string; name: string }[] }) {
  return (
    <p className="wrap-anywhere text-sm text-text-secondary">
      {sharesLabels.scope} {scope.map((c) => c.name).join(', ')}
    </p>
  );
}

function ReceivingRow({ share, onRelease }: { share: ReceivingShare; onRelease: () => void }) {
  const name = memberName(share.sharer);
  return (
    <li className={rowClass}>
      <div className="min-w-0 space-y-1">
        <p className="wrap-anywhere text-body font-semibold text-text-primary">{name}</p>
        <ScopeText scope={share.scope} />
      </div>
      <Button
        size="sm"
        className="self-start sm:self-center"
        aria-label={shareActionLabel(sharesLabels.release, name)}
        onClick={onRelease}
      >
        {sharesLabels.release}
      </Button>
    </li>
  );
}

function GivingRow({ share, onCancel }: { share: GivingShare; onCancel: () => void }) {
  const name = memberName(share.requester);
  const loginId = share.requester.loginId;
  return (
    <li className={rowClass}>
      <div className="min-w-0 space-y-1">
        <p className="wrap-anywhere text-body font-semibold text-text-primary">
          {name}
          {loginId && !share.requester.withdrawn ? (
            <span className="font-normal text-text-secondary"> ({loginId})</span>
          ) : null}
        </p>
        <ScopeText scope={share.scope} />
        <p className="text-xs text-text-muted">{sharesLabels.givingNotice}</p>
      </div>
      <Button
        size="sm"
        className="self-start sm:self-center"
        aria-label={shareActionLabel(sharesLabels.cancelShare, name)}
        onClick={onCancel}
      >
        {sharesLabels.cancelShare}
      </Button>
    </li>
  );
}

/** 철회 기록 1건(5.15절 ⑥). 상태를 색이 아니라 글자로 쓰고 데스크톱은 한 줄, 모바일은 3줄로 나눈다 */
function RevokedRow({ share }: { share: RevokedShare }) {
  const name = memberName(share.sharer);
  const reason = revokeReasonLabels[share.revokeReason];
  const at = formatDateTime(share.revokedAt);
  return (
    <li className="flex flex-col gap-1 rounded-md border border-border-subtle bg-bg-subtle p-4 sm:flex-row sm:flex-wrap sm:items-center sm:gap-x-4">
      <p className="wrap-anywhere text-body font-semibold text-text-primary sm:min-w-32">{name}</p>
      <p className="text-sm text-text-secondary">
        <span className="font-medium text-text-primary">{sharesLabels.revoked}</span>
        <span aria-hidden="true"> | </span>
        {sharesLabels.reasonPrefix} {reason}
      </p>
      <p className="text-sm text-text-secondary">
        <span className="sm:hidden">{sharesLabels.revokedAt} </span>
        <time dateTime={share.revokedAt}>{at}</time>
      </p>
    </li>
  );
}

/** SCR-15 공유 관계(와이어프레임 5.15절). 해제·취소는 확인 대화상자를 거치고, 끝나면 목록을 다시 불러온다 */
export function SharesScreen() {
  const toast = useToast();
  const query = useShares();
  const release = useReleaseShare();
  const cancel = useCancelShare();
  const [target, setTarget] = useState<Pending | null>(null);
  const [dialogError, setDialogError] = useState<string>();

  const data = query.data;
  const allEmpty =
    data !== undefined &&
    data.receiving.length === 0 &&
    data.giving.length === 0 &&
    data.revoked.length === 0;
  const mutation = target?.kind === 'release' ? release : cancel;

  const close = () => {
    setTarget(null);
    setDialogError(undefined);
  };

  const onConfirm = () => {
    if (!target) return;
    const { kind } = target;
    mutation.mutate(target.id, {
      onSuccess: () => {
        close();
        toast.success(kind === 'release' ? sharesLabels.released : sharesLabels.shareCanceled);
      },
      onError: (err) => {
        // 이미 철회됐거나 없는 관계면 안내하고 닫는다. 목록은 이미 갱신 중이다(onSettled)
        if (err instanceof ApiError && (err.status === 409 || err.status === 404)) {
          close();
          toast.error(messageForError(err));
          return;
        }
        setDialogError(messageForError(err));
      },
    });
  };

  return (
    <div className="mx-auto w-full max-w-3xl space-y-4">
      <h1 className="text-xl font-semibold text-text-primary">{sharingLabels.heading}</h1>
      <SharingTabs current="shares" />

      {query.isPending ? <Loading lines={4} /> : null}
      {query.isError ? (
        <ErrorState message={sharesLabels.loadFailed} onRetry={() => void query.refetch()} />
      ) : null}

      {allEmpty ? (
        <EmptyState
          message={messages.sharesEmpty}
          action={
            <Link href="/sharing/new" className={primaryLink}>
              {sharesLabels.allEmptyAction}
            </Link>
          }
        />
      ) : null}

      {data ? (
        <div className="space-y-6">
          <Section
            headingId="shares-receiving"
            title={sharesLabels.receivingHeading}
            count={data.receiving.length}
            empty={messages.sharingInEmpty}
          >
            <ul className="space-y-3">
              {data.receiving.map((s) => (
                <ReceivingRow
                  key={s.shareId}
                  share={s}
                  onRelease={() =>
                    setTarget({ kind: 'release', id: s.shareId, name: memberName(s.sharer) })
                  }
                />
              ))}
            </ul>
          </Section>
          <Section
            headingId="shares-giving"
            title={sharesLabels.givingHeading}
            count={data.giving.length}
            empty={messages.sharingOutEmpty}
          >
            <ul className="space-y-3">
              {data.giving.map((s) => (
                <GivingRow
                  key={s.shareId}
                  share={s}
                  onCancel={() =>
                    setTarget({ kind: 'cancel', id: s.shareId, name: memberName(s.requester) })
                  }
                />
              ))}
            </ul>
          </Section>
          <Section
            headingId="shares-revoked"
            title={sharesLabels.revokedHeading}
            count={data.revoked.length}
            empty={messages.revokedEmpty}
          >
            <ul className="space-y-3">
              {data.revoked.map((s) => (
                <RevokedRow key={s.shareId} share={s} />
              ))}
            </ul>
          </Section>
        </div>
      ) : null}

      <ConfirmDialog
        open={target !== null}
        title={
          target
            ? target.kind === 'release'
              ? releaseTitle(target.name)
              : cancelShareTitle(target.name)
            : ''
        }
        confirmLabel={target?.kind === 'release' ? sharesLabels.release : sharesLabels.cancelShare}
        pendingLabel={
          target?.kind === 'release' ? sharesLabels.releasing : sharesLabels.cancelingShare
        }
        pending={mutation.isPending}
        {...(dialogError ? { error: dialogError } : {})}
        onConfirm={onConfirm}
        onCancel={close}
      >
        {target?.kind === 'release' ? (
          <ul className="list-disc space-y-1 pl-5">
            <li>{target.name} 님의 일정이 내 목록과 캘린더에서 사라집니다.</li>
            <li>&quot;철회됨&quot; 기록으로 남습니다.</li>
            <li>다시 보려면 새로 요청해야 합니다.</li>
            <li>{sharesLabels.irreversible}</li>
          </ul>
        ) : target ? (
          <ul className="list-disc space-y-1 pl-5">
            <li>{target.name} 님은 즉시 내 일정을 볼 수 없게 됩니다. 동의는 필요하지 않습니다.</li>
            <li>다시 공유하려면 {target.name} 님이 새로 요청하고 내가 승인해야 합니다.</li>
            <li>{sharesLabels.irreversible}</li>
          </ul>
        ) : null}
      </ConfirmDialog>
    </div>
  );
}

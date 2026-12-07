import { messages } from '@/shared/messages';
import { Button } from '@/shared/ui';
import type { SentShareRequest } from '../api/sharingApi';
import { cancelLabel, sentLabels, statusLabels } from '../labels';
import { formatDateTime } from '../model/time';

const pendingPill = 'border-accent bg-accent-subtle text-text-primary';
const otherPill = 'border-border-default bg-bg-subtle text-text-secondary';

/** 보낸 요청 1건(5.14절 ②~⑤). 상대 이름·상태·만료 시각·메시지·요청 시각을 모두 글자로 보이고, 대기 중에만 취소가 있다 */
export function SentRequestItem({
  request,
  canceling,
  onCancel,
}: {
  request: SentShareRequest;
  canceling: boolean;
  onCancel: (id: string) => void;
}) {
  const pending = request.status === 'PENDING';
  const sharer = request.sharer;
  const name =
    sharer.withdrawn || !sharer.displayName ? messages.withdrawnSender : sharer.displayName;
  return (
    <li className="space-y-2 rounded-md border border-border-subtle bg-bg-surface p-4">
      <div className="flex flex-col gap-1 sm:flex-row sm:items-start sm:justify-between sm:gap-4">
        <p className="wrap-anywhere min-w-0 text-body font-semibold text-text-primary">{name}</p>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
          <span
            className={`inline-flex items-center rounded-full border px-2 text-xs font-medium ${
              pending ? pendingPill : otherPill
            }`}
          >
            {statusLabels[request.status]}
          </span>
          {pending ? (
            <span className="text-text-secondary">
              {sentLabels.expiresAt}{' '}
              <time dateTime={request.expiresAt}>{formatDateTime(request.expiresAt)}</time>
            </span>
          ) : null}
        </div>
      </div>
      <p className="wrap-anywhere whitespace-pre-line text-body text-text-primary">
        {request.message === '' ? messages.deletedMessage : `"${request.message}"`}
      </p>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs text-text-muted">
          {sentLabels.requestedAt}{' '}
          <time dateTime={request.requestedAt}>{formatDateTime(request.requestedAt)}</time>
        </p>
        {pending ? (
          <Button
            size="sm"
            aria-label={cancelLabel(name)}
            pending={canceling}
            pendingLabel={sentLabels.canceling}
            onClick={() => onCancel(request.id)}
          >
            {sentLabels.cancel}
          </Button>
        ) : null}
      </div>
    </li>
  );
}

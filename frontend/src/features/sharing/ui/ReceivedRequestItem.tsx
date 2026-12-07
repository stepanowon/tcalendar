import { messages } from '@/shared/messages';
import { Button } from '@/shared/ui';
import type { ReceivedShareRequest } from '../api/sharingApi';
import { receivedActionLabel, receivedLabels } from '../labels';
import { requesterName } from '../model/requester';
import { formatDateTime } from '../model/time';

/**
 * 받은 요청 1건(5.13절 ②~⑦). 요청자 표시 이름과 로그인 식별자, 만료 시각(24시간 미만이면 "곧 만료" 글자),
 * 메시지(줄바꿈 유지), 요청 시각, 현재 공유 범위를 모두 글자로 보인다.
 * 탈퇴한 요청자(Q-231)는 이름을 '탈퇴한 회원', 메시지를 (삭제된 메시지)로 쓰고 거절·승인을 숨긴다.
 */
export function ReceivedRequestItem({
  request,
  rejecting,
  onReject,
  onApprove,
}: {
  request: ReceivedShareRequest;
  rejecting: boolean;
  onReject: (request: ReceivedShareRequest) => void;
  onApprove: (request: ReceivedShareRequest) => void;
}) {
  const { requester } = request;
  const withdrawn = requester.withdrawn || !requester.displayName;
  const name = requesterName(requester);
  const scope = request.currentScope.map((c) => c.name);
  return (
    <li className="space-y-2 rounded-md border border-border-subtle bg-bg-surface p-4">
      <div className="flex flex-col gap-1 sm:flex-row sm:items-start sm:justify-between sm:gap-4">
        <p className="wrap-anywhere min-w-0 text-body font-semibold text-text-primary">
          {name}
          {withdrawn || !requester.loginId ? null : (
            <span className="font-normal text-text-secondary"> ({requester.loginId})</span>
          )}
        </p>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-text-secondary">
          <span>
            {receivedLabels.expiresAt}{' '}
            <time dateTime={request.expiresAt}>{formatDateTime(request.expiresAt)}</time>
          </span>
          {request.expiresSoon ? (
            <span className="inline-flex items-center rounded-full border border-warning-fg bg-warning-bg px-2 text-xs font-medium text-text-primary">
              {receivedLabels.expiresSoon}
            </span>
          ) : null}
        </p>
      </div>
      <p className="wrap-anywhere whitespace-pre-line text-body text-text-primary">
        {withdrawn || request.message === '' ? messages.deletedMessage : `"${request.message}"`}
      </p>
      <div className="flex flex-col gap-1 text-xs text-text-muted sm:flex-row sm:flex-wrap sm:justify-between sm:gap-x-4">
        <p>
          {receivedLabels.requestedAt}{' '}
          <time dateTime={request.requestedAt}>{formatDateTime(request.requestedAt)}</time>
        </p>
        <p className="wrap-anywhere text-text-secondary">
          {receivedLabels.currentScope}{' '}
          {scope.length > 0 ? scope.join(', ') : receivedLabels.noScope}
        </p>
      </div>
      {withdrawn ? null : (
        <div className="flex flex-col gap-2 pt-1 sm:flex-row sm:justify-end">
          <Button
            aria-label={receivedActionLabel(receivedLabels.reject, name)}
            pending={rejecting}
            pendingLabel={receivedLabels.rejecting}
            onClick={() => onReject(request)}
          >
            {receivedLabels.reject}
          </Button>
          <Button
            variant="primary"
            aria-label={receivedActionLabel(receivedLabels.approve, name)}
            onClick={() => onApprove(request)}
          >
            {receivedLabels.approve}
          </Button>
        </div>
      )}
    </li>
  );
}

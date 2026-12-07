'use client';

import { useState } from 'react';
import { useCategories } from '@/features/category';
import { ApiError } from '@/shared/api';
import { messageForError, messageForFieldError } from '@/shared/messages';
import { Button, ErrorState, InlineMessage, Loading, Sheet, useToast } from '@/shared/ui';
import type { ReceivedShareRequest } from '../api/sharingApi';
import { useApproveShareRequest } from '../hooks/useSharing';
import {
  approveHeading,
  approveNotice,
  approvedMessage,
  approveTitle,
  receivedLabels,
} from '../labels';
import { requesterName } from '../model/requester';

const scopeEmptyMessage = messageForFieldError({ field: 'categoryIds', code: 'SHARE_SCOPE_EMPTY' });

/** SHARE_CATEGORY_UNAVAILABLE 본문의 삭제된 카테고리 id(없으면 빈 배열) */
function unavailableIds(err: ApiError): string[] {
  const ids = err.extensions.unavailableCategoryIds;
  return Array.isArray(ids) ? ids.filter((v): v is string => typeof v === 'string') : [];
}

/**
 * 승인 영역(와이어프레임 5.13절 ⑧~⑪). 모바일은 아래서 올라오는 시트, 넓은 화면은 가운데 대화상자다.
 * 내 카테고리 전체를 체크 상자로 보이고 ACTIVE 관계의 현재 범위를 미리 선택한다(BR-43, AC-58).
 * 1개 이상 골라야 `승인하기`가 켜진다(BR-37, AC-57). 승인 직전에 삭제된 카테고리가 있으면(409) 안내하고
 * 선택지를 다시 불러와 없는 카테고리를 선택 해제한다(AC-60).
 */
export function ApproveSheet({
  request,
  onClose,
}: {
  request: ReceivedShareRequest;
  onClose: () => void;
}) {
  const toast = useToast();
  const categories = useCategories();
  const approve = useApproveShareRequest();
  const [selected, setSelected] = useState<string[]>(() => request.currentScope.map((c) => c.id));
  const [notice, setNotice] = useState<string | null>(null);
  // 이미 처리됨·만료는 다시 시도해도 같다. 승인 버튼을 거두고 안내만 남긴다
  const [finished, setFinished] = useState(false);

  const name = requesterName(request.requester);
  const items = categories.data ?? [];
  const available = new Set(items.map((c) => c.id));
  // 삭제되어 목록에서 사라진 카테고리는 선택에서 자동으로 빠진다
  const chosen = selected.filter((id) => available.has(id));
  const busy = approve.isPending;

  const toggle = (id: string, on: boolean) => {
    setNotice(null);
    setSelected((prev) =>
      on ? [...prev.filter((v) => v !== id), id] : prev.filter((v) => v !== id),
    );
  };

  const submit = () => {
    if (chosen.length === 0 || busy) return;
    approve.mutate(
      { id: request.id, categoryIds: chosen },
      {
        onSuccess: (res) => {
          toast.success(
            approvedMessage(
              name,
              res.scope.map((c) => c.name),
            ),
          );
          onClose();
        },
        onError: (err) => {
          setNotice(messageForError(err));
          if (!(err instanceof ApiError)) return;
          if (err.code === 'SHARE_CATEGORY_UNAVAILABLE') {
            const gone = new Set(unavailableIds(err));
            setSelected((prev) => prev.filter((id) => !gone.has(id)));
            void categories.refetch();
          } else if (
            err.code === 'SHARE_REQUEST_NOT_PENDING' ||
            err.code === 'SHARE_REQUEST_EXPIRED'
          ) {
            setFinished(true);
          }
        },
      },
    );
  };

  const empty = categories.isSuccess && chosen.length === 0;

  return (
    <Sheet
      open
      onClose={() => {
        if (!busy) onClose();
      }}
      title={approveTitle(name)}
      size="md"
      closeOnBackdrop={!busy}
      footer={
        <div className="flex flex-col gap-2 lg:flex-row lg:justify-between">
          <Button className="w-full lg:w-auto" onClick={onClose} disabled={busy}>
            {receivedLabels.cancel}
          </Button>
          {finished ? null : (
            <Button
              variant="primary"
              className="w-full lg:w-auto"
              disabled={!categories.isSuccess || chosen.length === 0}
              pending={busy}
              pendingLabel={receivedLabels.confirming}
              onClick={submit}
            >
              {receivedLabels.confirm}
            </Button>
          )}
        </div>
      }
    >
      <div className="space-y-3">
        {categories.isPending ? <Loading lines={2} /> : null}
        {categories.isError ? (
          <ErrorState
            message={receivedLabels.categoriesLoadFailed}
            onRetry={() => void categories.refetch()}
          />
        ) : null}
        {categories.isSuccess ? (
          <fieldset className="space-y-2" disabled={busy || finished}>
            <legend className="text-body font-medium text-text-primary">
              {approveHeading(name)}
            </legend>
            <ul className="flex flex-wrap gap-x-4 gap-y-1">
              {items.map((c) => (
                <li key={c.id}>
                  <label className="flex min-h-(--size-touch) items-center gap-2 text-body text-text-primary">
                    <input
                      type="checkbox"
                      className="size-5 accent-accent"
                      checked={chosen.includes(c.id)}
                      onChange={(e) => toggle(c.id, e.target.checked)}
                    />
                    <span className="wrap-anywhere">{c.name}</span>
                  </label>
                </li>
              ))}
            </ul>
          </fieldset>
        ) : null}
        {empty && !finished ? (
          <p className="text-sm text-text-secondary">{scopeEmptyMessage}</p>
        ) : null}
        <InlineMessage kind="info">
          {approveNotice(
            name,
            request.currentScope.map((c) => c.name),
          )}
        </InlineMessage>
        {notice ? <InlineMessage kind="warning">{notice}</InlineMessage> : null}
      </div>
    </Sheet>
  );
}

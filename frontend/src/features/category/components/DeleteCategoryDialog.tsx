'use client';

import { messageForError } from '@/shared/messages';
import { Button, ConfirmDialog, ErrorState, Loading, Sheet, useToast } from '@/shared/ui';
import type { Category, CategoryDeletionImpact } from '../api/categoryApi';
import { useDeleteCategory, useDeletionImpact } from '../hooks/useCategories';
import {
  categoryLabels,
  defaultExposureLine,
  deletedMessage,
  deleteTitle,
  movedLine,
  shareImpactLine,
} from '../labels';

function ImpactList({ impact }: { impact: CategoryDeletionImpact }) {
  return (
    <>
      <p>삭제하면 다음과 같이 바뀝니다.</p>
      <ul className="list-disc space-y-1 pl-5">
        <li>{movedLine(impact.movedScheduleCount)}</li>
        {impact.shareImpacts.map((s) => (
          <li key={s.shareId}>{shareImpactLine(s)}</li>
        ))}
        {impact.defaultCategorySharedWith.map((who, i) => (
          <li key={i}>{defaultExposureLine(who)}</li>
        ))}
        <li>{categoryLabels.irreversible}</li>
      </ul>
    </>
  );
}

/**
 * 카테고리 삭제 확인(와이어프레임 6.1절, NFR-50, Q-92). 영향(EP-33)을 불러온 뒤에야 확정할 수 있고,
 * 확정하면 EP-34를 부른다. 취소·Esc는 아무것도 바꾸지 않는다.
 */
export function DeleteCategoryDialog({
  category,
  onClose,
}: {
  category: Category;
  onClose: () => void;
}) {
  const impact = useDeletionImpact(category.id, true);
  const del = useDeleteCategory();
  const toast = useToast();
  const title = deleteTitle(category.name);

  if (!impact.data) {
    return (
      <Sheet
        open
        onClose={onClose}
        title={title}
        footer={
          <Button className="w-full lg:w-auto" onClick={onClose}>
            {categoryLabels.cancel}
          </Button>
        }
      >
        {impact.isError ? (
          <ErrorState
            message={categoryLabels.impactLoadFailed}
            onRetry={() => void impact.refetch()}
          />
        ) : (
          <Loading lines={2} />
        )}
      </Sheet>
    );
  }

  const data = impact.data;
  return (
    <ConfirmDialog
      open
      title={title}
      confirmLabel={categoryLabels.deleteConfirm}
      pendingLabel={categoryLabels.deleting}
      pending={del.isPending}
      error={del.isError ? messageForError(del.error) : undefined}
      onCancel={onClose}
      onConfirm={() =>
        del.mutate(category.id, {
          onSuccess: () => {
            toast.success(deletedMessage(data.movedScheduleCount));
            onClose();
          },
        })
      }
    >
      <ImpactList impact={data} />
    </ConfirmDialog>
  );
}

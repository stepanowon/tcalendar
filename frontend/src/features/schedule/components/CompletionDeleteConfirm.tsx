'use client';

import { ConfirmDialog } from '@/shared/ui';
import { scheduleLabels } from '../labels';

export type CompletionDeleteConfirmProps = {
  open: boolean;
  /** 지워질 완료 기록 수(이 확인을 띄운 시점 기준, Q-139) */
  count: number;
  /** 확인하는 사이 수가 달라져 다시 확인받는 중이면 true */
  changed?: boolean;
  pending: boolean;
  onConfirm: () => void;
  onCancel: () => void;
};

/**
 * 완료 기록 삭제 확인(와이어프레임 6.1절, Q-154, NFR-50). 날짜 목록은 보이지 않고 수만 안내한다(Q-175).
 * 취소하면 입력은 그대로 남고 아무것도 저장되지 않는다.
 */
export function CompletionDeleteConfirm({
  open,
  count,
  changed = false,
  pending,
  onConfirm,
  onCancel,
}: CompletionDeleteConfirmProps) {
  return (
    <ConfirmDialog
      open={open}
      title={scheduleLabels.completionTitle(count)}
      confirmLabel={scheduleLabels.completionConfirm}
      pendingLabel={scheduleLabels.saving}
      pending={pending}
      onConfirm={onConfirm}
      onCancel={onCancel}
    >
      {changed ? <p>{scheduleLabels.completionChanged}</p> : null}
      <p>{scheduleLabels.completionBody(count)}</p>
      <p>{scheduleLabels.completionNothingChanges}</p>
    </ConfirmDialog>
  );
}

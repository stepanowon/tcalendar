'use client';

import type { ReactNode } from 'react';
import { Button } from '../form/Button';
import { InlineMessage } from '../feedback/InlineMessage';
import { uiLabels } from '../labels';
import { Sheet } from './Dialog';

export type ConfirmDialogProps = {
  open: boolean;
  /** 무엇을 어떻게 하는지 한 문장(대상 이름 포함). 예: "'교육' 카테고리를 삭제할까요?" (6.1절 ①) */
  title: string;
  /** 영향 안내(②). 실제로 바뀌는 것을 항목으로 쓰고 마지막 줄에 되돌릴 수 없음을 쓴다 */
  children?: ReactNode;
  /** 확정 버튼의 동작 이름. "확인", "예"가 아니라 "카테고리 삭제"처럼 쓴다(④) */
  confirmLabel: string;
  /** 처리 중 확정 버튼 글자. 예: "삭제 중" (`[- … 중 -]`) */
  pendingLabel: string;
  /** 처리 중이면 확정을 잠그고 닫히지 않는다 */
  pending?: boolean;
  /** 실패 사유. 있으면 대화상자를 닫지 않고 안에 보인다 */
  error?: string;
  onConfirm: () => void;
  /** 취소, Esc, 바깥 영역 누르기, 닫기 `<x>` */
  onCancel: () => void;
};

/**
 * 확인 대화상자(와이어프레임 6.1절). 데스크톱은 가운데 대화상자, 모바일은 아래서 올라오는 시트다.
 * 처음 포커스는 취소 버튼, 확정은 위험 스타일 `[[! 동작 이름 ]]`이며 오른쪽(모바일은 아래)에 둔다.
 */
export function ConfirmDialog({
  open,
  title,
  children,
  confirmLabel,
  pendingLabel,
  pending = false,
  error,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const close = () => {
    if (!pending) onCancel();
  };
  return (
    <Sheet
      open={open}
      onClose={close}
      title={title}
      closeOnBackdrop={!pending}
      footer={
        <div className="flex flex-col gap-2 lg:flex-row lg:justify-between">
          <Button data-autofocus="" className="w-full lg:w-auto" onClick={close}>
            {uiLabels.cancel}
          </Button>
          <Button
            variant="danger"
            className="w-full lg:w-auto"
            pending={pending}
            pendingLabel={pendingLabel}
            onClick={onConfirm}
          >
            {confirmLabel}
          </Button>
        </div>
      }
    >
      <div className="space-y-3 text-body text-text-secondary">
        {children}
        {error ? <InlineMessage kind="error">{error}</InlineMessage> : null}
      </div>
    </Sheet>
  );
}

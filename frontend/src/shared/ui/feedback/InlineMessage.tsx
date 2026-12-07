import type { ReactNode } from 'react';
import { messages } from '@/shared/messages';
import { Icon, type IconName } from '../icons';
import { uiLabels } from '../labels';

export type MessageKind = 'info' | 'success' | 'warning' | 'error';

export const kindStyle: Record<MessageKind, { box: string; icon: IconName }> = {
  info: { box: 'border-info-fg bg-info-bg text-info-fg', icon: 'info' },
  success: { box: 'border-success-fg bg-success-bg text-success-fg', icon: 'success' },
  warning: { box: 'border-warning-fg bg-warning-bg text-warning-fg', icon: 'alert' },
  error: { box: 'border-error-fg bg-error-bg text-error-fg', icon: 'alert' },
};

export type InlineMessageProps = {
  kind: MessageKind;
  children: ReactNode;
  /** 문장 오른쪽의 텍스트 버튼(`[확인]` 등) */
  action?: ReactNode;
  /** 있으면 닫기 `<x>`를 둔다(안내 띠) */
  onDismiss?: () => void;
};

/**
 * 안내 메시지(와이어프레임 6.4절, 스타일 가이드 6.7절). 아이콘과 눈에 안 띄는 종류 글자("안내/완료/주의/오류")로
 * 색 없이도 종류를 알 수 있다. 오류는 `role="alert"`, 나머지는 `role="status"`.
 */
export function InlineMessage({ kind, children, action, onDismiss }: InlineMessageProps) {
  const style = kindStyle[kind];
  return (
    <div
      role={kind === 'error' ? 'alert' : 'status'}
      data-kind={kind}
      className={`flex items-start gap-2 rounded-md border px-3 py-2 text-sm ${style.box}`}
    >
      <Icon name={style.icon} className="mt-0.5" />
      <p className="min-w-0 flex-1 text-text-primary">
        <span className="sr-only">{uiLabels.messageKind[kind]}: </span>
        {children}
      </p>
      {action}
      {onDismiss ? (
        <button
          type="button"
          aria-label={messages.closeAction}
          onClick={onDismiss}
          className="-my-1 -mr-1 inline-flex size-(--size-control-md) shrink-0 items-center justify-center rounded-md hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          <Icon name="close" />
        </button>
      ) : null}
    </div>
  );
}

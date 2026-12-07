import type { ComponentProps } from 'react';
import { Icon } from '../icons';

export type ButtonVariant = 'primary' | 'secondary' | 'text' | 'danger' | 'dangerOutline';
export type ButtonSize = 'sm' | 'md' | 'lg';

export type ButtonProps = Omit<ComponentProps<'button'>, 'children'> & {
  /** 주(`[[ ]]`), 보조(`[ ]`), 텍스트(링크형), 위험 확정(`[[! ]]`), 위험 진입(윤곽) (스타일 가이드 6.2절) */
  variant?: ButtonVariant;
  size?: ButtonSize;
  /** 처리 중. 같은 모양에 회전 아이콘과 `pendingLabel`을 보이고 눌러도 아무 일도 없다(중복 제출 방지, 6.1절 ④) */
  pending?: boolean;
  /** 처리 중 글자. 예: "삭제 중" */
  pendingLabel?: string;
  children: React.ReactNode;
};

const focus =
  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

const variantClass: Record<ButtonVariant, string> = {
  primary:
    'border-accent bg-accent text-text-inverse enabled:hover:border-accent-hover enabled:hover:bg-accent-hover enabled:active:border-accent-active enabled:active:bg-accent-active',
  secondary:
    'border-border-input bg-bg-surface text-text-primary enabled:hover:bg-bg-subtle enabled:active:bg-bg-muted',
  text: 'border-transparent bg-transparent text-text-link enabled:hover:bg-accent-subtle enabled:hover:text-text-link-hover enabled:hover:underline',
  danger:
    'border-error-solid bg-error-solid text-text-inverse enabled:hover:border-error-solid-hover enabled:hover:bg-error-solid-hover enabled:active:bg-error-solid-hover',
  dangerOutline:
    'border-error-fg bg-bg-surface text-error-fg enabled:hover:bg-error-bg enabled:active:border-2 enabled:active:bg-error-bg',
};

const sizeClass: Record<ButtonSize, string> = {
  sm: 'h-(--size-control-sm) px-2',
  md: 'h-(--size-control-md) px-3',
  lg: 'h-(--size-control-lg) px-4',
};

/** 기본 버튼. 비활성은 바탕 `bg-subtle`·글자 `text-disabled`(6.1절)이며 이유는 가까운 글자로 따로 알린다. */
export function Button({
  variant = 'secondary',
  size = 'md',
  pending = false,
  pendingLabel,
  type = 'button',
  className = '',
  onClick,
  children,
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      aria-disabled={pending ? true : undefined}
      onClick={pending ? (e) => e.preventDefault() : onClick}
      className={`inline-flex min-w-(--size-touch) items-center justify-center gap-1 rounded-md border text-control font-medium disabled:cursor-not-allowed disabled:border-border-default disabled:bg-bg-subtle disabled:text-text-disabled aria-disabled:cursor-progress ${focus} ${sizeClass[size]} ${variantClass[variant]} ${className}`}
      {...rest}
    >
      {pending ? <Icon name="spinner" /> : null}
      {pending && pendingLabel ? pendingLabel : children}
    </button>
  );
}

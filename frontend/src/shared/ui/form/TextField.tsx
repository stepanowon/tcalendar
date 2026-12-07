import { useId, type ComponentProps, type ReactNode } from 'react';
import { FieldError, fieldErrorId } from './FieldError';

export type TextFieldProps = Omit<ComponentProps<'input'>, 'aria-invalid'> & {
  /** 보이는 라벨(필수 입력 표시 `*`는 `required`로 붙는다) */
  label: ReactNode;
  /** 입력 아래 도움말(`text-xs` `text-muted`) */
  hint?: ReactNode;
  /** 오류 문구. 있으면 굵은 윤곽과 `aria-invalid`, 문구 연결이 붙고 입력값은 그대로 둔다(NFR-51) */
  error?: string;
};

/** 라벨·도움말·오류가 한 묶음인 텍스트 입력(스타일 가이드 6.4절). `id`가 없으면 만든다. */
export function TextField({
  label,
  hint,
  error,
  id,
  required,
  className = '',
  ...rest
}: TextFieldProps) {
  const auto = useId();
  const inputId = id ?? auto;
  const hintId = `${inputId}-hint`;
  const describedBy =
    [hint ? hintId : null, error ? fieldErrorId(inputId) : null].filter(Boolean).join(' ') ||
    undefined;

  return (
    <div className="flex flex-col">
      <label htmlFor={inputId} className="mb-1 text-sm font-medium text-text-primary">
        {label}
        {required ? <span className="text-text-primary"> *</span> : null}
      </label>
      <input
        id={inputId}
        required={required}
        aria-required={required ? true : undefined}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={`h-(--size-control-md) w-full rounded-md border bg-bg-surface px-3 text-control text-text-primary placeholder:text-text-muted hover:border-text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:bg-bg-subtle disabled:text-text-disabled ${
          error ? 'border-2 border-error-fg' : 'border-border-input'
        } ${className}`}
        {...rest}
      />
      {hint ? (
        <p id={hintId} className="mt-1 text-xs text-text-muted">
          {hint}
        </p>
      ) : null}
      {error ? <FieldError id={fieldErrorId(inputId)}>{error}</FieldError> : null}
    </div>
  );
}

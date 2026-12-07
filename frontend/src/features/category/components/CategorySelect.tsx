'use client';

import { useId } from 'react';
import { messageForError } from '@/shared/messages';
import { Button, FieldError, fieldErrorId } from '@/shared/ui';
import { useCategories } from '../hooks/useCategories';
import { categoryLabels } from '../labels';

export type CategorySelectProps = {
  /** 선택한 카테고리 id. 없으면 '기본'이 선택된 것으로 보인다(BR-11) */
  value?: string | undefined;
  onChange: (categoryId: string) => void;
  label?: string;
  id?: string;
  disabled?: boolean;
  /** 서버·검증 오류 문구(입력 아래) */
  error?: string | undefined;
};

/**
 * 내 카테고리 선택(일정 등록·수정, 공유 승인용 공개 컴포넌트). 목록은 '기본'이 맨 앞이다(EP-30).
 * `value`가 없으면 '기본'을 보이며, 값을 보내지 않아도 서버가 '기본'에 넣는다(BR-11).
 */
export function CategorySelect({
  value,
  onChange,
  label = categoryLabels.selectLabel,
  id,
  disabled = false,
  error,
}: CategorySelectProps) {
  const auto = useId();
  const selectId = id ?? auto;
  const query = useCategories();
  const items = query.data ?? [];
  const current = value ?? items.find((c) => c.isDefault)?.id ?? '';

  return (
    <div className="flex flex-col">
      <label htmlFor={selectId} className="mb-1 text-sm font-medium text-text-primary">
        {label}
      </label>
      <select
        id={selectId}
        value={current}
        disabled={disabled || !query.data}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? fieldErrorId(selectId) : undefined}
        onChange={(e) => onChange(e.target.value)}
        className={`h-(--size-control-md) w-full rounded-md border bg-bg-surface px-3 text-control text-text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:bg-bg-subtle disabled:text-text-disabled ${
          error ? 'border-2 border-error-fg' : 'border-border-input'
        }`}
      >
        {query.data ? null : (
          <option value="">{query.isError ? '' : categoryLabels.selectLoading}</option>
        )}
        {items.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </select>
      {error ? <FieldError id={fieldErrorId(selectId)}>{error}</FieldError> : null}
      {query.isError ? (
        <div className="mt-1 flex flex-wrap items-center gap-2 text-sm text-error-fg" role="alert">
          <span>{messageForError(query.error)}</span>
          <Button size="sm" onClick={() => void query.refetch()}>
            다시 시도
          </Button>
        </div>
      ) : null}
    </div>
  );
}

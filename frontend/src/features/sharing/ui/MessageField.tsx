import { useId } from 'react';
import { FieldError, fieldErrorId } from '@/shared/ui';
import { requestFormLabels } from '../labels';
import { MESSAGE_MAX } from '../model/requestMessage';

/** 요청 메시지 입력(5.12절 ⑤). 글자 수 `n/200`를 라벨 줄에 보이고 오류는 입력 아래에 글자로 쓴다 */
export function MessageField({
  value,
  count,
  error,
  onChange,
  onBlur,
}: {
  value: string;
  count: number;
  error: string | undefined;
  onChange: (value: string) => void;
  onBlur: () => void;
}) {
  const id = useId();
  return (
    <div className="flex flex-col">
      <label
        htmlFor={id}
        className="mb-1 flex justify-between text-sm font-medium text-text-primary"
      >
        <span>
          {requestFormLabels.message} <span className="text-text-primary">*</span>
        </span>
        <span className="tabular text-xs font-normal text-text-muted">
          {count}/{MESSAGE_MAX}
        </span>
      </label>
      <textarea
        id={id}
        rows={3}
        required
        aria-required="true"
        value={value}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? fieldErrorId(id) : undefined}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onBlur}
        className={`w-full rounded-md border bg-bg-surface px-3 py-2 text-control text-text-primary hover:border-text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring ${
          error ? 'border-2 border-error-fg' : 'border-border-input'
        }`}
      />
      {error ? <FieldError id={fieldErrorId(id)}>{error}</FieldError> : null}
    </div>
  );
}

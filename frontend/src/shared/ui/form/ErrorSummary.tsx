import { messages } from '@/shared/messages';
import { Icon } from '../icons';
import { errorCountLabel } from '../labels';

export type ErrorSummaryItem = {
  /** 포커스를 옮길 입력 요소의 id */
  inputId: string;
  /** 항목 앞에 쓰는 필드 이름. 예: "제목" */
  label: string;
  /** 해당 필드의 오류 문구(`messageForFieldError`) */
  message: string;
};

/** 입력 요소로 포커스를 옮긴다. 제출 실패 때 첫 오류 입력으로 옮기는 데도 쓴다(6.5절 ①). */
export function focusField(inputId: string): void {
  document.getElementById(inputId)?.focus();
}

/**
 * 오류 요약(6.5절 ①). 오류가 2건 이상일 때만 폼 맨 위에 건수와 항목을 쓴다. 항목을 누르면 그 입력으로 포커스가 간다.
 * `role="alert"`라 나타나면 낭독기가 경고로 읽는다.
 */
export function ErrorSummary({ errors }: { errors: readonly ErrorSummaryItem[] }) {
  if (errors.length < 2) return null;
  return (
    <div
      role="alert"
      className="rounded-md border border-error-fg bg-error-bg p-3 text-sm text-text-primary"
    >
      <p className="flex items-center gap-1 font-bold text-error-fg">
        <Icon name="alert" />
        <span>
          {messages.validationSummary} {errorCountLabel(errors.length)}
        </span>
      </p>
      <ul className="mt-2 list-disc pl-6">
        {errors.map((item) => (
          <li key={item.inputId}>
            <a
              href={`#${item.inputId}`}
              onClick={(e) => {
                e.preventDefault();
                focusField(item.inputId);
              }}
              className="text-text-link underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              {item.label}: {item.message}
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}

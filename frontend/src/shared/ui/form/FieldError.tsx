import type { ReactNode } from 'react';
import { Icon } from '../icons';

/** 입력 id에서 오류 문구의 id를 만든다. 입력의 `aria-describedby`가 가리킨다(6.5절 ③). */
export function fieldErrorId(inputId: string): string {
  return `${inputId}-error`;
}

/**
 * 입력 바로 아래의 오류 문구(6.5절 ②). 아이콘과 글자가 있어 색 없이도 알 수 있다.
 * 입력 쪽에서 `aria-invalid`와 `aria-describedby={fieldErrorId(id)}`를 건다(TextField가 한다).
 */
export function FieldError({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} className="mt-1 flex items-start gap-1 text-sm text-error-fg">
      <Icon name="alert" className="mt-0.5" />
      <span>{children}</span>
    </p>
  );
}

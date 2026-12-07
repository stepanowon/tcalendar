import { codePointLength } from '@/shared/lib';
import { messages } from '@/shared/messages';

/** 요청 메시지 길이(BR-31, Q-85). 앞뒤 공백을 뺀 코드 포인트 수로 센다 */
export const MESSAGE_MAX = 200;
export const MESSAGE_TOO_LONG = '요청 메시지는 1~200자로 입력해 주세요.';

export type MessageCheck = { value: string; length: number; error: string | undefined };

/** 입력값을 다듬고(앞뒤 공백 제거) 길이 오류 문구를 정한다. 오류가 없으면 `error`는 undefined */
export function checkMessage(raw: string): MessageCheck {
  const value = raw.trim();
  const length = codePointLength(value);
  if (length === 0) return { value, length, error: messages.shareMessageRequired };
  if (length > MESSAGE_MAX) return { value, length, error: MESSAGE_TOO_LONG };
  return { value, length, error: undefined };
}

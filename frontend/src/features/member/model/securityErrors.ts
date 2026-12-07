// EP-22~EP-24 오류를 화면 자리로 나눈다(와이어프레임 5.17절 ③, 6.1절 ④, Q-180).
import { ApiError } from '@/shared/api';
import { messageForError, messageForFieldError } from '@/shared/messages';

export type SecurityErrorPlacement = {
  /** 입력 아래에 보일 필드 오류(필드 이름 → 문구) */
  fields: Record<string, string>;
  /** 섹션의 오류 자리(③)에 글자로 보일 문구. 없으면 null */
  notice: string | null;
};

/**
 * - `CURRENT_PASSWORD_INCORRECT`(403): 현재 비밀번호 입력 아래 안내. `currentField`가 그 입력 이름이다.
 * - 422 필드 오류: `knownFields`에 있는 입력 아래 안내.
 * - 그 밖(`CURRENT_PASSWORD_LOCKED`, `EMAIL_REQUEST_LIMITED`, `RATE_LIMITED`, 네트워크 등): 섹션 오류 자리 문구.
 */
export function placeSecurityError(
  err: unknown,
  currentField: string,
  knownFields: readonly string[],
): SecurityErrorPlacement {
  const fields: Record<string, string> = {};
  if (err instanceof ApiError) {
    if (err.code === 'CURRENT_PASSWORD_INCORRECT') {
      fields[currentField] = messageForError(err);
      return { fields, notice: null };
    }
    for (const f of err.errors) {
      if (knownFields.includes(f.field)) fields[f.field] ??= messageForFieldError(f);
    }
    if (Object.keys(fields).length > 0) return { fields, notice: null };
  }
  return { fields, notice: messageForError(err) };
}

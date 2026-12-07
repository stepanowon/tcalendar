import { messages } from '@/shared/messages';
import type { LoginDone } from './safeNext';

const notices: Record<LoginDone, string> = {
  verified: messages.signupVerified,
  reset: messages.passwordResetDone,
  withdrawn: messages.withdrawalDone,
  required: messages.loginRequired,
};

/** `?done=` 값에 맞는 결과 안내 한 줄(SCR-01 ⑧). 모르는 값이면 null. */
export function loginNotice(done: string | null | undefined): string | null {
  if (!done || !Object.hasOwn(notices, done)) return null;
  return notices[done as LoginDone];
}

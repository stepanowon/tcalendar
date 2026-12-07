import { z } from 'zod';
import { messages } from '@/shared/messages';
import { signupMessages } from './signupSchema';

/** SCR-05 ①: 빈 값만 검사한다. 형식 오류는 안내하지 않는다(Q-82, BR-52). */
export const passwordResetRequestSchema = z.object({
  loginIdOrEmail: z.string().trim().min(1, messages.required),
});
export type PasswordResetRequestValues = z.infer<typeof passwordResetRequestSchema>;

/**
 * SCR-06 ①: 8~64자, 영문자와 숫자 각 1자 이상(SCR-02 ③과 같은 규칙, Q-80).
 * 로그인 식별자와 같은지는 식별자를 모르는 화면이 검사할 수 없으므로 서버(422)가 판정한다.
 */
export const newPasswordSchema = z.object({
  newPassword: z
    .string()
    .min(1, messages.required)
    .refine(
      (v) => v === '' || (v.length >= 8 && v.length <= 64 && /[A-Za-z]/.test(v) && /[0-9]/.test(v)),
      signupMessages.passwordInvalid,
    ),
});
export type NewPasswordValues = z.infer<typeof newPasswordSchema>;

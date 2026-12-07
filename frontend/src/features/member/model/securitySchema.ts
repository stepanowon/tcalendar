// SCR-17 입력 검증(와이어프레임 5.17절). 새 비밀번호 규칙은 SCR-02 ③과 같다(Q-80).
// features/auth의 스키마는 기능 간 의존 허용표(8-project-principle 3.2절)에 없어 가져오지 않고 같은 규칙을 여기에 둔다.
import type { FieldValues, Resolver, ResolverResult } from 'react-hook-form';
import { z } from 'zod';
import { messages } from '@/shared/messages';
import { securityLabels } from '../labels';

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const passwordRule = z
  .string()
  .min(1, messages.required)
  .refine(
    (v) => v === '' || (v.length >= 8 && v.length <= 64 && /[A-Za-z]/.test(v) && /[0-9]/.test(v)),
    securityLabels.passwordInvalid,
  );

/** 비밀번호 변경(EP-22). 현재 비밀번호는 빈 값만 검사한다(서버가 맞는지 판정) */
export const changePasswordSchema = z.object({
  currentPassword: z.string().min(1, messages.required),
  newPassword: passwordRule,
});
export type ChangePasswordValues = z.infer<typeof changePasswordSchema>;

/** 이메일 변경 요청(EP-23). 형식은 Q-104(254자 이하, 가입과 같은 형태) */
export const emailChangeSchema = z.object({
  newEmail: z
    .string()
    .trim()
    .min(1, messages.required)
    .refine((v) => v === '' || v.length <= 254, securityLabels.emailTooLong)
    .refine(
      (v) => v === '' || v.length > 254 || EMAIL_PATTERN.test(v),
      securityLabels.emailInvalid,
    ),
  currentPassword: z.string().min(1, messages.required),
});
export type EmailChangeValues = z.infer<typeof emailChangeSchema>;

/** 탈퇴 비밀번호 재확인(EP-24) */
export const withdrawalSchema = z.object({ password: z.string().min(1, messages.required) });

/** React Hook Form용 Zod 해석기. 필드마다 첫 오류만 둔다 */
export function schemaResolver<T extends FieldValues>(schema: z.ZodType<T>): Resolver<T> {
  return (values): ResolverResult<T> => {
    const parsed = schema.safeParse(values);
    if (parsed.success) return { values: parsed.data, errors: {} };
    const errors: Record<string, { type: string; message: string }> = {};
    for (const issue of parsed.error.issues) {
      const key = String(issue.path[0]);
      errors[key] ??= { type: 'validation', message: issue.message };
    }
    return { values: {}, errors } as ResolverResult<T>;
  };
}

// 회원 정보 수정 검증(BR-03, Q-85): 표시 이름은 앞뒤 공백 제거 후 1~30 코드 포인트.
import type { Resolver, ResolverResult } from 'react-hook-form';
import { z } from 'zod';
import { codePointLength } from '@/shared/lib';
import { messages } from '@/shared/messages';
import { memberLabels } from '../labels';

export const DISPLAY_NAME_MAX = 30;

export const profileSchema = z.object({
  displayName: z
    .string()
    .trim()
    .min(1, memberLabels.displayNameLength)
    .refine((s) => codePointLength(s) <= DISPLAY_NAME_MAX, memberLabels.displayNameLength),
  timeZone: z.string().trim().min(1, messages.required),
});

export type ProfileValues = z.infer<typeof profileSchema>;

/** React Hook Form용 Zod 해석기. 통과하면 공백을 제거한 값을 준다 */
export const profileResolver: Resolver<ProfileValues> = (values): ResolverResult<ProfileValues> => {
  const parsed = profileSchema.safeParse(values);
  if (parsed.success) return { values: parsed.data, errors: {} };
  const errors: Record<string, { type: string; message: string }> = {};
  for (const issue of parsed.error.issues) {
    const key = String(issue.path[0]);
    errors[key] ??= { type: 'validation', message: issue.message };
  }
  return { values: {}, errors };
};

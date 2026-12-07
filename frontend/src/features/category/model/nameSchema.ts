// 카테고리 이름 검증(BR-13, Q-85): 앞뒤 공백을 제거한 뒤 1~20 코드 포인트.
import type { Resolver, ResolverResult } from 'react-hook-form';
import { z } from 'zod';
import { codePointLength } from '@/shared/lib';
import { messages } from '@/shared/messages';
import { categoryLabels } from '../labels';

export const NAME_MAX = 20;

export const nameSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, messages.categoryNameRequired)
    .refine((s) => codePointLength(s) <= NAME_MAX, categoryLabels.nameLength),
});

export type NameValues = z.infer<typeof nameSchema>;

/** React Hook Form용 Zod 해석기(첫 오류만 이름 입력 아래에 보인다). 통과하면 공백을 제거한 값을 준다. */
export const nameResolver: Resolver<NameValues> = (values): ResolverResult<NameValues> => {
  const parsed = nameSchema.safeParse(values);
  if (parsed.success) return { values: parsed.data, errors: {} };
  const message = parsed.error.issues[0]?.message ?? categoryLabels.nameLength;
  return { values: {}, errors: { name: { type: 'validation', message } } };
};

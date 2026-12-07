import { z } from 'zod';
import { messages } from '@/shared/messages';

/** 필수만 검사한다. 형식·길이는 검사하지 않는다(존재 여부 비노출, Q-82, EP-01). */
export const loginSchema = z.object({
  loginId: z.string().trim().min(1, messages.loginIdRequired),
  password: z.string().min(1, messages.required),
});

export type LoginValues = z.infer<typeof loginSchema>;

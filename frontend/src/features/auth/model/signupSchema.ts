import { z } from 'zod';
import { messages } from '@/shared/messages';

// SCR-02 입력 규칙(와이어프레임 5.2절 ①~⑤). 문구는 입력 바로 아래에 규칙을 글자로 쓴다(6.5절).
export const signupRules = {
  loginId: '4~20자, 영문 소문자, 숫자, 밑줄(_)',
  password: '8~64자, 영문자와 숫자를 각각 1자 이상',
  displayNameMax: 30,
} as const;

const LOGIN_ID_PATTERN = /^[a-z0-9_]{4,20}$/;
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const codePoints = (s: string) => Array.from(s).length;

export const signupMessages = {
  loginIdInvalid: '로그인 식별자는 4~20자, 영문 소문자, 숫자, 밑줄(_)만 쓸 수 있습니다.',
  emailInvalid: '이메일 형식을 확인해 주세요.',
  emailTooLong: '이메일은 254자 이하로 입력해 주세요.',
  passwordInvalid: '비밀번호는 8~64자, 영문자와 숫자를 각각 1자 이상 입력해 주세요.',
  passwordSameAsLoginId: '비밀번호는 로그인 식별자와 같을 수 없습니다.',
  displayNameRange: '표시 이름은 1~30자로 입력해 주세요.',
} as const;

export const signupSchema = z
  .object({
    loginId: z
      .string()
      .trim()
      .min(1, messages.loginIdRequired)
      .refine((v) => v === '' || LOGIN_ID_PATTERN.test(v), signupMessages.loginIdInvalid),
    email: z
      .string()
      .trim()
      .min(1, messages.required)
      .refine((v) => v === '' || v.length <= 254, signupMessages.emailTooLong)
      .refine(
        (v) => v === '' || v.length > 254 || EMAIL_PATTERN.test(v),
        signupMessages.emailInvalid,
      ),
    password: z
      .string()
      .min(1, messages.required)
      .refine(
        (v) =>
          v === '' || (v.length >= 8 && v.length <= 64 && /[A-Za-z]/.test(v) && /[0-9]/.test(v)),
        signupMessages.passwordInvalid,
      ),
    displayName: z
      .string()
      .trim()
      .min(1, messages.required)
      .refine((v) => codePoints(v) <= signupRules.displayNameMax, signupMessages.displayNameRange),
  })
  .refine((v) => v.password === '' || v.password !== v.loginId, {
    path: ['password'],
    message: signupMessages.passwordSameAsLoginId,
  });

export type SignupValues = z.infer<typeof signupSchema>;
export { codePoints };

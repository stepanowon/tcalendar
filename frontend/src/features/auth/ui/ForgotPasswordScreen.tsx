'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useForm } from 'react-hook-form';
import { Button, InlineMessage, TextField } from '@/shared/ui';
import { messages } from '@/shared/messages';
import {
  passwordResetRequestSchema,
  type PasswordResetRequestValues,
} from '../model/passwordResetSchema';
import { useRequestPasswordReset } from '../model/useRequestPasswordReset';

/** 결과 안내 ③의 덧붙이는 한 줄(와이어프레임 5.5절 ③) */
export const PASSWORD_RESET_RETRY_HINT = '메일이 오지 않으면 잠시 뒤 다시 요청해 주세요.';

/** SCR-05 비밀번호 재설정 요청 화면 본문(UC-24, FR-09). 결과 안내는 항상 같다(BR-52, AC-74). */
export function ForgotPasswordScreen() {
  const { request, pending, state } = useRequestPasswordReset();
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<PasswordResetRequestValues>({
    resolver: zodResolver(passwordResetRequestSchema),
    defaultValues: { loginIdOrEmail: '' },
  });

  const onSubmit = handleSubmit(async (values) => {
    const result = await request(values.loginIdOrEmail);
    // 결과가 나오면 입력을 비우고 입력값을 되풀이해 보여 주지 않는다
    if (result === 'done') reset({ loginIdOrEmail: '' });
  });

  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-xl font-bold text-text-primary">비밀번호 재설정</h1>
      <form
        method="post"
        onSubmit={(e) => void onSubmit(e)}
        noValidate
        className="flex flex-col gap-4"
      >
        <TextField
          label="로그인 식별자 또는 이메일"
          id="forgot-loginIdOrEmail"
          required
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          readOnly={pending}
          error={errors.loginIdOrEmail?.message}
          {...register('loginIdOrEmail')}
        />
        <Button
          type="submit"
          variant="primary"
          size="lg"
          pending={pending}
          pendingLabel="보내는 중"
        >
          재설정 링크 보내기
        </Button>
        {state === 'done' ? (
          <InlineMessage kind="info">
            {messages.passwordResetRequested} {PASSWORD_RESET_RETRY_HINT}
          </InlineMessage>
        ) : null}
        {state === 'network-error' ? (
          <InlineMessage kind="error">{messages.passwordResetNetworkError}</InlineMessage>
        ) : null}
      </form>
      <Link href="/login" className="text-sm text-text-link underline">
        로그인으로 돌아가기
      </Link>
    </div>
  );
}

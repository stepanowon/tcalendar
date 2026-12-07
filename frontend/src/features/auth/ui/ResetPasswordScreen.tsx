'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import { Button, ErrorSummary, InlineMessage, Loading, TextField, focusField } from '@/shared/ui';
import { messages } from '@/shared/messages';
import { newPasswordSchema, type NewPasswordValues } from '../model/passwordResetSchema';
import { signupRules } from '../model/signupSchema';
import { usePasswordReset } from '../model/usePasswordReset';

const PASSWORD_ID = 'reset-newPassword';
/** 상태 B ⑤의 보충 문구(와이어프레임 5.6절) */
export const RESET_LINK_NOTE = '재설정 링크는 30분 동안만 유효하고 한 번만 쓸 수 있습니다.';

/**
 * SCR-06 새 비밀번호 설정 화면 본문(UC-24, FR-09).
 * 열 때 EP-15로 링크를 확인해 쓸 수 없으면 상태 B(AC-75), 쓸 수 있으면 상태 A 입력(AC-77).
 */
export function ResetPasswordScreen() {
  const { status, checkError, recheck, submit, pending, fieldError, formError } =
    usePasswordReset();
  const [showPassword, setShowPassword] = useState(false);
  const formErrorRef = useRef<HTMLDivElement>(null);
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<NewPasswordValues>({
    resolver: zodResolver(newPasswordSchema),
    defaultValues: { newPassword: '' },
  });
  const message = errors.newPassword?.message ?? fieldError ?? undefined;

  useEffect(() => {
    if (fieldError) focusField(PASSWORD_ID);
  }, [fieldError]);
  useEffect(() => {
    if (formError) formErrorRef.current?.focus();
  }, [formError]);

  if (status === 'checking') return <Loading />;

  if (status === 'invalid') {
    return (
      <div className="flex flex-col gap-4">
        <h1 className="text-xl font-bold text-text-primary">새 비밀번호 설정</h1>
        <InlineMessage kind="error">
          {messages.linkInvalid} {RESET_LINK_NOTE}
        </InlineMessage>
        <div>
          <Link
            href="/forgot-password"
            className="inline-flex h-(--size-control-lg) items-center justify-center rounded-md border border-accent bg-accent px-4 text-control text-text-inverse hover:border-accent-hover hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            재설정 다시 요청
          </Link>
        </div>
      </div>
    );
  }

  if (status === 'error') {
    return (
      <div className="flex flex-col gap-4">
        <h1 className="text-xl font-bold text-text-primary">새 비밀번호 설정</h1>
        <InlineMessage
          kind="error"
          action={
            <Button variant="text" onClick={recheck}>
              {messages.retry}
            </Button>
          }
        >
          {checkError}
        </InlineMessage>
      </div>
    );
  }

  const onSubmit = handleSubmit(async (values) => {
    await submit(values.newPassword);
  });

  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-xl font-bold text-text-primary">새 비밀번호 설정</h1>
      <form
        method="post"
        onSubmit={(e) => void onSubmit(e)}
        noValidate
        className="flex flex-col gap-4"
      >
        <ErrorSummary
          errors={message ? [{ inputId: PASSWORD_ID, label: '새 비밀번호', message }] : []}
        />
        {formError ? (
          <div ref={formErrorRef} tabIndex={-1} className="outline-none">
            <InlineMessage kind="error">{formError}</InlineMessage>
          </div>
        ) : null}
        <div className="flex items-start gap-2">
          <div className="min-w-0 flex-1">
            <TextField
              label="새 비밀번호"
              id={PASSWORD_ID}
              type={showPassword ? 'text' : 'password'}
              required
              autoComplete="new-password"
              readOnly={pending}
              hint={signupRules.password}
              error={message}
              {...register('newPassword')}
            />
          </div>
          <Button variant="text" onClick={() => setShowPassword((v) => !v)} className="mt-6">
            {showPassword ? '숨기기' : '보기'}
          </Button>
        </div>
        <Button type="submit" variant="primary" size="lg" pending={pending} pendingLabel="변경 중">
          비밀번호 변경
        </Button>
      </form>
    </div>
  );
}

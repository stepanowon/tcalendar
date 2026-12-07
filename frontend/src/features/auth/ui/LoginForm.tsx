'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import { Button, ErrorSummary, InlineMessage, TextField, type ErrorSummaryItem } from '@/shared/ui';
import { loginSchema, type LoginValues } from '../model/loginSchema';
import { useLogin } from '../model/useLogin';

const LABELS = { loginId: '로그인 식별자', password: '비밀번호' } as const;

/** SCR-01 로그인 폼(UC-02). 식별자·비밀번호 필수만 검사하고, 실패하면 식별자는 두고 비밀번호는 비운다. */
export function LoginForm({ next }: { next?: string | null }) {
  const { login, pending, error } = useLogin(next);
  const [showPassword, setShowPassword] = useState(false);
  const errorRef = useRef<HTMLDivElement>(null);
  const {
    register,
    handleSubmit,
    resetField,
    formState: { errors },
  } = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { loginId: '', password: '' },
  });

  // 실패 뒤 비밀번호를 비우고 포커스를 오류 안내로 옮긴다
  useEffect(() => {
    if (!error) return;
    resetField('password', { defaultValue: '' });
    errorRef.current?.focus();
  }, [error, resetField]);

  const onSubmit = handleSubmit(async (values) => {
    await login(values);
  });

  const summary: ErrorSummaryItem[] = (['loginId', 'password'] as const).flatMap((k) =>
    errors[k]?.message
      ? [{ inputId: `login-${k}`, label: LABELS[k], message: errors[k].message }]
      : [],
  );

  return (
    <form
      method="post"
      onSubmit={(e) => void onSubmit(e)}
      noValidate
      className="flex flex-col gap-4"
    >
      <ErrorSummary errors={summary} />
      <TextField
        label={LABELS.loginId}
        id="login-loginId"
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
        readOnly={pending}
        error={errors.loginId?.message}
        {...register('loginId')}
      />
      <div className="flex items-end gap-2">
        <div className="min-w-0 flex-1">
          <TextField
            label={LABELS.password}
            id="login-password"
            type={showPassword ? 'text' : 'password'}
            autoComplete="current-password"
            readOnly={pending}
            error={errors.password?.message}
            {...register('password')}
          />
        </div>
        <Button variant="text" onClick={() => setShowPassword((v) => !v)} className="mb-px">
          {showPassword ? '숨기기' : '보기'}
        </Button>
      </div>
      {error ? (
        <div ref={errorRef} tabIndex={-1} className="outline-none">
          <InlineMessage kind="error">{error}</InlineMessage>
        </div>
      ) : null}
      <Button type="submit" variant="primary" size="lg" pending={pending} pendingLabel="로그인 중">
        로그인
      </Button>
      <div className="flex flex-wrap justify-between gap-2 text-sm">
        <Link href="/forgot-password" className="text-text-link underline">
          비밀번호를 잊으셨나요?
        </Link>
        <Link href="/signup" className="text-text-link underline">
          회원 가입
        </Link>
      </div>
    </form>
  );
}

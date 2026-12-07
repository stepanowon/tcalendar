'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Button, InlineMessage, TextField } from '@/shared/ui';
import { messages } from '@/shared/messages';
import { loginSchema, type LoginValues } from '../model/loginSchema';
import { getPendingVerification } from '../model/pendingVerification';
import { useResendVerification } from '../model/useResendVerification';

/**
 * SCR-03 이메일 인증 안내(UC-01, UC-21, FR-08). 입력 이메일은 메모리 상태(Q-115)에서만 읽는다.
 * 상태가 없으면(새로고침, SCR-04에서 온 경우) 제목은 "이메일 인증이 필요합니다", ②·③ 줄은 숨기고 식별자 입력부터 보인다.
 */
export function VerificationScreen() {
  const [initial] = useState(() => getPendingVerification());
  const [email, setEmail] = useState(initial?.email || '');
  const { resend, pending, result, passwordError } = useResendVerification(setEmail);
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { loginId: initial?.loginId ?? '', password: '' },
  });

  const title =
    initial?.source === 'signup' ? '인증 메일을 보냈습니다' : '이메일 인증이 필요합니다';
  const onSubmit = handleSubmit(async (values) => {
    await resend(values);
  });

  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-xl font-bold text-text-primary">{title}</h1>

      {email ? (
        <>
          <p className="text-sm text-text-secondary">
            입력하신 이메일:{' '}
            <strong className="break-all font-bold text-text-primary">{email}</strong>
          </p>
          <div className="flex flex-col gap-1 text-sm text-text-primary">
            <p>메일의 링크를 24시간 안에 열어 인증을 마쳐 주세요.</p>
            <p>주소가 틀렸다면 다른 로그인 식별자로 다시 가입해 주세요.</p>
            <p>이 식별자는 가입 후 7일이 지나면 다시 쓸 수 있습니다.</p>
          </div>
          <div>
            <Link
              href="/signup"
              className="inline-flex h-(--size-control-md) items-center rounded-md border border-border-input px-4 text-control text-text-primary"
            >
              회원 가입
            </Link>
          </div>
        </>
      ) : null}

      <form
        method="post"
        onSubmit={(e) => void onSubmit(e)}
        noValidate
        className="flex flex-col gap-4"
      >
        <h2 className="text-base font-bold text-text-primary">메일이 오지 않나요?</h2>
        <TextField
          label="로그인 식별자"
          id="resend-loginId"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          readOnly={pending || Boolean(initial?.loginId)}
          error={errors.loginId?.message}
          {...register('loginId')}
        />
        <TextField
          label="비밀번호"
          id="resend-password"
          type="password"
          autoComplete="current-password"
          readOnly={pending}
          error={errors.password?.message ?? passwordError ?? undefined}
          {...register('password')}
        />
        <Button
          type="submit"
          variant="primary"
          size="lg"
          pending={pending}
          pendingLabel="보내는 중"
        >
          인증 메일 다시 보내기
        </Button>
        {result.kind === 'sent' ? (
          <InlineMessage kind="info">{messages.verificationMailResent}</InlineMessage>
        ) : null}
        {result.kind === 'already-verified' ? (
          <InlineMessage
            kind="info"
            action={
              <Link href="/login" className="text-text-link underline">
                로그인
              </Link>
            }
          >
            {result.message}
          </InlineMessage>
        ) : null}
        {result.kind === 'error' ? (
          <InlineMessage kind="error">{result.message}</InlineMessage>
        ) : null}
      </form>

      <Link href="/login" className="text-sm text-text-link underline">
        로그인으로 돌아가기
      </Link>
    </div>
  );
}

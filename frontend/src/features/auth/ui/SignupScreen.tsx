'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import Link from 'next/link';
import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import {
  Button,
  ErrorSummary,
  InlineMessage,
  TextField,
  focusField,
  type ErrorSummaryItem,
} from '@/shared/ui';
import { codePoints, signupRules, signupSchema, type SignupValues } from '../model/signupSchema';
import { SIGNUP_FIELDS, detectTimeZone, useSignup, type SignupField } from '../model/useSignup';

const LABELS: Record<SignupField, string> = {
  loginId: '로그인 식별자',
  email: '이메일',
  password: '비밀번호',
  displayName: '표시 이름',
};
const inputId = (k: SignupField) => `signup-${k}`;

const subscribeNever = () => () => {};

/** ⑥ 시간대 안내(입력 칸이 아니다). 얻지 못하면 UTC 안내로 바뀐다(BR-04, Q-69). */
function TimeZoneNotice() {
  // 서버 렌더에서는 null, 브라우저에서는 감지값(하이드레이션 불일치 방지)
  const zone = useSyncExternalStore(subscribeNever, detectTimeZone, () => null);
  if (zone === null) return null;
  return (
    <InlineMessage kind="info">
      {zone
        ? `시간대는 이 기기의 시간대(${zone})로 정해지며 가입 후 회원 정보에서 바꿀 수 있습니다.`
        : '시간대를 확인하지 못해 UTC로 정합니다. 가입 후 회원 정보에서 바꿔 주세요.'}
    </InlineMessage>
  );
}

/** SCR-02 회원 가입 화면 본문(UC-01, FR-01). */
export function SignupScreen() {
  const { signup, pending, formError, fieldErrors } = useSignup();
  const [showPassword, setShowPassword] = useState(false);
  const formErrorRef = useRef<HTMLDivElement>(null);
  const {
    register,
    handleSubmit,
    control,
    formState: { errors },
  } = useForm<SignupValues>({
    resolver: zodResolver(signupSchema),
    defaultValues: { loginId: '', email: '', password: '', displayName: '' },
  });

  const message = (k: SignupField) => errors[k]?.message ?? fieldErrors[k];

  // 서버가 거부한 입력은 첫 오류로 포커스를 옮긴다(입력값은 유지)
  useEffect(() => {
    const first = SIGNUP_FIELDS.find((k) => fieldErrors[k]);
    if (first) focusField(inputId(first));
  }, [fieldErrors]);
  useEffect(() => {
    if (formError) formErrorRef.current?.focus();
  }, [formError]);

  const onSubmit = handleSubmit(async (values) => {
    await signup(values);
  });

  const summary: ErrorSummaryItem[] = SIGNUP_FIELDS.flatMap((k) => {
    const m = message(k);
    return m ? [{ inputId: inputId(k), label: LABELS[k], message: m }] : [];
  });
  const nameLength = codePoints(useWatch({ control, name: 'displayName' }).trim());

  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-xl font-bold text-text-primary">회원 가입</h1>
      <form
        method="post"
        onSubmit={(e) => void onSubmit(e)}
        noValidate
        className="flex flex-col gap-4"
      >
        <ErrorSummary errors={summary} />
        {formError ? (
          <div ref={formErrorRef} tabIndex={-1} className="outline-none">
            <InlineMessage kind="error">{formError}</InlineMessage>
          </div>
        ) : null}
        <TextField
          label={LABELS.loginId}
          id={inputId('loginId')}
          required
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          readOnly={pending}
          hint={signupRules.loginId}
          error={message('loginId')}
          {...register('loginId')}
        />
        <TextField
          label={LABELS.email}
          id={inputId('email')}
          type="email"
          required
          autoComplete="email"
          autoCapitalize="none"
          spellCheck={false}
          readOnly={pending}
          error={message('email')}
          {...register('email')}
        />
        <div className="flex items-start gap-2">
          <div className="min-w-0 flex-1">
            <TextField
              label={LABELS.password}
              id={inputId('password')}
              type={showPassword ? 'text' : 'password'}
              required
              autoComplete="new-password"
              readOnly={pending}
              hint={signupRules.password}
              error={message('password')}
              {...register('password')}
            />
          </div>
          <Button variant="text" onClick={() => setShowPassword((v) => !v)} className="mt-6">
            {showPassword ? '숨기기' : '보기'}
          </Button>
        </div>
        <TextField
          label={LABELS.displayName}
          id={inputId('displayName')}
          required
          autoComplete="nickname"
          readOnly={pending}
          hint={`1~${signupRules.displayNameMax}자 (${nameLength}/${signupRules.displayNameMax})`}
          error={message('displayName')}
          {...register('displayName')}
        />
        <TimeZoneNotice />
        <Button type="submit" variant="primary" size="lg" pending={pending} pendingLabel="가입 중">
          가입하기
        </Button>
        <p className="text-sm">
          이미 계정이 있나요?{' '}
          <Link href="/login" className="text-text-link underline">
            로그인
          </Link>
        </p>
      </form>
    </div>
  );
}

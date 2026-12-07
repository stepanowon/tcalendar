'use client';

import { useSearchParams } from 'next/navigation';
import { InlineMessage } from '@/shared/ui';
import { loginNotice } from '../model/loginNotice';
import { safeNextPath } from '../model/safeNext';
import { LoginForm } from './LoginForm';

/** SCR-01 로그인 화면 본문: 결과 안내 한 줄(⑧), 제목, 폼. `?next=`와 `?done=`을 읽는다. */
export function LoginScreen() {
  const params = useSearchParams();
  const notice = loginNotice(params.get('done'));
  return (
    <div className="flex flex-col gap-4">
      {notice ? <InlineMessage kind="info">{notice}</InlineMessage> : null}
      <h1 className="text-xl font-bold text-text-primary">로그인</h1>
      <LoginForm next={safeNextPath(params.get('next'))} />
    </div>
  );
}

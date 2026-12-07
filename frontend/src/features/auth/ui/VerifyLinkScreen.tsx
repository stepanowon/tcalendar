'use client';

import Link from 'next/link';
import { useSession } from '@/shared/api';
import { messages } from '@/shared/messages';
import { Button, InlineMessage, Loading } from '@/shared/ui';
import { useLinkVerification, type VerificationKind } from '../model/useLinkVerification';

/** 상태 B ③의 보충 문구(와이어프레임 5.4절) */
export const VERIFY_LINK_NOTE =
  '인증 링크는 발급 후 24시간 동안만 유효하고 한 번만 쓸 수 있습니다.';
/** 상태 A' ①의 성공 문구(와이어프레임 5.4절) */
export const EMAIL_CHANGED_MESSAGE = '이메일이 변경되었습니다.';
/** 상태 C ⑤ */
export const VERIFY_CHECKING_LABEL = '이메일을 확인하는 중입니다...';

const linkClass =
  'inline-flex h-(--size-control-lg) items-center justify-center rounded-md border border-accent bg-accent px-4 text-control text-text-inverse hover:border-accent-hover hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

/**
 * SCR-04 인증 링크 확인 화면 본문(UC-21, UC-23, FR-08).
 * `signup`(`/verify-email`)은 성공하면 로그인 화면으로 가고, `email-change`(`/verify-email-change`)는 결과를 보인다.
 */
export function VerifyLinkScreen({ kind }: { kind: VerificationKind }) {
  const { status, error, retry } = useLinkVerification(kind);
  const loggedIn = useSession() !== null;
  const title = kind === 'signup' ? '이메일 인증' : '이메일 변경 확인';

  let body;
  if (status === 'checking' || (status === 'success' && kind === 'signup')) {
    body = <Loading lines={1} label={VERIFY_CHECKING_LABEL} />;
  } else if (status === 'success') {
    // 상태 A': 로그인 상태이면 회원 정보(SCR-16)로, 아니면 로그인으로
    body = (
      <>
        <InlineMessage kind="success">{EMAIL_CHANGED_MESSAGE}</InlineMessage>
        <div>
          {loggedIn ? (
            <Link href="/account" className={linkClass}>
              회원 정보로
            </Link>
          ) : (
            <Link href="/login" className={linkClass}>
              로그인
            </Link>
          )}
        </div>
      </>
    );
  } else if (status === 'invalid') {
    body = (
      <>
        <InlineMessage kind="error">
          {messages.linkInvalid} {VERIFY_LINK_NOTE}
        </InlineMessage>
        <div>
          {kind === 'signup' ? (
            <Link href="/resend-verification" className={linkClass}>
              인증 메일 다시 받기
            </Link>
          ) : (
            <Link href={loggedIn ? '/account/security' : '/login'} className={linkClass}>
              회원 정보에서 다시 요청
            </Link>
          )}
        </div>
      </>
    );
  } else {
    body = (
      <InlineMessage
        kind="error"
        action={
          <Button variant="text" onClick={retry}>
            {messages.retry}
          </Button>
        }
      >
        {error}
      </InlineMessage>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-xl font-bold text-text-primary">{title}</h1>
      {body}
    </div>
  );
}

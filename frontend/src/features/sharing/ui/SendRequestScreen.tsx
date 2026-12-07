'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useState, type FormEvent } from 'react';
import { ApiError } from '@/shared/api';
import { messageForError, messageForFieldError, messages } from '@/shared/messages';
import { Button, TextField, useToast } from '@/shared/ui';
import { useCreateShareRequest, useFindShareTarget } from '../hooks/useSharing';
import { requestFormLabels, requestSentMessage } from '../labels';
import { MESSAGE_MAX, checkMessage } from '../model/requestMessage';
import { formatDateTime } from '../model/time';
import { MessageField } from './MessageField';

type Found = { loginId: string; displayName: string };

const linkButton =
  'inline-flex h-(--size-control-md) min-w-(--size-touch) items-center justify-center rounded-md border border-border-input bg-bg-surface px-3 text-control font-medium text-text-primary hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

/**
 * SCR-12 공유 요청 보내기(와이어프레임 5.12절). 로그인 식별자 정확 일치로 상대를 찾고(EP-60),
 * 메시지(1~200자)와 함께 요청한다(EP-61). 실패해도 입력은 지우지 않는다(NFR-51).
 */
export function SendRequestScreen() {
  const router = useRouter();
  const toast = useToast();
  const find = useFindShareTarget();
  const create = useCreateShareRequest();

  const [loginId, setLoginId] = useState('');
  const [found, setFound] = useState<Found | null>(null);
  const [findError, setFindError] = useState<string | undefined>();
  const [message, setMessage] = useState('');
  const [touched, setTouched] = useState(false);
  const [sendError, setSendError] = useState<string | undefined>();

  const check = checkMessage(message);
  // 비어 있는 상태는 입력을 떠난 뒤에, 너무 긴 상태는 바로 알린다
  const clientError =
    check.error && (touched || check.length > MESSAGE_MAX) ? check.error : undefined;
  const messageError = sendError ?? clientError;

  const changeLoginId = (value: string) => {
    setLoginId(value);
    // 입력이 바뀌면 찾은 사용자와 이전 결과 안내를 다시 숨긴다(5.12절 ②)
    setFound(null);
    setFindError(undefined);
    setSendError(undefined);
  };

  const submitFind = async (e: FormEvent) => {
    e.preventDefault();
    const id = loginId.trim();
    if (!id) {
      setFindError(messages.loginIdRequired);
      return;
    }
    setFound(null);
    setFindError(undefined);
    try {
      const target = await find.mutateAsync(id);
      setFound({ loginId: id, displayName: target.displayName });
    } catch (err) {
      // 없음·탈퇴·인증 대기·부분 입력·이메일 입력은 같은 문구다(BR-30, AC-51)
      setFindError(messageForError(err));
    }
  };

  const submitSend = async (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (!found || check.error) return;
    setSendError(undefined);
    setFindError(undefined);
    try {
      const created = await create.mutateAsync({
        sharerLoginId: found.loginId,
        message: check.value,
      });
      toast.success(requestSentMessage(formatDateTime(created.expiresAt)));
      router.push('/sharing/sent');
    } catch (err) {
      if (err instanceof ApiError && err.code === 'RATE_LIMITED') {
        // 대상의 존재와 무관한 같은 문구를 ③ 자리에 보인다(Q-230)
        setFindError(messageForError(err));
        return;
      }
      const field =
        err instanceof ApiError ? err.errors.find((f) => f.field === 'message') : undefined;
      setSendError(field ? messageForFieldError(field) : messageForError(err));
    }
  };

  return (
    <div className="mx-auto w-full max-w-2xl space-y-6">
      <h1 className="text-xl font-semibold text-text-primary">{requestFormLabels.heading}</h1>

      <form method="post" onSubmit={(e) => void submitFind(e)} noValidate className="space-y-2">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <div className="min-w-0 flex-1">
            <TextField
              label={requestFormLabels.loginId}
              required
              value={loginId}
              onChange={(e) => changeLoginId(e.target.value)}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              hint={requestFormLabels.loginIdHint}
              error={findError}
            />
          </div>
          <Button type="submit" pending={find.isPending} pendingLabel={requestFormLabels.finding}>
            {requestFormLabels.find}
          </Button>
        </div>
      </form>

      {found ? (
        <form method="post" onSubmit={(e) => void submitSend(e)} noValidate className="space-y-4">
          <p className="wrap-anywhere text-body text-text-primary">
            {requestFormLabels.foundPrefix}{' '}
            <span className="font-semibold">{found.displayName}</span>
          </p>
          <MessageField
            value={message}
            count={check.length}
            error={messageError}
            onChange={setMessage}
            onBlur={() => setTouched(true)}
          />
          <div className="flex items-center justify-between gap-2">
            <Link href="/sharing/sent" className={linkButton}>
              {requestFormLabels.cancel}
            </Link>
            <Button
              type="submit"
              variant="primary"
              disabled={check.error !== undefined}
              pending={create.isPending}
              pendingLabel={requestFormLabels.sending}
            >
              {requestFormLabels.send}
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex justify-start">
          <Link href="/sharing/sent" className={linkButton}>
            {requestFormLabels.cancel}
          </Link>
        </div>
      )}
    </div>
  );
}

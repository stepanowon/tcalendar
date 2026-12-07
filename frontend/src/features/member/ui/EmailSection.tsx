'use client';

import { useEffect, useState } from 'react';
import { useForm } from 'react-hook-form';
import { messages } from '@/shared/messages';
import { Button, InlineMessage, TextField } from '@/shared/ui';
import { useRequestEmailChange } from '../hooks/useSecurity';
import { securityLabels } from '../labels';
import { placeSecurityError } from '../model/securityErrors';
import { emailChangeSchema, schemaResolver, type EmailChangeValues } from '../model/securitySchema';

const resolver = schemaResolver<EmailChangeValues>(emailChangeSchema);

/**
 * ⑤ 이메일 변경 요청(5.17절 ⑤). 응답은 새 주소의 사용 여부와 관계없이 같고, 변경 대기 여부와 새 주소는
 * 성공 뒤 어디에도 보이지 않는다(BR-54, AC-83). 접으면 현재 비밀번호만 비우고 새 주소는 유지한다(NFR-04).
 */
export function EmailSection({ open }: { open: boolean }) {
  const request = useRequestEmailChange();
  const [notice, setNotice] = useState<string | null>(null);
  const [sent, setSent] = useState(false);
  const {
    register,
    handleSubmit,
    setError,
    setValue,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<EmailChangeValues>({
    resolver,
    defaultValues: { newEmail: '', currentPassword: '' },
  });

  useEffect(() => {
    if (!open) setValue('currentPassword', '');
  }, [open, setValue]);

  const submit = handleSubmit(async (values) => {
    setNotice(null);
    setSent(false);
    try {
      await request.mutateAsync({
        newEmail: values.newEmail,
        currentPassword: values.currentPassword,
      });
      reset(); // 새 주소를 화면에 남기지 않는다
      setSent(true);
    } catch (err) {
      const placed = placeSecurityError(err, 'currentPassword', ['currentPassword', 'newEmail']);
      for (const [field, message] of Object.entries(placed.fields)) {
        setError(field as keyof EmailChangeValues, { type: 'server', message });
      }
      setNotice(placed.notice);
    }
  });

  return (
    <form method="post" onSubmit={(e) => void submit(e)} noValidate className="space-y-4">
      <TextField
        type="email"
        label={securityLabels.newEmail}
        required
        autoComplete="off"
        error={errors.newEmail?.message}
        {...register('newEmail')}
      />
      <TextField
        type="password"
        label={securityLabels.currentPassword}
        required
        autoComplete="current-password"
        error={errors.currentPassword?.message}
        {...register('currentPassword')}
      />
      {notice ? <InlineMessage kind="error">{notice}</InlineMessage> : null}
      {sent ? <InlineMessage kind="success">{messages.emailChangeRequested}</InlineMessage> : null}
      <Button
        type="submit"
        variant="primary"
        className="w-full sm:w-auto"
        pending={isSubmitting}
        pendingLabel={securityLabels.sendingVerification}
      >
        {securityLabels.sendVerification}
      </Button>
    </form>
  );
}

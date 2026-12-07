'use client';

import { useEffect, useState } from 'react';
import { useForm } from 'react-hook-form';
import { Button, InlineMessage, TextField, useToast } from '@/shared/ui';
import { useChangePassword } from '../hooks/useSecurity';
import { securityLabels } from '../labels';
import { placeSecurityError } from '../model/securityErrors';
import {
  changePasswordSchema,
  schemaResolver,
  type ChangePasswordValues,
} from '../model/securitySchema';

const resolver = schemaResolver<ChangePasswordValues>(changePasswordSchema);

/** ① 비밀번호 변경(5.17절 ①~④). 접으면 비밀번호 입력을 비운다 */
export function PasswordSection({ open }: { open: boolean }) {
  const toast = useToast();
  const change = useChangePassword();
  const [notice, setNotice] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<ChangePasswordValues>({
    resolver,
    defaultValues: { currentPassword: '', newPassword: '' },
  });

  // 접으면 입력과 오류 안내를 비운다(렌더 중 파생 상태 갱신)
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (!open) setNotice(null);
  }
  useEffect(() => {
    if (!open) reset();
  }, [open, reset]);

  const submit = handleSubmit(async (values) => {
    setNotice(null);
    try {
      await change.mutateAsync(values);
      reset();
      toast.success(securityLabels.passwordChanged);
    } catch (err) {
      const placed = placeSecurityError(err, 'currentPassword', ['currentPassword', 'newPassword']);
      for (const [field, message] of Object.entries(placed.fields)) {
        setError(field as keyof ChangePasswordValues, { type: 'server', message });
      }
      setNotice(placed.notice);
    }
  });

  return (
    <form method="post" onSubmit={(e) => void submit(e)} noValidate className="space-y-4">
      <TextField
        type="password"
        label={securityLabels.currentPassword}
        required
        autoComplete="current-password"
        error={errors.currentPassword?.message}
        {...register('currentPassword')}
      />
      <TextField
        type="password"
        label={securityLabels.newPassword}
        required
        autoComplete="new-password"
        hint={securityLabels.newPasswordHint}
        error={errors.newPassword?.message}
        {...register('newPassword')}
      />
      <InlineMessage kind="info">{securityLabels.passwordImpact}</InlineMessage>
      {notice ? <InlineMessage kind="error">{notice}</InlineMessage> : null}
      <Button
        type="submit"
        variant="primary"
        className="w-full sm:w-auto"
        pending={isSubmitting}
        pendingLabel={securityLabels.changingPassword}
      >
        {securityLabels.changePassword}
      </Button>
    </form>
  );
}

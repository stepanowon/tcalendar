'use client';

import { useId, useState } from 'react';
import { Button, ConfirmDialog, TextField } from '@/shared/ui';
import { messages } from '@/shared/messages';
import { useWithdraw } from '../hooks/useSecurity';
import { securityLabels } from '../labels';
import { placeSecurityError } from '../model/securityErrors';

/**
 * ⑥ 회원 탈퇴(5.17절 ⑥, 6.1절). 영향 안내와 `[ 회원 탈퇴 ]`만 있고 탈퇴는 확인 대화상자의 비밀번호 확인 뒤에만 실행된다(NFR-50, AC-10).
 * 비밀번호가 틀리거나 잠겨도 대화상자를 닫지 않고 입력을 유지하며 로그인은 그대로다(Q-180).
 */
export function WithdrawalSection() {
  const withdraw = useWithdraw();
  const inputId = useId();
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [notice, setNotice] = useState<string | undefined>();

  const close = () => {
    setOpen(false);
    setPassword('');
    setFieldError(undefined);
    setNotice(undefined);
  };

  const confirm = async () => {
    setNotice(undefined);
    if (password === '') {
      setFieldError(messages.required);
      return;
    }
    setFieldError(undefined);
    try {
      await withdraw.mutateAsync({ password });
    } catch (err) {
      const placed = placeSecurityError(err, 'password', ['password']);
      setFieldError(placed.fields.password);
      setNotice(placed.notice ?? undefined);
    }
  };

  return (
    <div className="space-y-4">
      <p className="text-body text-text-primary">{securityLabels.withdrawalImpactIntro}</p>
      <ul className="list-disc space-y-1 pl-5 text-body text-text-secondary">
        {securityLabels.withdrawalImpacts.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
      <Button variant="dangerOutline" className="w-full sm:w-auto" onClick={() => setOpen(true)}>
        {securityLabels.withdrawalStart}
      </Button>

      <ConfirmDialog
        open={open}
        title={securityLabels.withdrawalDialogTitle}
        confirmLabel={securityLabels.withdrawalConfirm}
        pendingLabel={securityLabels.withdrawing}
        pending={withdraw.isPending}
        error={notice}
        onConfirm={() => void confirm()}
        onCancel={close}
      >
        <p>{securityLabels.withdrawalImpactIntro}</p>
        <ul className="list-disc space-y-1 pl-5">
          {securityLabels.withdrawalImpacts.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
        <TextField
          id={inputId}
          type="password"
          label={securityLabels.withdrawalPassword}
          required
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={fieldError}
        />
      </ConfirmDialog>
    </div>
  );
}

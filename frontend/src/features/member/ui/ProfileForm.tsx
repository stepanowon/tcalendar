'use client';

import { useId } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { ApiError } from '@/shared/api';
import { codePointLength } from '@/shared/lib';
import { messageForError, messageForFieldError } from '@/shared/messages';
import { Button, InlineMessage, TextField, useToast } from '@/shared/ui';
import type { Member, UpdateMeRequest } from '../api/memberApi';
import { useUpdateMe } from '../hooks/useMember';
import { memberLabels } from '../labels';
import { browserTimeZone } from '../model/timeZoneNotice';
import { DISPLAY_NAME_MAX, profileResolver, type ProfileValues } from '../model/profileSchema';

/** 표시 이름·시간대 수정 폼(5.16절 ④⑤⑥⑦). 변경한 항목만 보내고, 실패해도 입력을 지우지 않는다(NFR-51). */
export function ProfileForm({ member, timeZones }: { member: Member; timeZones: string[] }) {
  const toast = useToast();
  const update = useUpdateMe();
  const listId = useId();
  const {
    register,
    handleSubmit,
    setError,
    setValue,
    reset,
    control,
    formState: { errors, isSubmitting },
  } = useForm<ProfileValues>({
    resolver: profileResolver,
    defaultValues: { displayName: member.displayName, timeZone: member.timeZone },
  });
  const nameLength = codePointLength(useWatch({ control, name: 'displayName' }));
  const deviceTimeZone = browserTimeZone();

  const submit = handleSubmit(async (values) => {
    const body: UpdateMeRequest = {};
    if (values.displayName !== member.displayName) body.displayName = values.displayName;
    if (values.timeZone !== member.timeZone) body.timeZone = values.timeZone;
    if (Object.keys(body).length === 0) {
      reset(values);
      toast.info(memberLabels.nothingChanged);
      return;
    }
    try {
      const saved = await update.mutateAsync(body);
      reset({ displayName: saved.displayName, timeZone: saved.timeZone });
      toast.success(memberLabels.saved);
    } catch (err) {
      const fields = err instanceof ApiError ? err.errors : [];
      let handled = false;
      for (const f of fields) {
        if (f.field === 'displayName' || f.field === 'timeZone') {
          setError(f.field, { type: 'server', message: messageForFieldError(f) });
          handled = true;
        }
      }
      if (!handled) toast.error(messageForError(err));
    }
  });

  return (
    <form method="post" onSubmit={(e) => void submit(e)} noValidate className="space-y-4">
      <TextField
        label={memberLabels.displayName}
        required
        autoComplete="off"
        error={errors.displayName?.message}
        hint={
          <span aria-live="off">
            {nameLength}/{DISPLAY_NAME_MAX}
          </span>
        }
        {...register('displayName')}
      />

      <div className="space-y-2">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <div className="min-w-0 flex-1">
            <TextField
              label={memberLabels.timeZone}
              autoComplete="off"
              spellCheck={false}
              list={listId}
              error={errors.timeZone?.message}
              {...register('timeZone')}
            />
            <datalist id={listId}>
              {timeZones.map((z) => (
                <option key={z} value={z} />
              ))}
            </datalist>
          </div>
          {deviceTimeZone ? (
            <Button
              onClick={() => setValue('timeZone', deviceTimeZone, { shouldDirty: true })}
              className="sm:mb-0"
            >
              {memberLabels.useDeviceTimeZone}
            </Button>
          ) : null}
        </div>
        <InlineMessage kind="info">{memberLabels.timeZoneNotice}</InlineMessage>
      </div>

      <Button
        type="submit"
        variant="primary"
        pending={isSubmitting}
        pendingLabel={memberLabels.saving}
      >
        {memberLabels.save}
      </Button>
    </form>
  );
}

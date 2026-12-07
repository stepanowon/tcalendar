'use client';

import { useId } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { ApiError } from '@/shared/api';
import { codePointLength } from '@/shared/lib';
import { messageForError, messageForFieldError } from '@/shared/messages';
import { Button, TextField } from '@/shared/ui';
import { categoryLabels } from '../labels';
import { NAME_MAX, nameResolver, type NameValues } from '../model/nameSchema';

/** 서버 오류를 이름 입력 아래 문구로 바꾼다. 이름과 무관한 오류면 undefined(호출 쪽이 토스트로 알린다). */
export function nameErrorFromServer(err: unknown): string | undefined {
  if (!(err instanceof ApiError)) return undefined;
  const field = err.errors.find((e) => e.field === 'name');
  if (field) return messageForFieldError(field);
  if (err.code === 'CATEGORY_NAME_DUPLICATE' || err.code === 'VALIDATION_FAILED') {
    return messageForError(err);
  }
  return undefined;
}

export type CategoryNameFormProps = {
  /** 입력 라벨 */
  label: string;
  /** 처음 값(수정 시 현재 이름) */
  initialName?: string;
  submitLabel: string;
  pendingLabel: string;
  /** 제출. 실패하면 throw한다. 이름 오류는 입력 아래에, 그 밖의 오류는 `onOtherError`로 넘긴다 */
  onSubmit: (name: string) => Promise<void>;
  onOtherError: (err: unknown) => void;
  /** 있으면 `[ 취소 ]`를 보인다(수정 모드) */
  onCancel?: () => void;
  /** 라벨을 시각적으로 숨긴다(수정 행) */
  hideLabel?: boolean;
  autoFocus?: boolean;
};

/** 추가·수정이 같이 쓰는 이름 입력 폼(와이어프레임 5.11절 ①·③·⑦). 오류가 나도 입력값을 지우지 않는다(NFR-51). */
export function CategoryNameForm({
  label,
  initialName = '',
  submitLabel,
  pendingLabel,
  onSubmit,
  onOtherError,
  onCancel,
  hideLabel = false,
  autoFocus = false,
}: CategoryNameFormProps) {
  const inputId = useId();
  const {
    register,
    handleSubmit,
    setError,
    reset,
    control,
    formState: { errors, isSubmitting },
  } = useForm<NameValues>({
    resolver: nameResolver,
    defaultValues: { name: initialName },
  });
  const length = codePointLength(useWatch({ control, name: 'name' }));

  const submit = handleSubmit(async ({ name }) => {
    try {
      await onSubmit(name);
      if (!onCancel) reset({ name: '' });
    } catch (err) {
      const message = nameErrorFromServer(err);
      if (message) setError('name', { type: 'server', message });
      else onOtherError(err);
    }
  });

  return (
    <form method="post" onSubmit={(e) => void submit(e)} noValidate className="space-y-2">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start">
        <div className="min-w-0 flex-1">
          <TextField
            id={inputId}
            label={hideLabel ? <span className="sr-only">{label}</span> : label}
            autoComplete="off"
            autoFocus={autoFocus}
            error={errors.name?.message}
            hint={
              <span aria-live="off">
                {length}/{NAME_MAX}
              </span>
            }
            {...register('name')}
          />
        </div>
        <div className={`flex gap-2 ${hideLabel ? '' : 'sm:pt-6'}`}>
          {onCancel ? (
            <Button onClick={onCancel} disabled={isSubmitting}>
              {categoryLabels.cancel}
            </Button>
          ) : null}
          <Button
            type="submit"
            variant="primary"
            pending={isSubmitting}
            pendingLabel={pendingLabel}
          >
            {submitLabel}
          </Button>
        </div>
      </div>
    </form>
  );
}

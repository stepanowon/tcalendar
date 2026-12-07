'use client';

import { zodResolver } from '@hookform/resolvers/zod';
import { useState } from 'react';
import { useForm, useWatch, type UseFormRegisterReturn } from 'react-hook-form';
import { ApiError } from '@/shared/api';
import { CategorySelect } from '@/features/category';
import { codePointLength } from '@/shared/lib';
import { messageForError, messages } from '@/shared/messages';
import {
  ErrorSummary,
  FieldError,
  InlineMessage,
  TextField,
  fieldErrorId,
  focusField,
  useToast,
  type ErrorSummaryItem,
} from '@/shared/ui';
import type { Recurrence, ScheduleInput } from '../api/scheduleApi';
import type { useSaveSchedule } from '../hooks/useSchedule';
import { useScheduleValidation } from '../hooks/useScheduleValidation';
import { scheduleLabels } from '../labels';
import { withoutFixedWeekday } from '../model/recurrence';
import { dstNotices, previewErrors } from '../model/validationNotice';
import {
  FORM_FIELDS,
  MEMO_MAX,
  TITLE_MAX,
  formFieldOf,
  isPreviewable,
  scheduleFieldMessage,
  scheduleSchema,
  toScheduleInput,
  type ScheduleField,
  type ScheduleFormValues,
} from '../model/scheduleSchema';

import { CompletionDeleteConfirm } from './CompletionDeleteConfirm';
import { RecurrenceFields } from './RecurrenceFields';
import { ScheduleNotices } from './ScheduleNotices';

export const SCHEDULE_FORM_ID = 'schedule-form';
const inputId = (k: ScheduleField) => `schedule-${k}`;

export type ScheduleFormProps = {
  /** 수정 모드면 true(카테고리 변경 안내) */
  isEdit?: boolean;
  /** 저장 요청(EP-41/EP-44). 오버레이가 쥐고 있어 저장 줄 버튼이 같은 상태를 본다 */
  save: ReturnType<typeof useSaveSchedule>;
  initialValues: ScheduleFormValues;
  /** 수정할 일정 id(EP-45 검증 호출 대상). 없으면 등록(EP-42) */
  scheduleId?: string | undefined;
  /** 수정 모드의 기존 반복 규칙. 있으면 "전체 단위로만 수정" 안내를 보인다(입력 값은 initialValues에 들어 있다) */
  recurrence?: Recurrence | null;
  /** 회원 시간대 이름. 시작 입력 아래에 항상 보인다 */
  timeZone: string;
  /** 저장에 성공했을 때(토스트는 이 폼이 띄운다) */
  onSaved: () => void;
};

/**
 * SCR-10 일정 등록·수정 폼 본문(와이어프레임 5.10절). 대화상자·시트와 저장 줄은 `ScheduleFormOverlay`가 맡는다.
 * 반복 입력(⑥~⑧), 입력 가까이의 일광 절약 시간 안내(⑪), 수정에서 지워질 완료 기록 삭제 확인(FE-15).
 * 시각 계산은 검증 전용 호출(EP-42/EP-45)의 서버 응답을 그대로 보이며 클라이언트에서 계산하지 않는다.
 */
export function ScheduleForm({
  isEdit = false,
  save,
  initialValues,
  scheduleId,
  recurrence = null,
  timeZone,
  onSaved,
}: ScheduleFormProps) {
  const toast = useToast();
  const [formError, setFormError] = useState<string | null>(null);
  const [previousStart, setPreviousStart] = useState(initialValues.startDate);
  // 지워질 완료 기록 수 확인(Q-154). 입력은 폼이 쥐고 있어 취소해도 그대로 남는다
  const [confirm, setConfirm] = useState<{
    count: number;
    input: ScheduleInput;
    changed: boolean;
  } | null>(null);
  const [checking, setChecking] = useState(false);
  const {
    register,
    handleSubmit,
    control,
    getValues,
    setValue,
    setError,
    formState: { errors },
  } = useForm<ScheduleFormValues>({
    resolver: zodResolver(scheduleSchema),
    defaultValues: initialValues,
  });
  const pending = save.isPending;

  const [title, memo, allDay, categoryId] = useWatch({
    control,
    name: ['title', 'memo', 'allDay', 'categoryId'],
  });

  const message = (k: ScheduleField) => errors[k]?.message;

  // 입력이 멈추면 서버에 검증을 물어 일광 절약 시간으로 정해질 시각을 입력 가까이에 안내한다(Q-112, Q-153)
  const watched = useWatch({ control });
  const previewInput = isPreviewable(watched as ScheduleFormValues)
    ? toScheduleInput(watched as ScheduleFormValues)
    : null;
  const { result: validation, validateNow } = useScheduleValidation(scheduleId, previewInput);
  const recurring = watched.recurrenceFrequency !== 'NONE';
  const timeNotices = [
    ...dstNotices(validation, { timeZone, recurring }),
    ...previewErrors(validation, 'period'),
  ];

  const showServerError = (err: unknown) => {
    const mapped: ScheduleField[] = [];
    const unmapped: string[] = [];
    if (err instanceof ApiError) {
      for (const e of err.errors) {
        const field = formFieldOf(e.field);
        if (field && !mapped.includes(field)) {
          mapped.push(field);
          setError(field, { type: 'server', message: scheduleFieldMessage(e) });
        } else if (!field) {
          unmapped.push(scheduleFieldMessage(e));
        }
      }
    }
    const first = FORM_FIELDS.find((k) => mapped.includes(k));
    if (first) focusField(inputId(first));
    // 입력 하나에 대응하지 않는 오류(요일, 회차 겹침 등)와 필드에 연결되지 않은 오류는 ⑩ 자리에 보인다. 입력값은 유지한다(NFR-51)
    if (!first || unmapped.length > 0) {
      setFormError(unmapped[0] ?? messageForError(err));
    }
  };

  /** 저장 요청. 저장 시점에 지워질 완료 기록 수가 확인한 수와 다르면(409) 새 수로 다시 확인받고 입력은 유지한다(Q-139, AC-89) */
  const persist = async (input: ScheduleInput) => {
    try {
      await save.mutateAsync(input);
    } catch (err) {
      setConfirm(null);
      if (err instanceof ApiError && err.code === 'COMPLETION_DELETION_CONFIRMATION_REQUIRED') {
        const count = err.extensions.clearedCompletionCount;
        if (typeof count === 'number' && count > 0) {
          const base: ScheduleInput = { ...input };
          delete base.confirmedClearedCompletionCount;
          setConfirm({
            count,
            input: base,
            changed: input.confirmedClearedCompletionCount !== undefined,
          });
          return;
        }
      }
      showServerError(err);
      return;
    }
    setConfirm(null);
    toast.success(scheduleLabels.saved);
    onSaved();
  };

  const onSubmit = handleSubmit(async (values) => {
    if (checking) return;
    setFormError(null);
    const input = toScheduleInput(values);
    if (scheduleId) {
      // 수정은 저장 직전에 지워질 완료 기록 수를 서버에 물어 있으면 먼저 확인받는다(AC-86). 물을 수 없으면 서버가 저장 때 판정한다
      setChecking(true);
      const result = await validateNow(input);
      setChecking(false);
      if (result && result.clearedCompletionCount > 0) {
        setConfirm({ count: result.clearedCompletionCount, input, changed: false });
        return;
      }
    }
    await persist(input);
  });

  const summary: ErrorSummaryItem[] = FORM_FIELDS.flatMap((k) => {
    const m = message(k);
    return m ? [{ inputId: inputId(k), label: scheduleLabels.fieldNames[k], message: m }] : [];
  });

  // 시작 일자를 바꾸면 종료 일자가 따라온다. 사용자가 따로 고른 더 늦은 종료일은 그대로 둔다
  const startDateField = register('startDate', {
    onChange: (e: { target: { value: string } }) => {
      const next = e.target.value;
      const end = getValues('endDate');
      if (next !== '' && (end === '' || end === previousStart || end < next)) {
        setValue('endDate', next);
      }
      // 새 시작일의 요일이 고정이 되므로 따로 고른 요일에서는 뺀다(Q-88)
      setValue('weekdays', withoutFixedWeekday(getValues('weekdays'), next));
      setPreviousStart(next);
    },
  });

  const lock = pending || checking;
  const showCategoryNotice =
    isEdit && categoryId !== undefined && categoryId !== initialValues.categoryId;

  return (
    <>
      <form
        method="post"
        id={SCHEDULE_FORM_ID}
        onSubmit={(e) => void onSubmit(e)}
        noValidate
        className="flex flex-col gap-4 py-1"
      >
        <ErrorSummary errors={summary} />
        {recurrence ? (
          <InlineMessage kind="info">{messages.recurringEditNotice}</InlineMessage>
        ) : null}

        <TextField
          label={scheduleLabels.title}
          id={inputId('title')}
          required
          data-autofocus=""
          autoComplete="off"
          readOnly={lock}
          hint={`${codePointLength(title.trim())}/${TITLE_MAX}`}
          error={message('title')}
          {...register('title')}
        />

        <div className="flex flex-col">
          <CategorySelect
            id={inputId('categoryId')}
            label={scheduleLabels.category}
            value={categoryId}
            disabled={lock}
            error={message('categoryId')}
            onChange={(id) => setValue('categoryId', id, { shouldDirty: true })}
          />
          {showCategoryNotice ? (
            <p className="mt-1 text-xs text-text-muted">{scheduleLabels.categoryChangeNotice}</p>
          ) : null}
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <TextField
            label={scheduleLabels.startDate}
            id={inputId('startDate')}
            type="date"
            required
            readOnly={lock}
            error={message('startDate')}
            {...startDateField}
          />
          {allDay ? null : (
            <TextField
              label={scheduleLabels.startTime}
              id={inputId('startTime')}
              inputMode="numeric"
              placeholder="HH:mm"
              maxLength={5}
              autoComplete="off"
              readOnly={lock}
              error={message('startTime')}
              {...register('startTime')}
            />
          )}
          <TextField
            label={scheduleLabels.endDate}
            id={inputId('endDate')}
            type="date"
            required
            readOnly={lock}
            error={message('endDate')}
            {...register('endDate')}
          />
          {allDay ? null : (
            <TextField
              label={scheduleLabels.endTime}
              id={inputId('endTime')}
              inputMode="numeric"
              placeholder="HH:mm"
              maxLength={5}
              autoComplete="off"
              readOnly={lock}
              error={message('endTime')}
              {...register('endTime')}
            />
          )}
        </div>

        <label className="flex min-h-(--size-touch) items-center gap-2 text-sm text-text-primary">
          <input
            type="checkbox"
            disabled={lock}
            className="size-5 accent-accent"
            {...register('allDay')}
          />
          {scheduleLabels.allDay}
        </label>
        <p className="-mt-2 flex items-center gap-1 text-xs text-text-muted">
          {scheduleLabels.timeZone(timeZone)}
        </p>

        <ScheduleNotices notices={timeNotices} />

        <RecurrenceFields
          control={control}
          register={register}
          setValue={setValue}
          disabled={lock}
          untilDateError={message('untilDate')}
          previewErrors={previewErrors(validation, 'recurrence').map((n) => n.text)}
        />

        <MemoField
          id={inputId('memo')}
          count={codePointLength(memo)}
          readOnly={lock}
          error={message('memo')}
          registration={register('memo')}
        />

        {formError ? <InlineMessage kind="error">{formError}</InlineMessage> : null}
      </form>
      <CompletionDeleteConfirm
        open={confirm !== null}
        count={confirm?.count ?? 0}
        changed={confirm?.changed ?? false}
        pending={pending}
        onConfirm={() => {
          if (confirm) {
            void persist({ ...confirm.input, confirmedClearedCompletionCount: confirm.count });
          }
        }}
        onCancel={() => setConfirm(null)}
      />
    </>
  );
}

function MemoField({
  id,
  count,
  readOnly,
  error,
  registration,
}: {
  id: string;
  count: number;
  readOnly: boolean;
  error: string | undefined;
  registration: UseFormRegisterReturn;
}) {
  return (
    <div className="flex flex-col">
      <label
        htmlFor={id}
        className="mb-1 flex justify-between text-sm font-medium text-text-primary"
      >
        <span>{scheduleLabels.memo}</span>
        <span className="tabular text-xs font-normal text-text-muted">
          {count}/{MEMO_MAX}
        </span>
      </label>
      <textarea
        id={id}
        rows={4}
        readOnly={readOnly}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? fieldErrorId(id) : undefined}
        className={`w-full rounded-md border bg-bg-surface px-3 py-2 text-control text-text-primary hover:border-text-secondary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring ${
          error ? 'border-2 border-error-fg' : 'border-border-input'
        }`}
        {...registration}
      />
      {error ? <FieldError id={fieldErrorId(id)}>{error}</FieldError> : null}
    </div>
  );
}

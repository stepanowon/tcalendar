'use client';

import {
  useWatch,
  type Control,
  type UseFormRegister,
  type UseFormSetValue,
} from 'react-hook-form';
import { InlineMessage, TextField } from '@/shared/ui';
import { scheduleLabels } from '../labels';
import {
  FREQUENCIES,
  WEEKDAYS,
  weekdayOf,
  type RecurrenceEndChoice,
  type Weekday,
} from '../model/recurrence';
import type { ScheduleFormValues } from '../model/scheduleSchema';

export const FREQUENCY_ID = 'schedule-recurrence';
export const UNTIL_DATE_ID = 'schedule-untilDate';

export type RecurrenceFieldsProps = {
  control: Control<ScheduleFormValues>;
  register: UseFormRegister<ScheduleFormValues>;
  setValue: UseFormSetValue<ScheduleFormValues>;
  disabled: boolean;
  /** 반복 종료일 입력 아래 오류(화면 검증·서버 오류) */
  untilDateError: string | undefined;
  /** 검증 전용 호출이 알린 반복 규칙 위반(회차 겹침 등). 반복 입력 아래에 보인다 */
  previewErrors: string[];
};

/**
 * SCR-10 반복 입력 ⑥ 주기 · ⑦ 요일(매주) · ⑧ 종료(와이어프레임 5.10절).
 * 매주의 시작일 요일은 자동 선택되어 해제할 수 없고(고정) 시작일을 바꾸면 따라 바뀐다(BR-28, Q-88, AC-21).
 */
export function RecurrenceFields({
  control,
  register,
  setValue,
  disabled,
  untilDateError,
  previewErrors,
}: RecurrenceFieldsProps) {
  const [frequency, weekdays, end, startDate] = useWatch({
    control,
    name: ['recurrenceFrequency', 'weekdays', 'recurrenceEnd', 'startDate'],
  });
  const fixed = weekdayOf(startDate);

  const toggle = (day: Weekday, checked: boolean) => {
    const next = checked ? [...weekdays, day] : weekdays.filter((d) => d !== day);
    setValue('weekdays', next, { shouldDirty: true });
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col">
        <label htmlFor={FREQUENCY_ID} className="mb-1 text-sm font-medium text-text-primary">
          {scheduleLabels.recurrence}
        </label>
        <select
          id={FREQUENCY_ID}
          disabled={disabled}
          className="h-(--size-control-md) w-full rounded-md border border-border-input bg-bg-surface px-3 text-control text-text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:bg-bg-subtle disabled:text-text-disabled"
          {...register('recurrenceFrequency')}
        >
          {FREQUENCIES.map((f) => (
            <option key={f} value={f}>
              {scheduleLabels.frequency[f]}
            </option>
          ))}
        </select>
      </div>

      {frequency === 'WEEKLY' ? (
        <fieldset className="min-w-0">
          <legend className="mb-1 text-sm font-medium text-text-primary">
            {scheduleLabels.weekdaysLegend}
          </legend>
          <div className="flex flex-wrap gap-x-4 gap-y-1">
            {WEEKDAYS.map((day) => {
              const isFixed = day === fixed;
              return (
                <label
                  key={day}
                  className="flex min-h-(--size-touch) items-center gap-1.5 text-sm text-text-primary"
                >
                  <input
                    type="checkbox"
                    value={day}
                    checked={isFixed || weekdays.includes(day)}
                    disabled={disabled}
                    // 시작일 요일은 해제할 수 없다. 포커스는 받을 수 있게 disabled 대신 aria-disabled를 쓴다
                    aria-disabled={isFixed ? true : undefined}
                    onChange={(e) => {
                      if (!isFixed) toggle(day, e.target.checked);
                    }}
                    className="size-5 accent-accent"
                  />
                  {scheduleLabels.weekdayNames[day]}
                  {isFixed ? scheduleLabels.weekdayFixed : ''}
                </label>
              );
            })}
          </div>
        </fieldset>
      ) : null}

      {frequency === 'NONE' ? null : (
        <fieldset className="min-w-0">
          <legend className="mb-1 text-sm font-medium text-text-primary">
            {scheduleLabels.recurrenceEndLegend}
          </legend>
          <div className="flex flex-col gap-1 sm:flex-row sm:items-start sm:gap-6">
            <EndRadio
              value="NONE"
              label={scheduleLabels.recurrenceEndNone}
              disabled={disabled}
              register={register}
            />
            <EndRadio
              value="UNTIL_DATE"
              label={scheduleLabels.recurrenceEndUntil}
              disabled={disabled}
              register={register}
            />
          </div>
          {end === 'UNTIL_DATE' ? (
            <div className="mt-1">
              <TextField
                label={scheduleLabels.untilDate}
                id={UNTIL_DATE_ID}
                type="date"
                required
                readOnly={disabled}
                error={untilDateError}
                {...register('untilDate')}
              />
            </div>
          ) : null}
        </fieldset>
      )}

      {previewErrors.map((text) => (
        <InlineMessage key={text} kind="error">
          {text}
        </InlineMessage>
      ))}
    </div>
  );
}

function EndRadio({
  value,
  label,
  disabled,
  register,
}: {
  value: RecurrenceEndChoice;
  label: string;
  disabled: boolean;
  register: UseFormRegister<ScheduleFormValues>;
}) {
  return (
    <label className="flex min-h-(--size-touch) items-center gap-2 text-sm text-text-primary">
      <input
        type="radio"
        value={value}
        disabled={disabled}
        className="size-5 accent-accent"
        {...register('recurrenceEnd')}
      />
      {label}
    </label>
  );
}

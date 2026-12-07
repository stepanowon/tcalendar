'use client';

import { useCallback, useEffect, useState } from 'react';
import { validateSchedule, type ScheduleInput, type ValidationResult } from '../api/scheduleApi';

/** 입력이 멈춘 뒤 검증을 부르기까지 기다리는 시간(ms). 입력할 때마다 부르지 않는다 */
export const VALIDATION_DELAY_MS = 500;

/**
 * 입력이 바뀌면 지연 호출(debounce)로 EP-42(등록)/EP-45(수정)를 불러 서버가 계산한 DST 결과를 돌려준다.
 * 입력이 다시 바뀌면 기다리던 호출을 취소하고 이전 요청의 응답은 버린다. 시각 계산은 서버 응답을 그대로 쓴다.
 * `input`이 null이면(아직 검증할 수 없는 입력) 결과는 없다. 호출 실패는 결과 없음으로 둔다(저장 때 서버가 판정한다).
 */
export function useScheduleValidation(
  scheduleId: string | undefined,
  input: ScheduleInput | null,
  delayMs: number = VALIDATION_DELAY_MS,
) {
  const key = input === null ? null : JSON.stringify(input);
  const [state, setState] = useState<{ key: string | null; result: ValidationResult | null }>({
    key: null,
    result: null,
  });

  useEffect(() => {
    if (key === null) return;
    let stale = false;
    const timer = setTimeout(() => {
      validateSchedule(scheduleId, JSON.parse(key) as ScheduleInput).then(
        (result) => {
          if (!stale) setState({ key, result });
        },
        () => {
          if (!stale) setState({ key, result: null });
        },
      );
    }, delayMs);
    return () => {
      stale = true;
      clearTimeout(timer);
    };
  }, [key, scheduleId, delayMs]);

  /** 저장 직전 확인용. 기다리지 않고 바로 부르며 실패하면 null이다 */
  const validateNow = useCallback(
    (body: ScheduleInput): Promise<ValidationResult | null> =>
      validateSchedule(scheduleId, body).catch(() => null),
    [scheduleId],
  );

  return { result: key === null ? null : state.result, validateNow };
}

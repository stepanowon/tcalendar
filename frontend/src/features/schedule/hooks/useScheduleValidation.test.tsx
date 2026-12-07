// FE-15: 검증 전용 호출 훅(EP-42, EP-45, Q-112): 지연 호출·취소·실패
import { QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import type { ScheduleInput, ValidationResult } from '../api/scheduleApi';
import { SCHEDULE_ID, jsonResponse, loginAs, mockApi, newClient, problem } from '../testkit';
import { VALIDATION_DELAY_MS, useScheduleValidation } from './useScheduleValidation';

afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const input = (title = '회의'): ScheduleInput => ({
  title,
  memo: null,
  period: { startDate: '2027-03-01', startTime: null, endDate: '2027-03-01', endTime: null },
  recurrence: null,
});
const ok: ValidationResult = {
  valid: true,
  resolvedPeriod: null,
  dstAdjustments: [],
  errors: [],
  clearedCompletionCount: 4,
};
const wrapper = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={newClient()}>{children}</QueryClientProvider>
);
const elapse = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

describe('useScheduleValidation', () => {
  it('입력이 없으면 부르지 않고, 있으면 지연 뒤 한 번 불러 결과를 돌려준다(등록은 EP-42)', async () => {
    loginAs();
    vi.useFakeTimers();
    const calls = mockApi(() => jsonResponse(200, ok));
    const { result, rerender } = renderHook(
      ({ body }: { body: ScheduleInput | null }) => useScheduleValidation(undefined, body),
      { wrapper, initialProps: { body: null as ScheduleInput | null } },
    );
    await elapse(VALIDATION_DELAY_MS * 2);
    expect(calls).toHaveLength(0);
    expect(result.current.result).toBeNull();

    rerender({ body: input() });
    await elapse(VALIDATION_DELAY_MS - 1);
    expect(calls).toHaveLength(0);
    await elapse(1);
    expect(calls.map((c) => `${c.method} ${c.path}`)).toEqual(['POST /schedules/validations']);
    expect(result.current.result).toEqual(ok);

    // 같은 내용으로 다시 그려도 다시 부르지 않고, 입력이 없어지면 결과도 사라진다
    rerender({ body: input() });
    await elapse(VALIDATION_DELAY_MS * 2);
    expect(calls).toHaveLength(1);
    rerender({ body: null });
    expect(result.current.result).toBeNull();
  });

  it('수정은 EP-45 경로를 쓰고 실패하면 결과가 없다', async () => {
    loginAs();
    vi.useFakeTimers();
    const calls = mockApi(() => problem(500, 'INTERNAL_ERROR'));
    const { result } = renderHook(() => useScheduleValidation(SCHEDULE_ID, input()), { wrapper });
    await elapse(VALIDATION_DELAY_MS);
    expect(calls[0]?.path).toBe(`/schedules/${SCHEDULE_ID}/validations`);
    expect(result.current.result).toBeNull();
  });

  it('validateNow는 기다리지 않고 부르며 실패하면 null이다', async () => {
    loginAs();
    let fail = false;
    const calls = mockApi(() => (fail ? problem(500, 'INTERNAL_ERROR') : jsonResponse(200, ok)));
    const { result } = renderHook(() => useScheduleValidation(SCHEDULE_ID, null), { wrapper });
    await expect(result.current.validateNow(input())).resolves.toEqual(ok);
    fail = true;
    await expect(result.current.validateNow(input())).resolves.toBeNull();
    expect(calls).toHaveLength(2);
  });
});

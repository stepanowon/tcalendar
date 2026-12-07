// FE-15: SCR-10 반복 입력(FR-21, BR-28), DST 사전 안내(EP-42/EP-45, BR-61), 완료 기록 삭제 확인(BR-60, NFR-50)
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import type { ValidationResult } from '../api/scheduleApi';
import { VALIDATION_DELAY_MS } from '../hooks/useScheduleValidation';
import {
  SCHEDULE_ID,
  detail,
  jsonResponse,
  loginAs,
  mockApi,
  problem,
  push,
  renderOverlay,
  replace,
  setSearch,
  type Call,
} from '../testkit';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

beforeEach(() => {
  loginAs();
  push.mockClear();
  replace.mockClear();
  setSearch('');
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const isValidation = (c: Call) => c.path.endsWith('/validations');
const saves = (calls: Call[]) =>
  calls.filter((c) => (c.method === 'POST' || c.method === 'PUT') && !isValidation(c));
const validations = (calls: Call[]) => calls.filter(isValidation);
type Body = {
  period: Record<string, string | null>;
  recurrence: {
    frequency: string;
    weekdays: string[];
    end: { type: string; untilDate: string | null };
  } | null;
  confirmedClearedCompletionCount?: number;
};
const bodyOf = (c: Call | undefined) => c?.body as Body;

const result = (over: Partial<ValidationResult> = {}): ValidationResult => ({
  valid: true,
  resolvedPeriod: null,
  dstAdjustments: [],
  errors: [],
  clearedCompletionCount: 0,
  ...over,
});
const json = (r: ValidationResult) => jsonResponse(200, r);
/** 검증은 위반 없음, 저장은 성공 */
const saveOk = (c: Call) => {
  if (isValidation(c)) return json(result());
  return c.method === 'POST' ? jsonResponse(201, detail()) : undefined;
};
const CONFIRMATION_REQUIRED = 'COMPLETION_DELETION_CONFIRMATION_REQUIRED';

const dialog = (name = '일정 등록') => screen.getByRole('dialog', { name });
const field = (name: string) => within(dialog()).getByLabelText(new RegExp(`^${name}`));
const setValue = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } });
const save = () => userEvent.click(screen.getByRole('button', { name: '저장' }));
const frequency = (value: string) => userEvent.selectOptions(field('반복'), value);

async function openCreate(extra = '') {
  setSearch(`schedule=new${extra}`);
  renderOverlay();
  await screen.findByRole('dialog', { name: '일정 등록' });
  await within(dialog()).findByRole('option', { name: '출장' });
}

/** 가짜 타이머를 흘려 보낸다(지연 호출 시간, 응답이 상태에 반영될 때까지) */
async function elapse(ms = VALIDATION_DELAY_MS) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

describe('AC-21 매주 반복의 시작일 요일(Q-88, BR-28)', () => {
  it('시작일이 수요일이면 수요일이 선택되고 해제할 수 없으며 다른 요일을 더 고를 수 있다', async () => {
    const calls = mockApi(saveOk);
    await openCreate('&startDate=2027-03-03');
    // 반복 안 함이 기본이라 요일 입력이 없다
    expect(within(dialog()).queryByRole('group', { name: '요일' })).not.toBeInTheDocument();
    await frequency('WEEKLY');

    const group = within(dialog()).getByRole('group', { name: '요일' });
    const wed = within(group).getByRole('checkbox', { name: '수(고정)' });
    expect(wed).toBeChecked();
    expect(wed).toHaveAttribute('aria-disabled', 'true');
    await userEvent.click(wed);
    expect(wed).toBeChecked();
    expect(within(group).getByRole('checkbox', { name: '월' })).not.toBeChecked();

    await userEvent.click(within(group).getByRole('checkbox', { name: '금' }));
    await userEvent.click(within(group).getByRole('checkbox', { name: '월' }));
    await userEvent.click(within(group).getByRole('checkbox', { name: '월' }));
    await userEvent.type(field('제목'), '헬스 PT');
    await save();

    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(bodyOf(saves(calls)[0]).recurrence).toEqual({
      frequency: 'WEEKLY',
      weekdays: ['WED', 'FRI'],
      end: { type: 'NONE', untilDate: null },
    });
  });

  it('시작일을 바꾸면 고정 요일도 따라 바뀌고 새 고정 요일은 더 고른 요일에서 빠진다', async () => {
    mockApi((c) => (isValidation(c) ? json(result()) : undefined));
    await openCreate('&startDate=2027-03-03');
    await frequency('WEEKLY');
    const group = () => within(dialog()).getByRole('group', { name: '요일' });
    await userEvent.click(within(group()).getByRole('checkbox', { name: '목' }));

    setValue('시작 일자', '2027-03-04'); // 목요일
    expect(within(group()).getByRole('checkbox', { name: '목(고정)' })).toBeChecked();
    expect(within(group()).getByRole('checkbox', { name: '수' })).not.toBeChecked();

    setValue('시작 일자', '2027-03-05'); // 금요일. 목요일은 더 고른 요일로 되살아나지 않는다
    expect(within(group()).getByRole('checkbox', { name: '금(고정)' })).toBeChecked();
    expect(within(group()).getByRole('checkbox', { name: '목' })).not.toBeChecked();
  });
});

describe('반복 주기·종료 입력(FR-21, BR-28, AC-23)', () => {
  it.each(['DAILY', 'MONTHLY', 'YEARLY'])('%s는 요일 없이 무기한으로 보낸다', async (value) => {
    const calls = mockApi(saveOk);
    await openCreate('&startDate=2027-03-03');
    await frequency(value);
    expect(within(dialog()).queryByRole('group', { name: '요일' })).not.toBeInTheDocument();
    expect(within(dialog()).getByRole('radio', { name: '무기한' })).toBeChecked();
    await userEvent.type(field('제목'), '반복');
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(bodyOf(saves(calls)[0]).recurrence).toEqual({
      frequency: value,
      weekdays: [],
      end: { type: 'NONE', untilDate: null },
    });
  });

  it('종료일을 고르면 종료일 입력이 나타나고 값을 보낸다', async () => {
    const calls = mockApi(saveOk);
    await openCreate('&startDate=2027-03-03');
    await frequency('DAILY');
    expect(within(dialog()).queryByLabelText(/^반복 종료일/)).not.toBeInTheDocument();
    await userEvent.click(within(dialog()).getByRole('radio', { name: '종료일' }));
    setValue('반복 종료일', '2027-03-10');
    await userEvent.type(field('제목'), '반복');
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(bodyOf(saves(calls)[0]).recurrence?.end).toEqual({
      type: 'UNTIL_DATE',
      untilDate: '2027-03-10',
    });
  });

  it('종료일이 시작 일자보다 앞서면 입력 아래에 안내하고 저장하지 않는다(AC-23)', async () => {
    const calls = mockApi((c) => (isValidation(c) ? json(result()) : undefined));
    await openCreate('&startDate=2027-03-03');
    await frequency('DAILY');
    await userEvent.click(within(dialog()).getByRole('radio', { name: '종료일' }));
    setValue('반복 종료일', '2027-03-02');
    await userEvent.type(field('제목'), '반복');
    await save();
    const messages = await screen.findAllByText('반복 종료일은 시작 일자와 같거나 뒤여야 합니다.');
    expect(messages.length).toBeGreaterThan(0);
    expect(field('반복 종료일')).toHaveAttribute('aria-invalid', 'true');
    expect(field('반복 종료일')).toHaveFocus();
    expect(field('반복 종료일')).toHaveValue('2027-03-02');
    expect(saves(calls)).toHaveLength(0);
  });

  it('반복 안 함으로 되돌리면 반복 입력이 사라지고 null로 보낸다', async () => {
    const calls = mockApi(saveOk);
    await openCreate('&startDate=2027-03-03');
    await frequency('WEEKLY');
    await frequency('NONE');
    expect(within(dialog()).queryByRole('group', { name: '종료' })).not.toBeInTheDocument();
    await userEvent.type(field('제목'), '단일');
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(bodyOf(saves(calls)[0]).recurrence).toBeNull();
  });

  it('수정 모드는 기존 규칙을 채우고 고정 요일은 시작일을 따른다', async () => {
    const recurrence = {
      frequency: 'WEEKLY' as const,
      weekdays: ['MON' as const, 'WED' as const],
      end: { type: 'UNTIL_DATE' as const, untilDate: '2027-06-30' },
    };
    mockApi((c) => {
      if (isValidation(c)) return json(result());
      if (c.method === 'GET' && c.path.startsWith('/schedules/')) {
        return jsonResponse(200, detail({ recurrence }));
      }
      return undefined;
    });
    setSearch(`schedule=${SCHEDULE_ID}&edit=1`);
    renderOverlay();
    const d = await screen.findByRole('dialog', { name: '일정 수정' });
    await waitFor(() => expect(within(d).getByLabelText(/^제목/)).toHaveValue('헬스 PT'));
    expect(within(d).getByLabelText('반복')).toHaveValue('WEEKLY');
    expect(within(d).getByRole('checkbox', { name: '월(고정)' })).toBeChecked();
    expect(within(d).getByRole('checkbox', { name: '수' })).toBeChecked();
    expect(within(d).getByLabelText(/^반복 종료일/)).toHaveValue('2027-06-30');
  });
});

describe('서버의 반복 규칙 오류(BR-28, NFR-51)', () => {
  const fill = async () => {
    await openCreate('&startDate=2027-03-03');
    await frequency('DAILY');
    await userEvent.type(field('제목'), '반복');
  };

  it('회차 겹침은 저장 줄 위 오류 안내에 와이어프레임 문구로 보이고 입력을 유지한다', async () => {
    const calls = mockApi((c) => {
      if (isValidation(c)) return json(result());
      return c.method === 'POST'
        ? problem(422, 'VALIDATION_FAILED', [
            { field: 'recurrence', code: 'RECURRENCE_OCCURRENCES_OVERLAP' },
          ])
        : undefined;
    });
    await fill();
    await save();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      '반복 회차가 다음 회차와 겹칩니다. 기간을 줄이거나 반복 주기를 바꿔 주세요.',
    );
    expect(field('제목')).toHaveValue('반복');
    expect(field('반복')).toHaveValue('DAILY');
    expect(saves(calls)).toHaveLength(1);
  });

  it('반복 종료일 위반은 종료일 입력 아래에 보이고 포커스가 간다', async () => {
    mockApi((c) => {
      if (isValidation(c)) return json(result());
      return c.method === 'POST'
        ? problem(422, 'VALIDATION_FAILED', [
            { field: 'recurrence.end.untilDate', code: 'RECURRENCE_UNTIL_BEFORE_START' },
          ])
        : undefined;
    });
    await fill();
    await userEvent.click(within(dialog()).getByRole('radio', { name: '종료일' }));
    setValue('반복 종료일', '2027-03-10');
    await save();
    const messages = await screen.findAllByText('반복 종료일은 시작 일자와 같거나 뒤여야 합니다.');
    expect(messages.length).toBeGreaterThan(0);
    expect(field('반복 종료일')).toHaveFocus();
  });

  it('검증 전용 호출이 알린 회차 겹침은 저장 전에 반복 입력 아래에 보인다', async () => {
    mockApi((c) =>
      isValidation(c)
        ? json(
            result({
              valid: false,
              errors: [{ field: 'recurrence', code: 'RECURRENCE_OCCURRENCES_OVERLAP' }],
            }),
          )
        : undefined,
    );
    await openCreate('&startDate=2027-03-03');
    vi.useFakeTimers();
    fireEvent.change(field('반복'), { target: { value: 'DAILY' } });
    await elapse();
    expect(within(dialog()).getByText(/반복 회차가 다음 회차와 겹칩니다/)).toBeInTheDocument();
  });
});

describe('AC-87 일광 절약 시간 사전 안내(Q-112, Q-153, BR-61)', () => {
  const NONEXISTENT = {
    field: 'period.startTime' as const,
    localDateTime: '2027-03-14T02:30',
    resolved: '2027-03-14T03:30:00-04:00',
    reason: 'NONEXISTENT_LOCAL_TIME' as const,
  };

  it('뉴욕 회원이 2027-03-14 02:30을 입력하면 저장 전에 03:30 안내가 시각 입력 가까이에 보인다', async () => {
    loginAs('America/New_York');
    const calls = mockApi((c) =>
      isValidation(c) ? json(result({ dstAdjustments: [NONEXISTENT] })) : undefined,
    );
    await openCreate('&startDate=2027-03-14');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    fireEvent.change(field('종료 시각'), { target: { value: '04:00' } });
    // 입력이 멈추기 전에는 부르지 않는다
    await elapse(VALIDATION_DELAY_MS - 1);
    expect(validations(calls)).toHaveLength(0);
    await elapse(1);

    expect(validations(calls)).toHaveLength(1);
    expect(validations(calls)[0]).toMatchObject({ method: 'POST', path: '/schedules/validations' });
    expect(bodyOf(validations(calls)[0]).period).toEqual({
      startDate: '2027-03-14',
      startTime: '02:30',
      endDate: '2027-03-14',
      endTime: '04:00',
    });
    const notice = within(dialog()).getByTestId('schedule-notices');
    expect(notice).toHaveTextContent('2027-03-14 02:30');
    expect(notice).toHaveTextContent('America/New_York');
    expect(notice).toHaveTextContent('저장되는 시각은 03:30입니다.');
    // 저장 전(저장 요청 없음)이며 시간대 줄 바로 뒤, 반복 입력보다 앞에 있다
    expect(saves(calls)).toHaveLength(0);
    const zone = within(dialog()).getByText('시간대: America/New_York');
    expect(zone.compareDocumentPosition(notice) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(
      notice.compareDocumentPosition(field('반복')) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(field('시작 시각')).toHaveValue('02:30');
  });

  it('입력을 계속 바꾸면 마지막 입력으로 한 번만 부른다', async () => {
    const calls = mockApi((c) => (isValidation(c) ? json(result()) : undefined));
    await openCreate('&startDate=2027-03-14');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    fireEvent.change(field('종료 시각'), { target: { value: '03:00' } });
    await elapse(VALIDATION_DELAY_MS - 100);
    fireEvent.change(field('종료 시각'), { target: { value: '04:00' } });
    await elapse(VALIDATION_DELAY_MS - 100);
    expect(validations(calls)).toHaveLength(0);
    await elapse(100);
    expect(validations(calls)).toHaveLength(1);
    expect(bodyOf(validations(calls)[0]).period.endTime).toBe('04:00');
  });

  it('이전 요청의 늦은 응답은 버리고 마지막 입력의 응답만 보인다', async () => {
    const pending: Array<(r: Response) => void> = [];
    const calls = mockApi((c) =>
      isValidation(c) ? new Promise<Response>((resolve) => pending.push(resolve)) : undefined,
    );
    await openCreate('&startDate=2027-03-14');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    fireEvent.change(field('종료 시각'), { target: { value: '04:00' } });
    await elapse();
    fireEvent.change(field('종료 시각'), { target: { value: '05:00' } });
    await elapse();
    expect(validations(calls)).toHaveLength(2);

    // 나중 요청이 먼저, 먼저 요청이 늦게 도착한다
    await act(async () => {
      pending[1]?.(json(result({ dstAdjustments: [NONEXISTENT] })));
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(within(dialog()).getByTestId('schedule-notices')).toHaveTextContent('03:30');
    await act(async () => {
      pending[0]?.(
        json(
          result({
            dstAdjustments: [{ ...NONEXISTENT, resolved: '2027-03-14T03:45:00-04:00' }],
          }),
        ),
      );
      await vi.advanceTimersByTimeAsync(0);
    });
    const notice = within(dialog()).getByTestId('schedule-notices');
    expect(notice).toHaveTextContent('03:30');
    expect(notice).not.toHaveTextContent('03:45');
  });

  it('입력이 바뀌는 중에 닫히면 기다리던 호출은 일어나지 않는다', async () => {
    const calls = mockApi((c) => (isValidation(c) ? json(result()) : undefined));
    await openCreate('&startDate=2027-03-14');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    fireEvent.change(field('종료 시각'), { target: { value: '04:00' } });
    fireEvent.click(screen.getByRole('button', { name: '취소' }));
    await elapse(VALIDATION_DELAY_MS * 2);
    expect(validations(calls)).toHaveLength(0);
  });

  it('정해진 시작이 종료보다 늦으면 이유를 안내하고, 서버가 거부해도 입력이 유지된다', async () => {
    loginAs('America/New_York');
    const startAfterEnd = {
      field: 'period.endTime',
      code: 'START_AFTER_END',
      params: {
        resolvedStart: '2027-03-14T03:30:00-04:00',
        resolvedEnd: '2027-03-14T03:15:00-04:00',
      },
    };
    const reason = '정해진 시작 03:30이 종료 03:15보다 늦어 저장할 수 없습니다.';
    const calls = mockApi((c) => {
      if (isValidation(c)) {
        return json(
          result({
            valid: false,
            dstAdjustments: [NONEXISTENT],
            errors: [startAfterEnd] as ValidationResult['errors'],
          }),
        );
      }
      return c.method === 'POST' ? problem(422, 'VALIDATION_FAILED', [startAfterEnd]) : undefined;
    });
    await openCreate('&startDate=2027-03-14');
    await userEvent.type(field('제목'), '점검');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    fireEvent.change(field('종료 시각'), { target: { value: '03:15' } });
    await elapse();
    const notice = within(dialog()).getByTestId('schedule-notices');
    expect(notice).toHaveTextContent('저장되는 시각은 03:30입니다.');
    expect(notice).toHaveTextContent(reason);
    expect(notice.querySelector('[data-kind="error"]')).not.toBeNull();

    vi.useRealTimers();
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect((await screen.findAllByText(reason)).length).toBeGreaterThan(1);
    expect(field('시작 시각')).toHaveValue('02:30');
    expect(field('종료 시각')).toHaveValue('03:15');
    expect(field('제목')).toHaveValue('점검');
  });

  it('AC-88 반복은 첫 회차의 정해진 기간을 안내하고 저장을 막지 않는다', async () => {
    loginAs('America/New_York');
    const calls = mockApi((c) => {
      if (isValidation(c)) {
        return json(
          result({
            dstAdjustments: [NONEXISTENT],
            resolvedPeriod: {
              allDay: false,
              start: '2027-03-14T03:30:00-04:00',
              end: '2027-03-14T04:15:00-04:00',
              startDate: null,
              endDate: null,
            },
          }),
        );
      }
      return c.method === 'POST' ? jsonResponse(201, detail()) : undefined;
    });
    await openCreate('&startDate=2027-03-14');
    await userEvent.type(field('제목'), '매일 점검');
    await frequency('DAILY');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    fireEvent.change(field('종료 시각'), { target: { value: '03:15' } });
    await elapse();
    expect(within(dialog()).getByTestId('schedule-notices')).toHaveTextContent(
      '첫 회차의 정해진 기간은 2027-03-14 03:30 ~ 2027-03-14 04:15입니다.',
    );
    vi.useRealTimers();
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
  });

  it('호출이 실패하면 안내 없이 둔다(저장은 서버가 판정한다)', async () => {
    const calls = mockApi((c) => (isValidation(c) ? problem(500, 'INTERNAL_ERROR') : undefined));
    await openCreate('&startDate=2027-03-14');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '09:00' } });
    fireEvent.change(field('종료 시각'), { target: { value: '10:00' } });
    await elapse();
    expect(validations(calls)).toHaveLength(1);
    expect(within(dialog()).queryByTestId('schedule-notices')).not.toBeInTheDocument();
  });

  it('기간이 올바르지 않으면(시작 시각만 입력) 검증을 부르지 않는다', async () => {
    const calls = mockApi((c) => (isValidation(c) ? json(result()) : undefined));
    await openCreate('&startDate=2027-03-14');
    vi.useFakeTimers();
    fireEvent.change(field('시작 시각'), { target: { value: '02:30' } });
    await elapse(VALIDATION_DELAY_MS * 2);
    expect(validations(calls)).toHaveLength(0);
  });
});

describe('완료 기록 삭제 확인(Q-154, Q-139, BR-60, NFR-50)', () => {
  const wednesday = detail({
    recurrence: {
      frequency: 'WEEKLY',
      weekdays: ['WED'],
      end: { type: 'NONE', untilDate: null },
    },
    period: {
      allDay: false,
      start: '2027-03-03T10:00:00+09:00',
      end: '2027-03-03T11:00:00+09:00',
      startDate: null,
      endDate: null,
    },
  });

  /** 수정 폼을 열고 시작 일자를 목요일로 바꾼다(AC-86 둘째 경우) */
  async function openEditAndMove(handler: (c: Call) => Response | undefined) {
    const calls = mockApi((c) => {
      const custom = handler(c);
      if (custom) return custom;
      if (c.method === 'GET' && c.path === `/schedules/${SCHEDULE_ID}`) {
        return jsonResponse(200, wednesday);
      }
      return undefined;
    });
    setSearch(`schedule=${SCHEDULE_ID}&edit=1`);
    renderOverlay();
    const d = await screen.findByRole('dialog', { name: '일정 수정' });
    await waitFor(() => expect(within(d).getByLabelText(/^제목/)).toHaveValue('헬스 PT'));
    fireEvent.change(within(d).getByLabelText(/^시작 일자/), { target: { value: '2027-03-04' } });
    return calls;
  }

  const confirmDialog = (n: number) =>
    screen.findByRole('dialog', { name: `완료 기록 ${n}건이 지워집니다` });
  const confirmSave = async (n: number) => {
    const confirm = await confirmDialog(n);
    await userEvent.click(within(confirm).getByRole('button', { name: '기록 삭제하고 저장' }));
  };

  it('AC-86 완료 기록 2건이 지워지면 확인 대화상자를 거치고, 취소하면 저장되지 않고 입력이 남는다', async () => {
    const calls = await openEditAndMove((c) =>
      isValidation(c) ? json(result({ clearedCompletionCount: 2 })) : undefined,
    );
    await save();

    const confirm = await confirmDialog(2);
    expect(confirm).toHaveTextContent(
      '새 회차와 맞지 않는 완료 표시 2건이 지워집니다. 되돌릴 수 없습니다.',
    );
    expect(confirm).toHaveTextContent('저장하지 않으면 바뀌는 것이 없습니다.');
    expect(within(confirm).getByRole('button', { name: '취소' })).toHaveFocus();
    expect(validations(calls)).toHaveLength(1);
    expect(validations(calls)[0]?.path).toBe(`/schedules/${SCHEDULE_ID}/validations`);
    // 확인 전에는 저장하지 않는다
    expect(saves(calls)).toHaveLength(0);

    await userEvent.click(within(confirm).getByRole('button', { name: '취소' }));
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: /완료 기록/ })).not.toBeInTheDocument(),
    );
    expect(saves(calls)).toHaveLength(0);
    const edit = screen.getByRole('dialog', { name: '일정 수정' });
    expect(within(edit).getByLabelText(/^시작 일자/)).toHaveValue('2027-03-04');
    expect(within(edit).getByRole('checkbox', { name: '목(고정)' })).toBeChecked();
  });

  it('확인하면 확인한 수를 실어 저장하고 닫는다', async () => {
    const calls = await openEditAndMove((c) => {
      if (isValidation(c)) return json(result({ clearedCompletionCount: 2 }));
      return c.method === 'PUT' ? jsonResponse(200, wednesday) : undefined;
    });
    await save();
    await confirmSave(2);

    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(saves(calls)[0]).toMatchObject({ method: 'PUT', path: `/schedules/${SCHEDULE_ID}` });
    const body = bodyOf(saves(calls)[0]);
    expect(body.confirmedClearedCompletionCount).toBe(2);
    expect(body.period.startDate).toBe('2027-03-04');
    expect(body.recurrence?.weekdays).toEqual(['THU']);
    expect(await screen.findByText('일정을 저장했습니다')).toBeInTheDocument();
    expect(replace).toHaveBeenCalledWith('/calendar');
  });

  it('AC-89 저장 시점에 수가 달라지면(409) 새 수로 다시 확인받고 입력이 유지된다', async () => {
    let puts = 0;
    const calls = await openEditAndMove((c) => {
      if (isValidation(c)) return json(result({ clearedCompletionCount: 2 }));
      if (c.method !== 'PUT') return undefined;
      puts += 1;
      return puts === 1
        ? problem(409, CONFIRMATION_REQUIRED, undefined, { clearedCompletionCount: 3 })
        : jsonResponse(200, wednesday);
    });
    await save();
    await confirmSave(2);

    // 첫 저장은 2건으로 보냈고, 3건으로 다시 확인받는다
    const again = await confirmDialog(3);
    expect(again).toHaveTextContent('새 수로 다시 확인해 주세요');
    expect(again).toHaveTextContent('완료 표시 3건이 지워집니다');
    expect(saves(calls)).toHaveLength(1);
    expect(bodyOf(saves(calls)[0]).confirmedClearedCompletionCount).toBe(2);
    const edit = screen.getByRole('dialog', { name: '일정 수정' });
    expect(within(edit).getByLabelText(/^시작 일자/)).toHaveValue('2027-03-04');
    expect(within(edit).getByLabelText(/^제목/)).toHaveValue('헬스 PT');
    expect(replace).not.toHaveBeenCalled();

    await userEvent.click(within(again).getByRole('button', { name: '기록 삭제하고 저장' }));
    await waitFor(() => expect(saves(calls)).toHaveLength(2));
    expect(bodyOf(saves(calls)[1]).confirmedClearedCompletionCount).toBe(3);
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/calendar'));
  });

  it('다시 확인에서 취소하면 저장되지 않고 입력이 남는다', async () => {
    const calls = await openEditAndMove((c) => {
      if (isValidation(c)) return json(result({ clearedCompletionCount: 2 }));
      return c.method === 'PUT'
        ? problem(409, CONFIRMATION_REQUIRED, undefined, { clearedCompletionCount: 3 })
        : undefined;
    });
    await save();
    await confirmSave(2);
    const again = await confirmDialog(3);
    await userEvent.click(within(again).getByRole('button', { name: '취소' }));
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: /완료 기록/ })).not.toBeInTheDocument(),
    );
    expect(saves(calls)).toHaveLength(1);
    expect(
      within(screen.getByRole('dialog', { name: '일정 수정' })).getByLabelText(/^시작 일자/),
    ).toHaveValue('2027-03-04');
  });

  it('지워질 기록이 없으면 확인 없이, 확인한 수 없이 저장한다(AC-86 첫째)', async () => {
    const calls = await openEditAndMove((c) => {
      if (isValidation(c)) return json(result({ clearedCompletionCount: 0 }));
      return c.method === 'PUT' ? jsonResponse(200, wednesday) : undefined;
    });
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(screen.queryByRole('dialog', { name: /완료 기록/ })).not.toBeInTheDocument();
    expect(bodyOf(saves(calls)[0])).not.toHaveProperty('confirmedClearedCompletionCount');
  });

  it('수를 물을 수 없어도 저장을 시도하고, 서버가 확인을 요구하면 그 수로 확인받는다', async () => {
    const calls = await openEditAndMove((c) => {
      if (isValidation(c)) return problem(500, 'INTERNAL_ERROR');
      return c.method === 'PUT'
        ? problem(409, CONFIRMATION_REQUIRED, undefined, { clearedCompletionCount: 1 })
        : undefined;
    });
    await save();
    const confirm = await confirmDialog(1);
    // 처음 확인이라 "달라졌다"는 안내는 없다
    expect(confirm).not.toHaveTextContent('새 수로 다시 확인해 주세요');
    expect(saves(calls)).toHaveLength(1);
    expect(bodyOf(saves(calls)[0])).not.toHaveProperty('confirmedClearedCompletionCount');
  });

  it('409인데 수가 없으면 확인 대화상자 없이 오류 안내를 보이고 입력을 유지한다', async () => {
    await openEditAndMove((c) => {
      if (isValidation(c)) return json(result());
      return c.method === 'PUT' ? problem(409, CONFIRMATION_REQUIRED) : undefined;
    });
    await save();
    const edit = screen.getByRole('dialog', { name: '일정 수정' });
    expect(await within(edit).findByRole('alert')).toHaveTextContent(
      '삭제될 완료 기록이 달라졌습니다. 다시 확인해 주세요.',
    );
    expect(screen.queryByRole('dialog', { name: /완료 기록/ })).not.toBeInTheDocument();
    expect(within(edit).getByLabelText(/^제목/)).toHaveValue('헬스 PT');
  });

  it('확인 후 저장이 다른 사유로 실패하면 확인 대화상자를 닫고 폼에 오류를 보인다', async () => {
    const calls = await openEditAndMove((c) => {
      if (isValidation(c)) return json(result({ clearedCompletionCount: 2 }));
      return c.method === 'PUT' ? problem(500, 'INTERNAL_ERROR') : undefined;
    });
    await save();
    await confirmSave(2);
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: /완료 기록/ })).not.toBeInTheDocument(),
    );
    expect(
      within(screen.getByRole('dialog', { name: '일정 수정' })).getByRole('alert'),
    ).toHaveTextContent('요청을 처리하지 못했습니다');
  });

  it('등록은 확인 대화상자도 확인한 수도 없다', async () => {
    const calls = mockApi(saveOk);
    await openCreate('&startDate=2027-03-03');
    await userEvent.type(field('제목'), '새 일정');
    await save();
    await waitFor(() => expect(saves(calls)).toHaveLength(1));
    expect(bodyOf(saves(calls)[0])).not.toHaveProperty('confirmedClearedCompletionCount');
    expect(validations(calls).every((c) => c.path === '/schedules/validations')).toBe(true);
  });
});

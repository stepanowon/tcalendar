// FE-16: SCR-09 일정 상세 오버레이(UC-09, UC-11, FR-22, FR-24, FR-26, FR-27, EP-43, EP-46, EP-48, EP-49)
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import type { ScheduleDetail } from '../api/scheduleApi';
import {
  SCHEDULE_ID,
  detail,
  jsonResponse,
  loginAs,
  mockApi,
  newClient,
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
});

const BASE = `/schedules/${SCHEDULE_ID}`;
const panel = () => screen.getByRole('dialog', { name: '일정 상세' });
const findPanel = () => screen.findByRole('dialog', { name: '일정 상세' });

const weekly: ScheduleDetail = detail({
  title: '주간 영업 회의',
  progressStatus: 'IN_PROGRESS',
  period: {
    allDay: false,
    start: '2027-01-04T09:00:00+09:00',
    end: '2027-01-04T10:00:00+09:00',
    startDate: null,
    endDate: null,
  },
  recurrence: { frequency: 'WEEKLY', weekdays: ['MON'], end: { type: 'NONE', untilDate: null } },
  occurrence: {
    occurrenceStartDate: '2027-01-04',
    period: {
      allDay: false,
      start: '2027-01-04T09:00:00+09:00',
      end: '2027-01-04T10:00:00+09:00',
      startDate: null,
      endDate: null,
    },
    previousOccurrenceStartDate: null,
    nextOccurrenceStartDate: '2027-01-11',
  },
});

const shared = detail({
  title: '고객사 화상 회의',
  access: 'SHARED_READ_ONLY',
  owner: { displayName: '김민호', initial: '김' },
  category: { id: '0190f3a0-1000-7000-8000-0000000000aa', name: '출장', initial: '출' },
  memo: null,
  period: {
    allDay: false,
    start: '2027-01-13T01:00:00-05:00',
    end: '2027-01-13T02:00:00-05:00',
    startDate: null,
    endDate: null,
  },
});

/** 상세·완료·삭제를 가진 가짜 서버. `state`로 서버가 기억하는 값을 시험이 바꾼다 */
function server(initial: ScheduleDetail, over?: (call: Call) => Response | undefined) {
  const state = { detail: initial };
  const calls = mockApi((call) => {
    const custom = over?.(call);
    if (custom) return custom;
    if (call.method === 'GET' && call.path.startsWith(BASE)) return jsonResponse(200, state.detail);
    if (call.method === 'PUT' && call.path.endsWith('/completion')) {
      const completed = (call.body as { completed: boolean }).completed;
      state.detail = {
        ...state.detail,
        completed,
        progressStatus: completed ? 'COMPLETED' : 'NOT_STARTED',
      };
      return jsonResponse(200, { completed, progressStatus: state.detail.progressStatus });
    }
    if (call.method === 'DELETE' && call.path === BASE) return jsonResponse(204);
    return undefined;
  });
  return { calls, state };
}

async function openDetail(search = `schedule=${SCHEDULE_ID}`) {
  setSearch(search);
  const view = renderOverlay();
  await findPanel();
  return view;
}

describe('SCR-09 표시', () => {
  it('제목, 기간, 카테고리, 반복 없음, 메모, 진행 상태를 보인다 (FR-22, FR-27)', async () => {
    server(detail());
    await openDetail();
    const p = within(await screen.findByRole('dialog', { name: '일정 상세' }));
    expect(await p.findByText('헬스 PT')).toBeInTheDocument();
    expect(p.getByText('2027-03-01 07:00 ~ 08:00 (Asia/Seoul)')).toBeInTheDocument();
    expect(p.getByText('출장')).toBeInTheDocument();
    expect(p.getByText('없음')).toBeInTheDocument();
    expect(p.getByText('스쿼트')).toBeInTheDocument();
    expect(p.getByText('시작 전')).toBeInTheDocument();
    expect(p.getByRole('button', { name: '완료로 표시' })).toBeInTheDocument();
    // 단일 일정은 회차 이동이 없다
    expect(p.queryByRole('group', { name: '회차' })).not.toBeInTheDocument();
  });

  it('SCR-09는 데스크톱 오른쪽 패널·모바일 전체 화면 시트의 클래스로 그려진다 (SCR-09, Q-166)', async () => {
    server(detail());
    await openDetail();
    await screen.findByText('헬스 PT');
    const surface = panel();
    // 좁은 화면: 전체 화면 시트(h-dvh, 모서리 없음) / lg 이상: 오른쪽 패널(고정 너비)
    expect(surface).toHaveClass('h-dvh', 'rounded-none', 'lg:w-[26rem]');
    const backdrop = surface.parentElement!;
    expect(backdrop).toHaveClass('items-stretch', 'justify-end');
    expect(surface).toHaveAttribute('aria-modal', 'true');
  });

  it('반복 일정은 보고 있는 회차의 기간, 회차 이동, 반복 규칙 문장을 보인다', async () => {
    server(weekly);
    await openDetail(`schedule=${SCHEDULE_ID}&occurrence=2027-01-04`);
    const p = within(panel());
    expect(await p.findByText('주간 영업 회의')).toBeInTheDocument();
    expect(p.getByText('2027-01-04')).toBeInTheDocument();
    expect(p.getByText('반복 일정')).toBeInTheDocument();
    expect(p.getByText('매주 월요일, 무기한')).toBeInTheDocument();
    expect(p.getByText('진행 중')).toBeInTheDocument();
    // 이전 회차가 없으면 [<]가 막힌다
    expect(p.getByRole('button', { name: '이전 회차' })).toBeDisabled();
  });

  it('[>]는 같은 자리를 바꿔(replace) 다음 회차를 열고 회차를 지정해 다시 불러온다', async () => {
    const { calls, state } = server(weekly);
    await openDetail(`schedule=${SCHEDULE_ID}&occurrence=2027-01-04`);
    await screen.findByText('주간 영업 회의');
    state.detail = {
      ...weekly,
      occurrence: {
        ...weekly.occurrence!,
        occurrenceStartDate: '2027-01-11',
        previousOccurrenceStartDate: '2027-01-04',
        nextOccurrenceStartDate: null,
      },
    };
    await userEvent.click(screen.getByRole('button', { name: '다음 회차' }));
    expect(replace).toHaveBeenCalledWith(`/calendar?schedule=${SCHEDULE_ID}&occurrence=2027-01-11`);
    expect(push).not.toHaveBeenCalled();
    expect(await within(panel()).findByText('2027-01-11')).toBeInTheDocument();
    expect(calls.some((c) => c.path === `${BASE}?occurrenceStartDate=2027-01-11`)).toBe(true);
  });

  it('종일·여러 날·종료일 있는 반복을 서버가 준 날짜 그대로 보인다', async () => {
    server(
      detail({
        period: {
          allDay: true,
          start: null,
          end: null,
          startDate: '2027-02-01',
          endDate: '2027-02-03',
        },
        recurrence: {
          frequency: 'DAILY',
          weekdays: [],
          end: { type: 'UNTIL_DATE', untilDate: '2027-03-31' },
        },
        memo: null,
      }),
    );
    await openDetail();
    const p = within(panel());
    expect(await p.findByText('종일 2027-02-01 ~ 2027-02-03 (Asia/Seoul)')).toBeInTheDocument();
    expect(p.getByText('매일, 2027-03-31까지')).toBeInTheDocument();
    expect(p.getByText('(메모 없음)')).toBeInTheDocument();
  });

  it('파라미터가 없으면 상세를 열지 않는다', () => {
    server(detail());
    renderOverlay();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('수정(edit=1)이면 상세가 아니라 수정 폼이 열린다', async () => {
    server(detail());
    setSearch(`schedule=${SCHEDULE_ID}&edit=1`);
    renderOverlay();
    expect(await screen.findByRole('dialog', { name: '일정 수정' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: '일정 상세' })).not.toBeInTheDocument();
  });
});

describe('완료 표시·해제 (FR-26, BR-24)', () => {
  it('완료로 표시한 뒤 해제하면 상태가 시작 전으로 다시 보인다 (AC-31)', async () => {
    const { calls } = server(detail());
    await openDetail();
    const p = within(panel());
    await userEvent.click(await p.findByRole('button', { name: '완료로 표시' }));
    expect(await p.findByRole('button', { name: '완료 해제' })).toBeInTheDocument();
    expect(p.getByText('완료')).toBeInTheDocument();
    // 확인 없이 바로 적용하고 토스트로 알린다(Q-169)
    expect(await screen.findByText('완료로 표시했습니다.')).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: /삭제|확인/ })).not.toBeInTheDocument();

    await userEvent.click(p.getByRole('button', { name: '완료 해제' }));
    expect(await p.findByRole('button', { name: '완료로 표시' })).toBeInTheDocument();
    expect(p.getByText('시작 전')).toBeInTheDocument();
    expect(await screen.findByText('완료를 해제했습니다.')).toBeInTheDocument();
    const puts = calls.filter((c) => c.method === 'PUT');
    expect(puts.map((c) => [c.path, c.body])).toEqual([
      [`${BASE}/completion`, { completed: true }],
      [`${BASE}/completion`, { completed: false }],
    ]);
  });

  it('반복 회차 상세에서는 그 회차만 완료 표시된다 (AC-32)', async () => {
    const { calls } = server(weekly);
    await openDetail(`schedule=${SCHEDULE_ID}&occurrence=2027-01-04`);
    const p = within(panel());
    await userEvent.click(await p.findByRole('button', { name: '완료로 표시' }));
    expect(await p.findByRole('button', { name: '완료 해제' })).toBeInTheDocument();
    const puts = calls.filter((c) => c.method === 'PUT');
    expect(puts).toHaveLength(1);
    // 일정 전체(EP-48)가 아니라 보고 있는 회차(EP-49)에만 보낸다
    expect(puts[0]).toMatchObject({
      path: `${BASE}/occurrences/2027-01-04/completion`,
      body: { completed: true },
    });
    expect(p.getByText('완료')).toBeInTheDocument();
  });

  it('완료 표시가 실패하면 상세 안에 오류를 보이고 상태는 그대로다', async () => {
    server(detail(), (c) =>
      c.method === 'PUT' ? problem(409, 'CONCURRENT_MODIFICATION') : undefined,
    );
    await openDetail();
    const p = within(panel());
    await userEvent.click(await p.findByRole('button', { name: '완료로 표시' }));
    expect(await p.findByRole('alert')).toBeInTheDocument();
    expect(p.getByText('시작 전')).toBeInTheDocument();
    expect(p.getByRole('button', { name: '완료로 표시' })).toBeEnabled();
  });
});

describe('수정(SCR-10)', () => {
  it('[수정]은 수정 폼을 연다(edit=1, 기록을 남김)', async () => {
    server(detail());
    await openDetail();
    await userEvent.click(await within(panel()).findByRole('button', { name: '수정' }));
    expect(push).toHaveBeenCalledWith(`/calendar?schedule=${SCHEDULE_ID}&edit=1`);
    expect(await screen.findByRole('dialog', { name: '일정 수정' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: '일정 상세' })).not.toBeInTheDocument();
  });
});

describe('삭제 (FR-24, NFR-50, AC-27)', () => {
  it('확인 대화상자를 거치고, 취소하면 아무것도 지우지 않는다', async () => {
    const { calls } = server(detail());
    await openDetail();
    await userEvent.click(await within(panel()).findByRole('button', { name: '삭제' }));
    const confirm = await screen.findByRole('dialog', { name: "'헬스 PT' 일정을 삭제할까요?" });
    expect(within(confirm).getByText('삭제하면 되돌릴 수 없습니다.')).toBeInTheDocument();
    expect(within(confirm).queryByText('모든 회차가 삭제됩니다.')).not.toBeInTheDocument();
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false);

    await userEvent.click(within(confirm).getByRole('button', { name: '취소' }));
    expect(screen.queryByRole('dialog', { name: /삭제할까요/ })).not.toBeInTheDocument();
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false);
    expect(replace).not.toHaveBeenCalled();
  });

  it('확인하면 삭제하고 상세를 닫으며 목록 조회를 무효화한다', async () => {
    const { calls } = server(weekly);
    const client = newClient();
    setSearch(`schedule=${SCHEDULE_ID}&occurrence=2027-01-04`);
    const { client: used } = renderOverlay(client);
    const invalidate = vi.spyOn(used, 'invalidateQueries');
    await userEvent.click(await within(await findPanel()).findByRole('button', { name: '삭제' }));
    const confirm = await screen.findByRole('dialog', { name: /삭제할까요/ });
    // 반복 일정은 모든 회차가 삭제된다고 안내한다
    expect(within(confirm).getByText('모든 회차가 삭제됩니다.')).toBeInTheDocument();
    await userEvent.click(within(confirm).getByRole('button', { name: '일정 삭제' }));

    await waitFor(() =>
      expect(calls.some((c) => c.method === 'DELETE' && c.path === BASE)).toBe(true),
    );
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/calendar'));
    expect(await screen.findByText('일정을 삭제했습니다.')).toBeInTheDocument();
    expect(invalidate).toHaveBeenCalled();
    // 삭제한 일정의 상세는 다시 불러오지 않는다
    expect(calls.filter((c) => c.method === 'GET' && c.path.startsWith(BASE))).toHaveLength(1);
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: '일정 상세' })).not.toBeInTheDocument(),
    );
  });

  it('삭제가 실패하면 대화상자를 닫지 않고 안에 오류를 보인다', async () => {
    server(detail(), (c) =>
      c.method === 'DELETE' ? problem(404, 'SCHEDULE_NOT_FOUND') : undefined,
    );
    await openDetail();
    await userEvent.click(await within(panel()).findByRole('button', { name: '삭제' }));
    const confirm = await screen.findByRole('dialog', { name: /삭제할까요/ });
    await userEvent.click(within(confirm).getByRole('button', { name: '일정 삭제' }));
    expect(await within(confirm).findByText('일정을 찾을 수 없습니다.')).toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
  });
});

describe('공유받은 일정 읽기 전용 (BR-40, NFR-52, AC-24)', () => {
  it('변경 수단 없이 읽기 전용 표시와 닫기만 보인다', async () => {
    server(shared);
    await openDetail();
    const p = within(panel());
    expect(await p.findByText('고객사 화상 회의')).toBeInTheDocument();
    expect(p.getByText('읽기 전용')).toBeInTheDocument();
    expect(p.getByText('김민호 님이 공유한 일정')).toBeInTheDocument();
    expect(p.getByText('김민호 / 출장')).toBeInTheDocument();
    expect(p.getByText('2027-01-13 01:00 ~ 02:00 (Asia/Seoul)')).toBeInTheDocument();
    expect(p.getByText('(메모 없음)')).toBeInTheDocument();
    for (const name of ['완료로 표시', '완료 해제', '수정', '삭제']) {
      expect(p.queryByRole('button', { name })).not.toBeInTheDocument();
    }
    expect(p.getByRole('img', { name: '공유받은 일정, 김민호, 읽기 전용' })).toBeInTheDocument();
    await userEvent.click(p.getAllByRole('button', { name: '닫기' }).at(-1)!);
    expect(replace).toHaveBeenCalledWith('/calendar');
  });
});

describe('상태', () => {
  it('불러오는 중에는 자리 표시와 "불러오는 중"을 보인다', async () => {
    mockApi(() => new Promise<Response>(() => undefined));
    setSearch(`schedule=${SCHEDULE_ID}`);
    renderOverlay();
    expect(await findPanel()).toBeInTheDocument();
    expect(within(panel()).getByText('불러오는 중')).toBeInTheDocument();
  });

  it('없는 일정은 "일정을 찾을 수 없습니다."와 닫기를 보인다 (Q-94)', async () => {
    server(detail(), (c) => (c.method === 'GET' ? problem(404, 'SCHEDULE_NOT_FOUND') : undefined));
    await openDetail();
    const p = within(panel());
    expect(await p.findByText('일정을 찾을 수 없습니다.')).toBeInTheDocument();
    expect(p.queryByRole('button', { name: '수정' })).not.toBeInTheDocument();
    await userEvent.click(p.getAllByRole('button', { name: '닫기' })[0]!);
    expect(replace).toHaveBeenCalledWith('/calendar');
  });

  it('불러오기에 실패하면 다시 시도로 받아온다', async () => {
    let fail = true;
    server(detail(), (c) =>
      c.method === 'GET' && fail ? problem(500, 'INTERNAL_ERROR') : undefined,
    );
    await openDetail();
    const p = within(panel());
    expect(await p.findByText(/일정을 불러오지 못했습니다\./)).toBeInTheDocument();
    fail = false;
    await userEvent.click(p.getByRole('button', { name: '다시 시도' }));
    expect(await p.findByText('헬스 PT')).toBeInTheDocument();
  });

  it('긴 제목과 긴 메모를 줄바꿈해 보이고 메모는 펼칠 수 있다', async () => {
    const memo = '가'.repeat(500);
    server(detail({ title: '아주긴제목'.repeat(30), memo }));
    await openDetail();
    const p = within(panel());
    expect(await p.findByText('아주긴제목'.repeat(30))).toBeInTheDocument();
    await userEvent.click(p.getByRole('button', { name: '전체 보기' }));
    expect(p.getByText(memo)).toBeInTheDocument();
  });

  it('Esc로 닫으면 같은 자리를 바꿔(replace) 상세 파라미터를 지운다', async () => {
    server(detail());
    await openDetail(`schedule=${SCHEDULE_ID}&occurrence=2027-03-01&status=DONE`);
    await userEvent.keyboard('{Escape}');
    expect(replace).toHaveBeenCalledWith('/calendar?status=DONE');
  });
});

describe('FE-25: 공유받은 일정 상세 (AC-24, AC-37, NFR-52, NFR-33)', () => {
  it('진행 상태가 글자로 보이고 반복 회차에도 완료·수정·삭제 수단이 없다', async () => {
    server(
      detail({
        ...shared,
        progressStatus: 'IN_PROGRESS',
        recurrence: {
          frequency: 'WEEKLY',
          weekdays: ['WED'],
          end: { type: 'NONE', untilDate: null },
        },
        occurrence: {
          occurrenceStartDate: '2027-01-13',
          period: shared.period,
          previousOccurrenceStartDate: null,
          nextOccurrenceStartDate: '2027-01-20',
        },
      }),
    );
    await openDetail();
    const p = within(panel());
    expect(await p.findByText('김민호 / 출장')).toBeInTheDocument();
    expect(p.getByText('진행 중')).toBeInTheDocument();
    expect(p.getByText('읽기 전용')).toBeInTheDocument();
    for (const name of ['완료로 표시', '완료 해제', '이 회차 완료', '수정', '삭제']) {
      expect(p.queryByRole('button', { name })).not.toBeInTheDocument();
    }
    // 회차 이동(읽기)은 남는다
    expect(p.getByRole('group', { name: '회차' })).toBeInTheDocument();
    expect(p.getByRole('img', { name: '공유받은 일정, 김민호, 읽기 전용' })).toHaveClass(
      'rounded-full',
    );
  });

  it('완료된 공유받은 일정은 "완료" 상태를 보인다', async () => {
    server({ ...shared, progressStatus: 'COMPLETED', completed: true });
    await openDetail();
    const p = within(panel());
    expect(await p.findByText('완료')).toBeInTheDocument();
    expect(p.queryByRole('button', { name: '완료 해제' })).not.toBeInTheDocument();
  });
});

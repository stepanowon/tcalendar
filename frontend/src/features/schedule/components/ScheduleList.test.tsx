// FE-18: SCR-08 일정 목록(UC-12, FR-27, FR-30, FR-34, EP-40, BR-26, BR-27, Q-167, Q-173, Q-177, NFR-04, AC-39, AC-91~AC-93)
import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession } from '@/shared/api';
import { scheduleKeys } from '../api/queryKeys';
import type { ScheduleSummary } from '../api/scheduleApi';
import {
  TRIP_CATEGORY_ID,
  jsonResponse,
  loginAs,
  mockApi,
  newClient,
  problem,
  push,
  replace,
  setSearch,
  type Call,
} from '../testkit';
import { ScheduleList } from './ScheduleList';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

const MINHO = '0190f3a0-0000-7000-8000-0000000000b1';
const OPTIONS = {
  sharers: [
    { value: 'me', displayName: null },
    { value: MINHO, displayName: '김민호' },
  ],
  categories: [{ id: TRIP_CATEGORY_ID, name: '출장', owner: null }],
};
const NO_IGNORED = { sharer: [], category: [] };

const id = (n: number) => `0190f3a0-3000-7000-8000-${String(n).padStart(12, '0')}`;

function summary(n: number, over: Partial<ScheduleSummary> = {}): ScheduleSummary {
  return {
    id: id(n),
    title: `일정 ${n}`,
    access: 'OWNER',
    owner: null,
    category: { id: TRIP_CATEGORY_ID, name: '출장', initial: '출' },
    period: {
      allDay: false,
      start: '2027-01-06T10:00:00+09:00',
      end: '2027-01-06T10:30:00+09:00',
      startDate: null,
      endDate: null,
    },
    recurrence: null,
    progressStatus: 'NOT_STARTED',
    ...over,
  };
}

function page(
  items: ScheduleSummary[],
  nextCursor: string | null = null,
  ignored: { sharer: string[]; category: string[] } = NO_IGNORED,
) {
  return jsonResponse(200, {
    items,
    nextCursor,
    meta: {
      timeZone: 'Asia/Seoul',
      asOf: '2027-01-06T09:00:00+09:00',
      sort: 'startAsc',
      ignoredFilters: ignored,
    },
  });
}

const isList = (c: Call) => c.method === 'GET' && c.path.startsWith('/schedules?');
const listCalls = (calls: Call[]) => calls.filter((c) => c.path === '/schedules' || isList(c));
const queryOf = (c: Call) => new URLSearchParams(c.path.split('?')[1] ?? '');

/** `/schedules`(EP-40)와 `/schedule-filters`(EP-51)를 대신한다 */
function serve(list: (call: Call, index: number) => Response | undefined) {
  let n = 0;
  return mockApi((call) => {
    if (call.path === '/schedule-filters') return jsonResponse(200, OPTIONS);
    if (call.path === '/schedules' || isList(call)) return list(call, n++);
    return undefined;
  });
}

function renderList(client = newClient()) {
  const view = render(
    <QueryClientProvider client={client}>
      <SessionProvider>
        <ScheduleList />
      </SessionProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
}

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

describe('SCR-08 일정 목록', () => {
  it('AC-39: 반복 일정은 1건으로 나오고 반복 표시가 있다', async () => {
    const weekly = summary(1, {
      title: '주간 1:1',
      progressStatus: 'IN_PROGRESS',
      recurrence: {
        frequency: 'WEEKLY',
        weekdays: ['WED'],
        end: { type: 'NONE', untilDate: null },
      },
    });
    serve(() => page([weekly]));
    renderList();

    const rows = await screen.findAllByRole('button', { name: /주간 1:1/ });
    expect(rows).toHaveLength(1);
    const row = rows[0] as HTMLElement;
    expect(within(row).getByText('반복')).toBeInTheDocument();
    expect(within(row).getByText(/2027-01-06 10:00 ~ 10:30 매주 반복/)).toBeInTheDocument();
    expect(within(row).getByText('진행 중')).toBeInTheDocument();
    // 종료 일시 정렬이 아니면 종료 안내를 붙이지 않는다
    expect(row).not.toHaveTextContent('무기한');
  });

  it('Q-177: 종료 일시 오름차순이면 반복 표시 뒤에 무기한 또는 종료일을 덧붙인다', async () => {
    setSearch('sort=endAsc');
    serve(() =>
      page([
        summary(1, {
          title: '무기한 반복',
          recurrence: {
            frequency: 'WEEKLY',
            weekdays: ['MON'],
            end: { type: 'NONE', untilDate: null },
          },
        }),
        summary(2, {
          title: '종료일 반복',
          recurrence: {
            frequency: 'DAILY',
            weekdays: [],
            end: { type: 'UNTIL_DATE', untilDate: '2027-12-31' },
          },
        }),
      ]),
    );
    renderList();

    expect(await screen.findByText(/매주 반복 무기한/)).toBeInTheDocument();
    expect(screen.getByText(/매일 반복 ~2027-12-31까지/)).toBeInTheDocument();
  });

  it('AC-91, AC-92: 정렬을 바꾸면 주소(replace)에 담기고 처음부터 새 순서로 다시 불러온다', async () => {
    const user = userEvent.setup();
    const calls = serve((call) =>
      queryOf(call).get('sort') === 'startDesc'
        ? page([summary(2, { title: '늦은 일정' }), summary(1, { title: '이른 일정' })])
        : page([summary(1, { title: '이른 일정' }), summary(2, { title: '늦은 일정' })], 'next-1'),
    );
    renderList();
    await screen.findByText('이른 일정');
    await user.click(await screen.findByRole('button', { name: '더 보기' })); // 이어 받던 상태에서 바꾼다

    await user.selectOptions(screen.getByRole('combobox', { name: '정렬' }), 'startDesc');

    expect(replace).toHaveBeenLastCalledWith('/calendar?sort=startDesc');
    await waitFor(() => {
      const names = screen.getAllByRole('listitem').map((li) => li.textContent);
      expect(names[0]).toContain('늦은 일정');
    });
    const last = listCalls(calls).at(-1) as Call;
    expect(queryOf(last).get('sort')).toBe('startDesc');
    expect(queryOf(last).has('cursor')).toBe(false);
  });

  it('NFR-04: 다시 그려도(새로고침·회전) 정렬과 필터가 주소에서 복원된다', async () => {
    setSearch(`sort=endAsc&sharer=${MINHO}&status=OVERDUE&from=2027-01-01&to=2027-01-31`);
    const calls = serve(() => page([summary(1)]));
    const first = renderList();
    await screen.findByText('일정 1');
    first.unmount();

    renderList();
    await screen.findByText('일정 1');

    expect(screen.getByRole('combobox', { name: '정렬' })).toHaveValue('endAsc');
    const q = queryOf(listCalls(calls).at(-1) as Call);
    expect(q.get('sort')).toBe('endAsc');
    expect(q.getAll('sharer')).toEqual([MINHO]);
    expect(q.get('status')).toBe('OVERDUE');
    expect(q.get('from')).toBe('2027-01-01');
    expect(q.get('to')).toBe('2027-01-31');
  });

  it('정렬을 바꿔도 필터가 남고, 기본 정렬로 돌리면 sort 파라미터가 사라진다', async () => {
    const user = userEvent.setup();
    setSearch(`status=OVERDUE&sort=endAsc`);
    serve(() => page([summary(1)]));
    renderList();
    await screen.findByText('일정 1');

    await user.selectOptions(screen.getByRole('combobox', { name: '정렬' }), 'startAsc');

    expect(replace).toHaveBeenLastCalledWith('/calendar?status=OVERDUE');
  });

  it('AC-93: [ 더 보기 ]로 이어 불러와도 중복이 없고 커서를 그대로 보낸다', async () => {
    const user = userEvent.setup();
    const calls = serve((call) => {
      const cursor = queryOf(call).get('cursor');
      if (!cursor) return page([summary(1), summary(2)], 'cursor-1');
      // 두 쪽에 걸친 같은 일정(2)이 와도 한 번만 보인다
      return page([summary(2), summary(3)], null);
    });
    renderList();
    await screen.findByText('일정 1');

    await user.click(screen.getByRole('button', { name: '더 보기' }));

    await waitFor(() => expect(screen.getByText('일정 3')).toBeInTheDocument());
    expect(screen.getAllByText('일정 2')).toHaveLength(1);
    expect(screen.getAllByRole('listitem')).toHaveLength(3);
    expect(queryOf(listCalls(calls).at(-1) as Call).get('cursor')).toBe('cursor-1');
    // 더 없으면 사라진다
    expect(screen.queryByRole('button', { name: '더 보기' })).not.toBeInTheDocument();
  });

  it('더 보기 중에는 버튼이 잠기고 "불러오는 중"으로 바뀐다', async () => {
    const user = userEvent.setup();
    let release: (r: Response) => void = () => undefined;
    serve((call) => (queryOf(call).get('cursor') ? undefined : page([summary(1)], 'cursor-1')));
    const base = globalThis.fetch;
    vi.stubGlobal('fetch', (url: string, init: RequestInit) =>
      url.includes('cursor=')
        ? new Promise<Response>((resolve) => (release = resolve))
        : base(url, init),
    );
    renderList();
    await screen.findByText('일정 1');

    await user.click(screen.getByRole('button', { name: '더 보기' }));

    expect(await screen.findByRole('button', { name: /불러오는 중/ })).toBeInTheDocument();
    release(page([summary(2)]));
    await screen.findByText('일정 2');
  });

  it('INVALID_CURSOR면 이어 붙이지 않고 같은 조건으로 처음부터 다시 불러온다', async () => {
    const user = userEvent.setup();
    let fresh = false;
    const calls = serve((call) => {
      if (queryOf(call).get('cursor')) {
        fresh = true;
        return problem(400, 'INVALID_CURSOR');
      }
      return fresh
        ? page([summary(9, { title: '새로 불러온 일정' })])
        : page([summary(1, { title: '처음 일정' })], 'stale');
    });
    renderList();
    await screen.findByText('처음 일정');

    await user.click(screen.getByRole('button', { name: '더 보기' }));

    expect(await screen.findByText('새로 불러온 일정')).toBeInTheDocument();
    expect(screen.queryByText('처음 일정')).not.toBeInTheDocument();
    expect(queryOf(listCalls(calls).at(-1) as Call).has('cursor')).toBe(false);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('Q-216: 응답의 ignoredFilters 값은 주소에서 지운다', async () => {
    const gone = '0190f3a0-0000-7000-8000-0000000000ff';
    setSearch(`sharer=${gone}&sharer=${MINHO}&status=OVERDUE`);
    serve(() => page([summary(1)], null, { sharer: [gone], category: [] }));
    renderList();

    await waitFor(() => expect(replace).toHaveBeenCalled());
    expect(replace).toHaveBeenLastCalledWith(`/calendar?sharer=${MINHO}&status=OVERDUE`);
  });

  it('ignoredFilters가 비어 있으면 주소를 바꾸지 않는다', async () => {
    setSearch(`sharer=${MINHO}`);
    serve(() => page([summary(1)]));
    renderList();
    await screen.findByText('일정 1');
    expect(replace).not.toHaveBeenCalled();
  });

  it('행을 누르면 SCR-09 상세를 연다(기록을 남긴다)', async () => {
    const user = userEvent.setup();
    serve(() => page([summary(1, { title: '눌러볼 일정' })]));
    renderList();

    await user.click(await screen.findByRole('button', { name: /눌러볼 일정/ }));

    expect(push).toHaveBeenCalledWith(`/calendar?schedule=${id(1)}`);
  });

  it('행에는 수정·삭제·완료 수단이 없다', async () => {
    serve(() => page([summary(1)]));
    renderList();
    const row = await screen.findByRole('button', { name: /일정 1/ });
    expect(within(row).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /삭제|수정|완료로 표시/ })).not.toBeInTheDocument();
  });

  it('FR-42: 공유받은 일정은 원형 배지, 읽기 전용 글자, 소유자 / 카테고리, 점선 윤곽으로 구분한다', async () => {
    serve(() =>
      page([
        summary(1, { title: '내 일정' }),
        summary(2, {
          title: '부산 출장',
          access: 'SHARED_READ_ONLY',
          owner: { displayName: '김민호', initial: '김' },
          category: { id: TRIP_CATEGORY_ID, name: '출장', initial: null },
          period: {
            allDay: true,
            start: null,
            end: null,
            startDate: '2027-01-12',
            endDate: '2027-01-14',
          },
        }),
      ]),
    );
    renderList();

    const shared = await screen.findByRole('button', { name: /부산 출장/ });
    expect(shared).toHaveAttribute('data-ownership', 'shared');
    expect(shared.className).toContain('border-dashed');
    expect(within(shared).getByText('읽기 전용')).toBeInTheDocument();
    expect(within(shared).getByText('김민호 / 출장')).toBeInTheDocument();
    expect(within(shared).getByText('2027-01-12 ~ 2027-01-14 종일')).toBeInTheDocument();
    expect(
      within(shared).getByRole('img', { name: '공유받은 일정, 김민호, 읽기 전용' }),
    ).toHaveAttribute('data-ownership', 'shared');

    const own = screen.getByRole('button', { name: /내 일정/ });
    expect(own).toHaveAttribute('data-ownership', 'own');
    expect(own.className).not.toContain('border-dashed');
    expect(within(own).queryByText('읽기 전용')).not.toBeInTheDocument();
    expect(within(own).getByRole('img', { name: '내 일정' })).toBeInTheDocument();
  });

  it('SCR-08: 필터 열이 왼쪽, 정렬과 목록이 오른쪽이고 데스크톱 행·모바일 카드 클래스를 함께 가진다', async () => {
    serve(() =>
      page([
        summary(1, {
          recurrence: { frequency: 'DAILY', weekdays: [], end: { type: 'NONE', untilDate: null } },
        }),
      ]),
    );
    const { container } = renderList();
    const row = await screen.findByRole('button', { name: /일정 1/ });

    const root = container.firstElementChild as HTMLElement;
    expect(root.className).toContain('flex-col');
    expect(root.className).toContain('lg:flex-row');
    // 필터(왼쪽 열)가 목록 구역보다 먼저, 모바일에서는 위에 놓인다
    const filter = root.querySelector('[data-filter-root]') as HTMLElement;
    const section = screen.getByRole('region', { name: '일정 목록' });
    expect(root.firstElementChild).toBe(filter);
    expect(filter.compareDocumentPosition(section) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(filter).getByText('필터 (0)')).toBeInTheDocument(); // 모바일 버튼
    expect(filter.querySelector('[data-filter-mobile]')?.className).toContain('lg:hidden');
    expect(filter.querySelector('[data-filter-desktop]')?.className).toContain('lg:block');
    // 정렬은 목록 구역 안(필터 시트 밖)이다
    expect(within(section).getByRole('combobox', { name: '정렬' })).toBeInTheDocument();
    // 행: 모바일 4줄(줄바꿈 flex-wrap, 제목 전체 폭) → 데스크톱 2줄(한 줄 nowrap)
    expect(row.firstElementChild?.className).toContain('flex-wrap');
    expect(row.firstElementChild?.className).toContain('lg:flex-nowrap');
    expect(row.lastElementChild?.className).toContain('flex-col');
    expect(row.lastElementChild?.className).toContain('lg:flex-row');
  });

  it('불러오는 중에는 자리 표시와 "불러오는 중"을 보이고 정렬은 쓸 수 있다', async () => {
    mockApi((call) =>
      call.path === '/schedule-filters'
        ? jsonResponse(200, OPTIONS)
        : new Promise<Response>(() => undefined),
    );
    renderList();
    expect((await screen.findAllByText('불러오는 중')).length).toBeGreaterThan(0);
    expect(screen.getByRole('combobox', { name: '정렬' })).toBeEnabled();
    expect(screen.getByRole('region', { name: '일정 목록' })).toHaveAttribute('aria-busy', 'true');
  });

  it('빈 상태: 등록된 일정이 없으면 안내와 [+ 일정 등록]이 있고 정렬은 숨긴다', async () => {
    const user = userEvent.setup();
    serve(() => page([]));
    renderList();

    expect(await screen.findByText('등록된 일정이 없습니다.')).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: '정렬' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '+ 일정 등록' }));
    expect(push).toHaveBeenCalledWith('/calendar?schedule=new');
  });

  it('빈 상태: 필터 결과가 없으면 [필터 초기화]가 있고 정렬은 유지되며 초기화는 정렬을 바꾸지 않는다', async () => {
    const user = userEvent.setup();
    setSearch('status=OVERDUE&sort=startDesc');
    serve(() => page([]));
    renderList();

    expect(await screen.findByText('조건에 맞는 일정이 없습니다.')).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: '정렬' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '필터 초기화' }));
    expect(replace).toHaveBeenLastCalledWith('/calendar?sort=startDesc');
  });

  it('실패: 안내와 [다시 시도]를 보이고, 다시 시도하면 불러오며 필터·정렬은 유지된다', async () => {
    const user = userEvent.setup();
    setSearch('status=OVERDUE&sort=endAsc');
    serve((_call, n) => (n === 0 ? problem(500, 'INTERNAL_ERROR') : page([summary(1)])));
    renderList();

    const alert = await screen.findByText('일정을 불러오지 못했습니다.');
    expect(alert).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: '정렬' })).toHaveValue('endAsc');

    await user.click(screen.getByRole('button', { name: '다시 시도' }));

    expect(await screen.findByText('일정 1')).toBeInTheDocument();
    expect(screen.queryByText('일정을 불러오지 못했습니다.')).not.toBeInTheDocument();
  });

  it('이어 받기만 실패하면 불러온 목록은 남고 [다시 시도]로 이어 받는다', async () => {
    const user = userEvent.setup();
    let failed = false;
    serve((call) => {
      if (!queryOf(call).get('cursor')) return page([summary(1)], 'c1');
      if (!failed) {
        failed = true;
        return problem(500, 'INTERNAL_ERROR');
      }
      return page([summary(2)]);
    });
    renderList();
    await screen.findByText('일정 1');

    await user.click(screen.getByRole('button', { name: '더 보기' }));
    expect(await screen.findByText('일정을 불러오지 못했습니다.')).toBeInTheDocument();
    expect(screen.getByText('일정 1')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText('일정 2')).toBeInTheDocument();
  });

  it('일정 변경 뒤 무효화(scheduleKeys.all)로 목록이 다시 불러와진다', async () => {
    const calls = serve(() => page([summary(1)]));
    const { client } = renderList();
    await screen.findByText('일정 1');
    const before = listCalls(calls).length;

    expect(scheduleKeys.list('startAsc', {})).toEqual(
      expect.arrayContaining([...scheduleKeys.all]),
    );
    await client.invalidateQueries({ queryKey: scheduleKeys.all });

    await waitFor(() => expect(listCalls(calls).length).toBe(before + 1));
  });
});

describe('FE-25: 목록 행 공유받은 일정 (FR-42, AC-48, NFR-33)', () => {
  it('NFR33: 행의 낭독 이름에 상태, 제목, 소유자, 읽기 전용, 기간이 들어 있고 access로 구분한다', async () => {
    serve(() =>
      page([
        summary(1, { title: '내 회의', progressStatus: 'IN_PROGRESS' }),
        summary(2, {
          title: '고객사 회의',
          access: 'SHARED_READ_ONLY',
          owner: { displayName: '김민호', initial: '김' },
          progressStatus: 'OVERDUE',
        }),
      ]),
    );
    renderList();

    const shared = await screen.findByRole('button', { name: /고객사 회의/ });
    const name = shared.getAttribute('aria-label') ?? shared.textContent ?? '';
    expect(name).toContain('기한 초과');
    expect(
      within(shared).getByRole('img', { name: '공유받은 일정, 김민호, 읽기 전용' }),
    ).toHaveClass('rounded-full');
    expect(within(shared).getByText('김민호 / 출장')).toBeInTheDocument();
    expect(within(shared).getByText('읽기 전용')).toBeInTheDocument();
    expect(shared).toHaveAttribute('data-ownership', 'shared');

    const own = screen.getByRole('button', { name: /내 회의/ });
    const badge = within(own).getByRole('img', { name: '내 일정' });
    expect(badge).toHaveTextContent('출');
    expect(badge).toHaveClass('rounded-sm');
    expect(within(own).getByText('진행 중')).toBeInTheDocument();
  });
});

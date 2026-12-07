// FE-17: 필터 패널·시트(FR-31~FR-35, FR-43, FR-44, EP-51, NFR-04, AC-40, AC-41, AC-45, AC-49, AC-50, Q-155, Q-164, Q-216)
import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession } from '@/shared/api';
import { useScheduleFilters } from '../hooks/useScheduleFilters';
import type { ScheduleFilterKind } from './ScheduleFilter';
import { ScheduleFilter } from './ScheduleFilter';
import {
  jsonResponse,
  loginAs,
  mockApi,
  newClient,
  problem,
  replace,
  push,
  setSearch,
} from '../testkit';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

const MINHO = '0190f3a0-0000-7000-8000-0000000000b1';
const CAT_BASIC = '0190f3a0-1000-7000-8000-000000000000';
const CAT_MINHO = '0190f3a0-1000-7000-8000-0000000000c1';
const OPTIONS = {
  sharers: [
    { value: 'me', displayName: null },
    { value: MINHO, displayName: '김민호' },
  ],
  categories: [
    { id: CAT_BASIC, name: '기본', owner: null },
    { id: CAT_MINHO, name: '출장', owner: { displayName: '김민호' } },
  ],
};

beforeEach(() => {
  loginAs();
  push.mockClear();
  replace.mockClear();
  setSearch('');
  mockApi((c) =>
    c.method === 'GET' && c.path === '/schedule-filters' ? jsonResponse(200, OPTIONS) : undefined,
  );
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
});

function Probe() {
  const f = useScheduleFilters();
  return (
    <>
      <output data-testid="count">{f.count}</output>
      <button onClick={() => f.dropIgnored({ sharer: [MINHO], category: [] })}>drop</button>
    </>
  );
}

function renderFilter(kind: ScheduleFilterKind = 'list', client = newClient()) {
  const view = render(
    <QueryClientProvider client={client}>
      <SessionProvider>
        <ScheduleFilter kind={kind} />
        <Probe />
      </SessionProvider>
    </QueryClientProvider>,
  );
  const desktop = () => view.container.querySelector<HTMLElement>('[data-filter-desktop]')!;
  const mobile = () => view.container.querySelector<HTMLElement>('[data-filter-mobile]')!;
  return { ...view, desktop, mobile, client };
}

const search = () => new URLSearchParams(window.location.search);

describe('데스크톱 패널', () => {
  it('FR31_EP51 선택지를 공유자 나 먼저, 카테고리는 표시 이름 / 카테고리명으로 보인다 (AC-40, AC-41)', async () => {
    const { desktop } = renderFilter();
    const panel = within(desktop());
    expect(await panel.findByRole('checkbox', { name: '김민호' })).toBeInTheDocument();
    const sharers = within(panel.getByRole('group', { name: /공유자/ })).getAllByRole('checkbox');
    expect(sharers.map((c) => c.closest('label')?.textContent)).toEqual(['나', '김민호']);
    const cats = within(panel.getByRole('group', { name: /카테고리/ })).getAllByRole('checkbox');
    expect(cats.map((c) => c.closest('label')?.textContent)).toEqual(['기본', '김민호 / 출장']);
    expect(panel.getByRole('heading', { name: '필터 (전체)' })).toBeInTheDocument();
    expect(panel.getByText('종류가 다르면 모두 만족', { exact: false })).toBeInTheDocument();
  });

  it('NFR04_선택이 즉시 주소에 반영되고 다시 렌더해도 유지된다', async () => {
    const user = userEvent.setup();
    const first = renderFilter();
    const panel = within(first.desktop());
    await user.click(await panel.findByRole('checkbox', { name: '김민호' }));
    await user.click(panel.getByRole('checkbox', { name: '나' }));
    await user.click(panel.getByRole('checkbox', { name: '김민호 / 출장' }));
    await user.click(panel.getByRole('checkbox', { name: '기한 초과' }));
    expect(search().getAll('sharer')).toEqual([MINHO, 'me']);
    expect(search().getAll('category')).toEqual([CAT_MINHO]);
    expect(search().getAll('status')).toEqual(['OVERDUE']);
    expect(replace).toHaveBeenCalled();
    expect(push).not.toHaveBeenCalled();
    expect(panel.getByRole('heading', { name: '필터 (4)' })).toBeInTheDocument();
    expect(panel.getByRole('group', { name: '공유자 (2개 선택)' })).toBeInTheDocument();

    first.unmount();
    const second = renderFilter();
    const again = within(second.desktop());
    expect(await again.findByRole('checkbox', { name: '김민호' })).toBeChecked();
    expect(again.getByRole('checkbox', { name: '나' })).toBeChecked();
    expect(again.getByRole('checkbox', { name: '기한 초과' })).toBeChecked();
    expect(again.getByRole('checkbox', { name: '기본' })).not.toBeChecked();

    await user.click(again.getByRole('checkbox', { name: '기한 초과' }));
    expect(search().has('status')).toBe(false);
  });

  it('Q303_오버레이·정렬 파라미터를 보존하고 초기화는 필터만 비운다 (FR35)', async () => {
    const user = userEvent.setup();
    setSearch(
      'schedule=0190f3a0-2000-7000-8000-000000000001&occurrence=2027-01-04&sort=startDesc&status=COMPLETED&from=2027-01-01&to=2027-01-31',
    );
    const { desktop } = renderFilter();
    const panel = within(desktop());
    await user.click(await panel.findByRole('checkbox', { name: '나' }));
    expect(search().get('schedule')).toBe('0190f3a0-2000-7000-8000-000000000001');
    expect(search().get('occurrence')).toBe('2027-01-04');
    expect(search().get('sort')).toBe('startDesc');
    expect(search().get('from')).toBe('2027-01-01');

    await user.click(panel.getByRole('button', { name: '초기화' }));
    expect(search().toString()).toBe(
      'schedule=0190f3a0-2000-7000-8000-000000000001&occurrence=2027-01-04&sort=startDesc',
    );
    expect(panel.getByRole('heading', { name: '필터 (전체)' })).toBeInTheDocument();
    expect(panel.getByLabelText('시작')).toHaveValue('');
  });

  it('Q216_ignoredFilters 값을 주소에서 지우고 지울 것이 없으면 이동하지 않는다', async () => {
    const user = userEvent.setup();
    setSearch(`sharer=me&sharer=${MINHO}&status=OVERDUE`);
    renderFilter();
    await user.click(screen.getByRole('button', { name: 'drop' }));
    expect(search().getAll('sharer')).toEqual(['me']);
    expect(search().getAll('status')).toEqual(['OVERDUE']);
    replace.mockClear();
    await user.click(screen.getByRole('button', { name: 'drop' }));
    expect(replace).not.toHaveBeenCalled();
  });

  it('선택지를 불러오지 못하면 오류와 다시 시도를 보이고 진행 상태는 계속 쓸 수 있다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi((c) =>
      c.path === '/schedule-filters'
        ? fail
          ? problem(500, 'INTERNAL_ERROR')
          : jsonResponse(200, OPTIONS)
        : undefined,
    );
    const { desktop } = renderFilter();
    const panel = within(desktop());
    expect(await panel.findByRole('alert')).toHaveTextContent('필터 선택지를 불러오지 못했습니다.');
    await user.click(panel.getByRole('checkbox', { name: '완료' }));
    expect(search().getAll('status')).toEqual(['COMPLETED']);
    fail = false;
    await user.click(panel.getByRole('button', { name: '다시 시도' }));
    expect(await panel.findByRole('checkbox', { name: '김민호' })).toBeInTheDocument();
    expect(panel.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('불러오는 동안 불러오는 중을 보인다', () => {
    mockApi(() => new Promise<Response>(() => {}));
    const { desktop } = renderFilter();
    expect(within(desktop()).getByRole('status')).toHaveTextContent('불러오는 중');
  });

  it('목록은 기간 입력과 전체 기준 안내, 캘린더는 기간 없이 회차 기준 안내를 보인다', () => {
    const list = renderFilter('list');
    expect(within(list.desktop()).getByText('반복 일정은 전체 기준')).toBeInTheDocument();
    expect(within(list.desktop()).getByLabelText('시작')).toBeInTheDocument();
    list.unmount();
    const cal = renderFilter('calendar');
    expect(within(cal.desktop()).getByText('반복 일정은 회차 기준')).toBeInTheDocument();
    expect(within(cal.desktop()).queryByLabelText('시작')).not.toBeInTheDocument();
  });

  it('기간은 둘 다 올바를 때만 주소에 담고 오류는 입력 아래에 보인다', async () => {
    const user = userEvent.setup();
    const { desktop } = renderFilter('list');
    const panel = within(desktop());
    const from = panel.getByLabelText('시작');
    const to = panel.getByLabelText('종료');
    await user.type(from, '2027-01-10');
    expect(search().has('from')).toBe(false);
    expect(panel.getByText('시작일과 종료일을 모두 입력해 주세요.')).toBeInTheDocument();
    await user.type(to, '2027-01-05');
    expect(search().has('to')).toBe(false);
    expect(panel.getByText('종료일은 시작일과 같거나 뒤여야 합니다.')).toBeInTheDocument();
    await user.clear(to);
    await user.type(to, '2027-01-31');
    expect(search().get('from')).toBe('2027-01-10');
    expect(search().get('to')).toBe('2027-01-31');
    expect(panel.getByRole('heading', { name: '필터 (1)' })).toBeInTheDocument();

    await user.clear(from);
    await user.type(from, '2027-13-01');
    expect(panel.getAllByText('날짜를 YYYY-MM-DD 형식으로 입력해 주세요.')).toHaveLength(1);
    await user.clear(to);
    await user.type(to, '20x');
    expect(panel.getAllByText('날짜를 YYYY-MM-DD 형식으로 입력해 주세요.')).toHaveLength(2);

    await user.clear(from);
    await user.clear(to);
    expect(search().has('from')).toBe(false);
    expect(search().has('to')).toBe(false);
  });

  it('접으면 [필터 (n)]만 남고 누르면 다시 펼친다', async () => {
    const user = userEvent.setup();
    setSearch('status=OVERDUE');
    const { desktop } = renderFilter();
    const panel = within(desktop());
    await user.click(panel.getByRole('button', { name: '접기' }));
    expect(panel.queryByRole('checkbox')).not.toBeInTheDocument();
    await user.click(panel.getByRole('button', { name: '필터 (1)' }));
    expect(panel.getByRole('checkbox', { name: '기한 초과' })).toBeChecked();
  });
});

describe('모바일 시트', () => {
  it('AC50_Q155_320px 구조: 시트 버튼은 lg 미만에서만, 패널은 lg 이상에서만 보인다', () => {
    const { mobile, desktop } = renderFilter();
    expect(mobile()).toHaveClass('lg:hidden');
    expect(desktop()).toHaveClass('hidden', 'lg:block');
    expect(within(mobile()).getByRole('button', { name: '필터 (0)' })).toBeInTheDocument();
  });

  it('Q164_[필터 (n)]에 선택 수가 보이고 시트 안에서 같은 선택지를 쓴다 (AC-50)', async () => {
    const user = userEvent.setup();
    setSearch(`sharer=me&status=OVERDUE`);
    const { mobile } = renderFilter();
    const opener = within(mobile()).getByRole('button', { name: '필터 (2)' });
    await user.click(opener);
    const sheet = within(await screen.findByRole('dialog', { name: '필터 (2)' }));
    expect(await sheet.findByRole('checkbox', { name: '김민호' })).toBeInTheDocument();
    expect(sheet.getByRole('checkbox', { name: '나' })).toBeChecked();
    expect(sheet.getByRole('checkbox', { name: '김민호 / 출장' })).toBeInTheDocument();
    expect(sheet.getByRole('checkbox', { name: '시작 전' })).toBeInTheDocument();
    expect(sheet.getByLabelText('시작')).toBeInTheDocument();
    expect(sheet.getByText('종류가 다르면 모두 만족', { exact: false })).toBeInTheDocument();

    await user.click(sheet.getByRole('checkbox', { name: '김민호' }));
    expect(search().getAll('sharer')).toEqual(['me', MINHO]);
    expect(screen.getByRole('dialog', { name: '필터 (3)' })).toBeInTheDocument();

    await user.click(sheet.getByRole('button', { name: '초기화' }));
    expect(search().toString()).toBe('');
    expect(screen.getByRole('dialog', { name: '필터 (0)' })).toBeInTheDocument();
    expect(sheet.getByRole('group', { name: '공유자 (전체)' })).toBeInTheDocument();
  });

  it('결과 보기와 Esc로 닫으면 [필터 (n)] 버튼으로 포커스가 돌아간다', async () => {
    const user = userEvent.setup();
    const { mobile } = renderFilter();
    const opener = within(mobile()).getByRole('button', { name: '필터 (0)' });
    await user.click(opener);
    await user.click(await screen.findByRole('button', { name: '결과 보기' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(opener).toHaveFocus();

    await user.click(opener);
    await screen.findByRole('dialog');
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(opener).toHaveFocus();
  });
});

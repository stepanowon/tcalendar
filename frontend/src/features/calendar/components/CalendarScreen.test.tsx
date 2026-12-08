// FE-19: SCR-07 캘린더(실제 FullCalendar를 jsdom에 그린다).
// 근거: UC-13, FR-27, FR-40~FR-44, EP-50, BR-17, BR-25, NFR-11, NFR-32, NFR-41, Q-91, Q-216, Q-298, AC-36, AC-46~AC-48, AC-81
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import {
  allDayOccurrence,
  jsonResponse,
  listBody,
  loginAs,
  mockApi,
  occurrence,
  push,
  renderWithProviders,
  replace,
  setSearch,
  sharedOccurrence,
} from '../testkit';
import { CalendarScreen } from './CalendarScreen';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

// 회원(뉴욕) 시간대로 2027-01-11(월) 08:00
const NOW = new Date('2027-01-11T13:00:00Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
  loginAs('America/New_York');
  push.mockClear();
  replace.mockClear();
  setSearch('');
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const occurrenceCalls = (calls: { path: string; search: string }[]) =>
  calls.filter((c) => c.path === '/calendar/occurrences');

/** 매주 수요일 반복의 회차(2027-01-13·20·27), 회차별 상태가 다르다(AC-47, BR-25) */
const weekly = [
  ['2027-01-13', 'COMPLETED'],
  ['2027-01-20', 'IN_PROGRESS'],
  ['2027-01-27', 'NOT_STARTED'],
] as const;
const weeklyItems = weekly.map(([date, progressStatus]) =>
  occurrence({
    recurring: true,
    occurrenceStartDate: date,
    progressStatus,
    completed: progressStatus === 'COMPLETED',
    period: {
      allDay: false,
      start: `${date}T10:00:00-05:00`,
      end: `${date}T10:30:00-05:00`,
      startDate: null,
      endDate: null,
    },
  }),
);

/** 월뷰 칩은 jsdom에서 칸 높이를 재지 못해 `visibility: hidden`으로 그려지므로 숨김 포함해 찾는다 */
async function chipsNamed(name: RegExp, root: HTMLElement = document.body): Promise<HTMLElement[]> {
  // 숨김 상태에서는 이름 계산이 비므로 낭독용 이름 글자(sr-only)로 찾아 칩(role=button)을 돌려준다
  const texts = await within(root).findAllByText(name, { selector: 'span.sr-only' });
  return texts.map((el) => el.closest('[role=button]') as HTMLElement);
}

async function renderScreen(search = '', items = weeklyItems) {
  setSearch(search);
  const calls = mockApi((c) =>
    c.path === '/calendar/occurrences' ? jsonResponse(200, listBody(items)) : undefined,
  );
  const view = renderWithProviders(<CalendarScreen />);
  // 지연 로딩한 격자가 그려질 때까지
  await screen.findByRole('table', {}, { timeout: 5000 });
  return { ...view, calls };
}

describe('조회 범위와 주소(EP-50)', () => {
  it('FR40_월뷰는 6주 격자 범위를 보낸다(2027-01 → 2026-12-27 ~ 2027-02-06)', async () => {
    const { calls } = await renderScreen('');
    await waitFor(() => expect(occurrenceCalls(calls)).toHaveLength(1));
    expect(occurrenceCalls(calls)[0]?.search).toBe('from=2026-12-27&to=2027-02-06');
  });

  it('주뷰·일뷰 범위, 필터와 함께 보내고 목록용 기간 파라미터는 싣지 않는다', async () => {
    const { calls } = await renderScreen(
      'view=week&date=2027-01-13&sharer=me&status=OVERDUE&from=2027-02-01&to=2027-02-05',
    );
    await waitFor(() => expect(occurrenceCalls(calls)).toHaveLength(1));
    expect(occurrenceCalls(calls)[0]?.search).toBe(
      'from=2027-01-10&to=2027-01-16&sharer=me&status=OVERDUE',
    );
  });

  it('일뷰는 그 하루', async () => {
    const { calls } = await renderScreen('view=day&date=2027-01-13');
    await waitFor(() => expect(occurrenceCalls(calls)).toHaveLength(1));
    expect(occurrenceCalls(calls)[0]?.search).toBe('from=2027-01-13&to=2027-01-13');
  });

  it('Q216_서버가 선택지에 없다고 알린 필터 값은 주소에서 지우고 다시 조회한다', async () => {
    setSearch('sharer=gone&sharer=me');
    const calls = mockApi((c) => {
      if (c.path !== '/calendar/occurrences') return undefined;
      return jsonResponse(
        200,
        listBody([], {
          ignoredFilters: { sharer: c.search.includes('gone') ? ['gone'] : [], category: [] },
        }),
      );
    });
    renderWithProviders(<CalendarScreen />);
    await waitFor(() => expect(replace).toHaveBeenCalled());
    expect(window.location.search).toBe('?sharer=me');
    await waitFor(() => expect(occurrenceCalls(calls).length).toBeGreaterThanOrEqual(2));
    expect(occurrenceCalls(calls).at(-1)?.search).toBe('from=2026-12-27&to=2027-02-06&sharer=me');
  });
});

describe('이동과 뷰 전환(AC-46)', () => {
  it('AC46_이전·다음·오늘과 월·주·일 전환은 주소의 뷰·날짜를 바꾸고 필터는 지킨다', async () => {
    const user = userEvent.setup();
    const { calls } = await renderScreen('status=OVERDUE&view=month&date=2027-01-11');
    expect(screen.getByRole('heading', { name: '2027-01' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '다음 달' }));
    expect(window.location.search).toBe('?status=OVERDUE&view=month&date=2027-02-11');
    expect(await screen.findByRole('heading', { name: '2027-02' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '이전 달' }));
    expect(window.location.search).toBe('?status=OVERDUE&view=month&date=2027-01-11');

    await user.click(screen.getByRole('button', { name: '주' }));
    expect(window.location.search).toBe('?status=OVERDUE&view=week&date=2027-01-11');
    expect(
      await screen.findByRole('heading', { name: '2027-01-10 ~ 2027-01-16' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '주' })).toHaveAttribute('aria-pressed', 'true');

    await user.click(screen.getByRole('button', { name: '다음 주' }));
    expect(window.location.search).toContain('date=2027-01-18');

    await user.click(screen.getByRole('button', { name: '일' }));
    expect(await screen.findByRole('heading', { name: '2027-01-18 (월)' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '이전 날' }));
    expect(window.location.search).toContain('date=2027-01-17');

    // 오늘은 회원 시간대(뉴욕)의 오늘이다
    await user.click(screen.getByRole('button', { name: '오늘' }));
    expect(window.location.search).toContain('date=2027-01-11');

    // 새 기간마다 새로 조회한다
    await waitFor(() => expect(occurrenceCalls(calls).length).toBeGreaterThanOrEqual(5));
    expect(occurrenceCalls(calls).every((c) => c.search.includes('status=OVERDUE'))).toBe(true);
    // 월·주·일뷰를 차례로 그린다(주·일뷰는 15분 칸 96행). 전체 시험을 병렬로 돌릴 때 기본 5초를 넘을 수 있다
  }, 15_000);

  it('Q91_월뷰·주뷰는 일요일부터 시작한다', async () => {
    await renderScreen('view=week&date=2027-01-13');
    const headers = screen.getAllByRole('columnheader');
    expect(headers[0]).toHaveAttribute('data-date', '2027-01-10');
    expect(headers.at(-1)).toHaveAttribute('data-date', '2027-01-16');
    expect(within(headers[0]!).getByText('일 10')).toBeInTheDocument();
  });

  it('Q91_월뷰 격자의 첫 칸은 일요일이고 6주(42칸)다', async () => {
    const { container } = await renderScreen('view=month&date=2027-01-13');
    const cells = Array.from(container.querySelectorAll('[role=cell][data-date]'));
    expect(cells).toHaveLength(42);
    expect(cells[0]).toHaveAttribute('data-date', '2026-12-27');
    expect(cells.at(-1)).toHaveAttribute('data-date', '2027-02-06');
  });
});

describe('오늘 표시와 현재 시각 선(Q-298, NFR-32)', () => {
  it('Q298_월뷰 오늘 칸에 글자 "오늘"과 강조, 모바일 표기 <11>이 있다', async () => {
    const { container } = await renderScreen('view=month&date=2027-01-13');
    expect(screen.getByText('오늘', { selector: 'span' })).toBeInTheDocument();
    expect(screen.getByText('<11>')).toBeInTheDocument();
    expect(container.querySelector('[data-today]')).toHaveClass('rounded-full');
    const cell = container.querySelector('[role=cell][data-date="2027-01-11"]') as HTMLElement;
    expect(cell).toHaveAttribute('aria-current', 'date');
    expect(within(cell).getByText('2027년 1월 11일')).toBeInTheDocument();
    // 월뷰에는 현재 시각 선이 없다
    expect(container.querySelector('.tc-now-line')).toBeNull();
  });

  it('Q298_주뷰에서 오늘이 보이면 현재 시각 선과 낭독용 시각이 있고 오늘 머리글에 "오늘"이 있다', async () => {
    const { container } = await renderScreen('view=week&date=2027-01-13');
    await waitFor(() => expect(container.querySelector('.tc-now-line')).not.toBeNull());
    expect(screen.getByText('현재 시각 08:00')).toBeInTheDocument();
    const header = screen
      .getAllByRole('columnheader')
      .find((h) => h.dataset.date === '2027-01-11')!;
    expect(within(header).getByText('월 11')).toBeInTheDocument();
    expect(within(header).getByText('오늘')).toBeInTheDocument();
  });

  it('Q298_일뷰도 오늘이면 현재 시각 선, 오늘이 보이지 않으면 없다', async () => {
    const today = await renderScreen('view=day&date=2027-01-11');
    await waitFor(() => expect(today.container.querySelector('.tc-now-line')).not.toBeNull());
    today.unmount();

    const other = await renderScreen('view=week&date=2027-02-17');
    expect(other.container.querySelector('.tc-now-line')).toBeNull();
    expect(screen.queryByText(/현재 시각/)).toBeNull();
  });

  it('NFR41_오늘은 회원 시간대 기준이다(서울이면 같은 순간이 이튿날 오전)', async () => {
    clearSession();
    loginAs('Asia/Seoul');
    vi.setSystemTime(new Date('2027-01-11T20:00:00Z')); // 서울 2027-01-12 05:00
    await renderScreen('view=week');
    expect(screen.getByRole('heading', { name: '2027-01-10 ~ 2027-01-16' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '오늘' })).toBeInTheDocument();
    const header = screen
      .getAllByRole('columnheader')
      .find((h) => h.dataset.date === '2027-01-12')!;
    expect(within(header).getByText('오늘')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText('현재 시각 05:00')).toBeInTheDocument());
  });
});

describe('일정 표시(FR-27, FR-41, FR-42, BR-17, BR-25)', () => {
  it('AC47_매주 수요일 반복의 회차가 모든 수요일에 회차별 상태로 보인다', async () => {
    const { container } = await renderScreen('view=month&date=2027-01-13');
    const chips = await chipsNamed(/^주간 1:1,/);
    expect(chips).toHaveLength(3);
    const byDate = (date: string) =>
      container.querySelector(`[role=cell][data-date="${date}"]`) as HTMLElement;
    expect((await chipsNamed(/완료, 반복$/, byDate('2027-01-13')))[0]).toBeInTheDocument();
    expect((await chipsNamed(/진행 중, 반복$/, byDate('2027-01-20')))[0]).toBeInTheDocument();
    expect((await chipsNamed(/시작 전, 반복$/, byDate('2027-01-27')))[0]).toBeInTheDocument();
    // 수요일이 아닌 날에는 없다
    expect(within(byDate('2027-01-14')).queryByText(/주간 1:1/)).toBeNull();
  });

  it('AC48_내 일정은 사각 배지, 공유받은 일정은 원형 배지와 낭독 이름의 읽기 전용으로 구분된다', async () => {
    const { container } = await renderScreen('view=week&date=2027-01-13', [
      allDayOccurrence({ title: '부산 출장' }),
      sharedOccurrence(),
      occurrence(),
    ]);
    const [shared] = await chipsNamed(/^고객사 화상 회의,.*공유받은 일정, 김민호, 읽기 전용$/);
    expect(shared).toBeInTheDocument();
    expect((await chipsNamed(/^부산 출장,.*읽기 전용$/))[0]).toBeInTheDocument();
    const [own] = await chipsNamed(/^주간 1:1, 2027-01-13 10:00 ~ 10:30, 시작 전$/);
    expect(own!.querySelector('[data-ownership="own"]')).not.toBeNull();
    expect(shared!.querySelector('[data-ownership="shared"]')).not.toBeNull();
    expect(shared!.className).toContain('border-dashed');
    expect(own!.className).not.toContain('border-dashed');
    expect(container.querySelectorAll('[data-ownership="shared"]').length).toBeGreaterThanOrEqual(
      2,
    );
  });

  it('AC36_NFR41_받은 현지 시각이 그대로 배치된다(01:00은 01:00 줄, 10:00은 10:00 줄)', async () => {
    const { container } = await renderScreen('view=week&date=2027-01-13', [
      sharedOccurrence(), // 뉴욕 01:00~02:00 (서울 15:00 회의)
      occurrence(), // 뉴욕 10:00~10:30
    ]);
    const column = (date: string) =>
      container.querySelector(`[role=cell][data-date="${date}"] [role=list]`)!;
    const tops = async () => {
      const items = await waitFor(() => {
        const list = Array.from(column('2027-01-13').querySelectorAll('[role=listitem]'));
        expect(list).toHaveLength(2);
        return list as HTMLElement[];
      });
      return Object.fromEntries(
        items.map((el) => [el.textContent?.includes('고객사') ? 'shared' : 'own', el.style.top]),
      );
    };
    const t = await tops();
    // 시간당 같은 간격이라 10:00은 01:00의 10배 위치다
    expect(parseFloat(t.own!)).toBe(parseFloat(t.shared!) * 10);
    expect(parseFloat(t.shared!)).toBeGreaterThan(0);
  });

  it('종일 일정은 종일 줄에, 날을 가로질러 이어진다', async () => {
    await renderScreen('view=week&date=2027-01-13', [allDayOccurrence()]);
    const [chip] = await chipsNamed(/^부산 출장, 2027-01-12 ~ 2027-01-14 종일/);
    expect(chip).toHaveAttribute('role', 'button');
    expect(screen.getByText('종일', { selector: '[class*="fc-"]' })).toBeInTheDocument();
  });
});

describe('칩·칸 선택', () => {
  it('Q166_칩을 누르면 상세(SCR-09)를 연다: 반복은 회차를 지정한다', async () => {
    const user = userEvent.setup();
    await renderScreen('view=month&date=2027-01-13');
    const chips = await chipsNamed(/^주간 1:1,/);
    await user.click(chips[1]!);
    expect(push).toHaveBeenCalledTimes(1);
    const href = push.mock.calls[0]![0];
    const params = new URLSearchParams(href.split('?')[1]);
    expect(params.get('schedule')).toBe(weeklyItems[1]!.scheduleId);
    expect(params.get('occurrence')).toBe('2027-01-20');
    expect(params.get('view')).toBe('month'); // 보던 뷰·날짜는 그대로
  });

  it('단일 일정은 회차 없이 연다, Enter로도 열린다', async () => {
    const user = userEvent.setup();
    await renderScreen('view=week&date=2027-01-13', [occurrence()]);
    const chip = await screen.findByRole('button', { name: /^주간 1:1,/ });
    chip.focus();
    await user.keyboard('{Enter}');
    expect(push).toHaveBeenCalledTimes(1);
    const params = new URLSearchParams(push.mock.calls[0]![0].split('?')[1]);
    expect(params.get('schedule')).toBe(occurrence().scheduleId);
    expect(params.has('occurrence')).toBe(false);
  });
});

describe('상태: 불러오는 중, 오류, 빈 기간(와이어프레임 5.7절, 6.8절)', () => {
  it('NFR11_불러오는 중에도 도구 줄과 격자 윤곽을 먼저 그린다', async () => {
    setSearch('');
    mockApi((c) =>
      c.path === '/calendar/occurrences' ? (new Promise(() => {}) as never) : undefined,
    );
    // 응답이 오지 않는 요청
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) =>
        url.includes('/calendar/occurrences')
          ? new Promise<Response>(() => {})
          : Promise.resolve(jsonResponse(200, { sharers: [], categories: [] })),
      ),
    );
    renderWithProviders(<CalendarScreen />);
    expect(screen.getByRole('button', { name: '다음 달' })).toBeInTheDocument();
    expect(screen.getAllByText('불러오는 중').length).toBeGreaterThan(0);
    await screen.findByRole('table', {}, { timeout: 5000 });
    expect(screen.getByRole('region', { name: '캘린더 격자' })).toBeInTheDocument();
  });

  it('오류: 안내와 [다시 시도], 뷰·날짜·필터는 유지한다', async () => {
    const user = userEvent.setup();
    setSearch('view=week&date=2027-01-13&status=OVERDUE');
    let fail = true;
    const calls = mockApi((c) => {
      if (c.path !== '/calendar/occurrences') return undefined;
      return fail
        ? jsonResponse(500, { status: 500, code: 'INTERNAL_ERROR' })
        : jsonResponse(200, listBody([occurrence()]));
    });
    renderWithProviders(<CalendarScreen />);
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('일정을 불러오지 못했습니다.');
    expect(window.location.search).toBe('?view=week&date=2027-01-13&status=OVERDUE');
    fail = false;
    await user.click(within(alert).getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByRole('button', { name: /^주간 1:1,/ })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(occurrenceCalls(calls)).toHaveLength(2);
  });

  it('빈 기간: 안내와 [+ 일정 등록](그 날짜로 등록 폼)', async () => {
    const user = userEvent.setup();
    await renderScreen('view=month&date=2027-01-13', []);
    expect(await screen.findByText('이 기간에 일정이 없습니다.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '+ 일정 등록' }));
    const params = new URLSearchParams(push.mock.calls[0]![0].split('?')[1]);
    expect(params.get('schedule')).toBe('new');
    expect(params.get('startDate')).toBe('2027-01-13');
  });

  it('AC81_필터가 걸려 비면 "조건에 맞는 일정이 없습니다."와 [필터 초기화]', async () => {
    const user = userEvent.setup();
    await renderScreen('view=month&date=2027-01-13&status=OVERDUE', []);
    expect(await screen.findByText('조건에 맞는 일정이 없습니다.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '필터 초기화' }));
    expect(window.location.search).toBe('?view=month&date=2027-01-13');
  });
});

describe('필터 패널과 범례(FR-43, FR-44, NFR-02)', () => {
  it('필터 패널(캘린더 기준 문구)과 [필터 (n)] 버튼이 같은 컴포넌트로 배치된다', async () => {
    await renderScreen('sharer=me&status=OVERDUE');
    expect((await screen.findAllByRole('button', { name: '필터 (2)' })).length).toBeGreaterThan(0);
    expect(screen.getAllByText('반복 일정은 회차 기준').length).toBeGreaterThan(0);
  });

  it('모바일은 [범례 보기]로 범례를 열고 닫는다', async () => {
    const user = userEvent.setup();
    await renderScreen('');
    const toggle = screen.getByRole('button', { name: '범례 보기' });
    const legend = screen.getByRole('region', { name: '범례' });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(within(legend).getByRole('list')).toHaveClass('hidden');
    await user.click(toggle);
    expect(screen.getByRole('button', { name: '범례 닫기' })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
    expect(within(legend).getByRole('list')).not.toHaveClass('hidden');
    expect(within(legend).getByText('내 일정')).toBeInTheDocument();
    expect(within(legend).getByText(/공유받은 일정 \(읽기 전용\)/)).toBeInTheDocument();
    for (const label of ['시작 전', '진행 중', '완료', '기한 초과']) {
      expect(within(legend).getByText(label)).toBeInTheDocument();
    }
  });

  it('AC50_NFR02_페이지 가로 스크롤을 막는 배치(격자 영역은 min-w-0, 넘침은 격자 안에서만)', async () => {
    const { container } = await renderScreen('view=week&date=2027-01-13');
    const region = screen.getByRole('region', { name: '캘린더 격자' });
    expect(region).toHaveClass('min-w-0', 'overflow-x-auto');
    // 주뷰 격자는 최소 폭(시간 축 44 + 7열 × 56 = 436px)을 가져 모바일에서 이 영역 안에서만 가로로 민다
    expect((container.querySelector('.tc-calendar') as HTMLElement).style.minWidth).toBe('436px');
    expect(container.firstElementChild).toHaveClass('min-w-0');
    expect(container.querySelector('.tc-calendar')).toHaveClass('min-w-0');
  });

  it('Q298_NFR02_일정 칩 "오늘" 표기 등 상태 기호는 글자 라벨을 낭독기에 준다', async () => {
    await renderScreen('view=week&date=2027-01-13', [occurrence({ progressStatus: 'OVERDUE' })]);
    const chip = await screen.findByRole('button', { name: /기한 초과/ });
    expect(chip).toBeInTheDocument();
  });
});

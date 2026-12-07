// FE-19: 격자 누름이 화면 동작으로 이어지는 부분(빈 날짜·시간 → SCR-10, 칩 → SCR-09, 모바일 "선택한 날").
// jsdom은 격자 좌표 기반 누름을 만들지 못해 격자를 대역으로 바꾸고 핸들러를 직접 부른다.
import { act, screen, waitFor, within } from '@testing-library/react';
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

type StubProps = {
  view: string;
  date: string;
  events: { id: string; title: string }[];
  isDesktop: boolean;
  selectedDate: string | null;
  handlers: import('./gridOptions').GridHandlers;
};
const grid: { current: StubProps | null } = { current: null };
vi.mock('./CalendarGrid', () => ({
  default: (props: StubProps) => {
    grid.current = props;
    return (
      <div data-testid="grid" data-view={props.view} data-selected={props.selectedDate ?? ''}>
        {props.events.map((e) => (
          <span key={e.id}>{e.title}</span>
        ))}
      </div>
    );
  },
}));

function stubMatchMedia(desktop: boolean) {
  vi.stubGlobal(
    'matchMedia',
    vi.fn((query: string) => ({
      matches: desktop,
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  );
}

const params = (href: string) => new URLSearchParams(href.split('?')[1]);
const lastPush = () => params(push.mock.calls.at(-1)![0]);

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2027-01-11T13:00:00Z'));
  loginAs('America/New_York');
  push.mockClear();
  replace.mockClear();
  grid.current = null;
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

async function renderScreen(
  search: string,
  desktop: boolean,
  items = [sharedOccurrence(), occurrence()],
) {
  stubMatchMedia(desktop);
  setSearch(search);
  mockApi((c) =>
    c.path === '/calendar/occurrences' ? jsonResponse(200, listBody(items)) : undefined,
  );
  const view = renderWithProviders(<CalendarScreen />);
  await screen.findByTestId('grid');
  await waitFor(() => expect(grid.current?.events).toHaveLength(items.length));
  return view;
}

const handlers = () => grid.current!.handlers;

describe('빈 날짜·시간 선택(SCR-10, 와이어프레임 5.7절 ④)', () => {
  it('데스크톱 월뷰: 빈 칸을 누르면 그 날짜로 등록 폼을 연다', async () => {
    await renderScreen('view=month&date=2027-01-11&sharer=me', true);
    act(() => handlers().onDateClick({ date: '2027-01-13' }));
    const p = lastPush();
    expect(p.get('schedule')).toBe('new');
    expect(p.get('startDate')).toBe('2027-01-13');
    expect(p.has('startTime')).toBe(false);
    expect(p.get('sharer')).toBe('me'); // 필터는 보존
  });

  it.each([true, false])(
    '주·일뷰(데스크톱=%s): 시간 칸을 누르면 날짜와 시작 시각이 채워진다',
    async (desktop) => {
      await renderScreen('view=week&date=2027-01-11', desktop);
      act(() => handlers().onDateClick({ date: '2027-01-13', time: '09:00' }));
      const p = lastPush();
      expect(p.get('schedule')).toBe('new');
      expect(p.get('startDate')).toBe('2027-01-13');
      expect(p.get('startTime')).toBe('09:00');
    },
  );
});

describe('칩 선택(SCR-09)', () => {
  it('반복 회차는 회차 날짜와 함께, 단일 일정은 일정만 지정해 연다', async () => {
    await renderScreen('view=week&date=2027-01-11', true);
    act(() =>
      handlers().onEventClick(occurrence({ recurring: true, occurrenceStartDate: '2027-01-20' })),
    );
    expect(lastPush().get('occurrence')).toBe('2027-01-20');
    act(() => handlers().onEventClick(occurrence()));
    expect(lastPush().has('occurrence')).toBe(false);
    expect(lastPush().get('schedule')).toBe(occurrence().scheduleId);
  });
});

describe('모바일 월뷰의 "선택한 날"(와이어프레임 5.7절 ⑨, FR-44, AC-50)', () => {
  it('날짜를 누르면 격자 아래 그 날의 목록이 열리고 등록 폼은 열리지 않는다', async () => {
    const user = userEvent.setup();
    await renderScreen('view=month&date=2027-01-11', false, [
      allDayOccurrence(),
      sharedOccurrence(),
      occurrence(),
    ]);
    // 처음에는 기준 날짜(오늘)의 목록
    expect(
      within(screen.getByRole('region', { name: '선택한 날' })).getByRole('heading', {
        name: '2027-01-11 (월) 0건',
      }),
    ).toBeInTheDocument();
    expect(screen.getByText('이 날 일정이 없습니다.')).toBeInTheDocument();

    act(() => handlers().onDateClick({ date: '2027-01-13' }));
    expect(push).not.toHaveBeenCalled();
    const list = screen.getByRole('region', { name: '선택한 날' });
    expect(grid.current?.selectedDate).toBe('2027-01-13');
    expect(within(list).getByRole('heading', { name: '2027-01-13 (수) 3건' })).toBeInTheDocument();
    expect(within(list).getAllByRole('listitem')).toHaveLength(3);
    // 항목: 상태, 배지, 제목, 읽기 전용, 소유자 / 카테고리, 기간
    expect(within(list).getAllByText('김민호 / 출장', { selector: 'span' })).toHaveLength(2);
    expect(within(list).getByText('2027-01-12 ~ 2027-01-14 종일')).toBeInTheDocument();
    expect(within(list).getByText('2027-01-13 01:00 ~ 02:00')).toBeInTheDocument();
    expect(within(list).getByText('기본')).toBeInTheDocument();
    expect(within(list).getAllByText('읽기 전용').length).toBe(2);

    await user.click(within(list).getByRole('button', { name: '+ 이 날 일정 등록' }));
    expect(lastPush().get('startDate')).toBe('2027-01-13');
    await user.click(within(list).getByRole('button', { name: /주간 1:1/ }));
    expect(lastPush().get('schedule')).toBe(occurrence().scheduleId);
  });

  it('`+N건`: 모바일은 그 날을 고르고 데스크톱은 그 날의 일뷰로 간다', async () => {
    const mobile = await renderScreen('view=month&date=2027-01-11', false);
    act(() => handlers().onMore('2027-01-13'));
    expect(grid.current?.selectedDate).toBe('2027-01-13');
    expect(replace).not.toHaveBeenCalled();
    mobile.unmount();

    await renderScreen('view=month&date=2027-01-11', true);
    act(() => handlers().onMore('2027-01-13'));
    expect(window.location.search).toBe('?view=day&date=2027-01-13');
    // 데스크톱은 "선택한 날" 개념이 없다
    expect(grid.current?.selectedDate).toBeNull();
  });

  it('뷰나 기간을 옮기면 고른 날은 풀리고 기준 날짜의 목록으로 돌아간다', async () => {
    const user = userEvent.setup();
    await renderScreen('view=month&date=2027-01-11', false);
    act(() => handlers().onDateClick({ date: '2027-01-13' }));
    expect(grid.current?.selectedDate).toBe('2027-01-13');
    await user.click(screen.getByRole('button', { name: '다음 달' }));
    expect(grid.current?.selectedDate).toBe('2027-02-11');
  });

  it('주·일뷰에는 "선택한 날" 목록이 없다', async () => {
    await renderScreen('view=week&date=2027-01-11', false);
    expect(screen.queryByRole('region', { name: '선택한 날' })).toBeNull();
    expect(grid.current?.selectedDate).toBeNull();
  });
});

describe('주뷰 요일 머리글', () => {
  it('요일 머리글을 누르면 그 날의 일뷰로 간다(필터 보존)', async () => {
    await renderScreen('view=week&date=2027-01-11&status=OVERDUE', false);
    act(() => handlers().onHeaderDay('2027-01-14'));
    expect(window.location.search).toBe('?view=day&date=2027-01-14&status=OVERDUE');
  });
});

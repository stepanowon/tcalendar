// FE-20: 놓은 뒤의 화면 동작(EP-47 전송, 성공 토스트와 다시 불러오기, 실패 원위치와 사유). jsdom은 격자 좌표 끌기를
// 만들지 못해 격자를 대역으로 바꾸고 격자가 받은 `onMove`를 직접 부른다(라이브러리 `eventDrop`이 부르는 값과 같다).
import { act, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import {
  jsonResponse,
  listBody,
  loginAs,
  mockApi,
  occurrence,
  problem,
  renderWithProviders,
  SCHEDULE_ID,
  setSearch,
  type Call,
} from '../testkit';
import { CalendarScreen } from './CalendarScreen';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

type StubProps = {
  events: { id: string; title: string; start: string; end: string }[];
  onMove: (
    id: string,
    body: { startDate: string; startTime: string | null },
    revert: () => void,
  ) => void;
};
const grid: { current: StubProps | null } = { current: null };
vi.mock('./CalendarGrid', () => ({
  default: (props: StubProps) => {
    grid.current = props;
    return (
      <div data-testid="grid">
        {props.events.map((e) => (
          <span key={e.id} data-start={e.start} data-end={e.end}>
            {e.title}
          </span>
        ))}
      </div>
    );
  },
}));

beforeEach(() => {
  vi.stubGlobal(
    'matchMedia',
    vi.fn((query: string) => ({
      matches: true,
      media: query,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  );
  loginAs('America/New_York');
  grid.current = null;
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
});

const period = (start: string, end: string) => ({
  allDay: false,
  start: `${start}-05:00`,
  end: `${end}-05:00`,
  startDate: null,
  endDate: null,
});

const reschedules = (calls: Call[]) => calls.filter((c) => c.path.endsWith('/reschedule'));

async function renderMonth(items: ReturnType<typeof occurrence>[], reschedule: () => Response) {
  setSearch('view=month&date=2027-03-01');
  let list = items;
  const calls = mockApi((c) => {
    if (c.path === '/calendar/occurrences') return jsonResponse(200, listBody(list));
    if (c.path === `/schedules/${SCHEDULE_ID}/reschedule`) return reschedule();
    return undefined;
  });
  const view = renderWithProviders(<CalendarScreen />);
  await waitFor(() => expect(grid.current?.events).toHaveLength(items.length));
  return { ...view, calls, setList: (next: typeof items) => (list = next) };
}

describe('성공: 새 현지 시작만 보내고 다시 불러온다(AC-28)', () => {
  it('AC28_3/3 일정을 3/5로 놓으면 시작만 보내고 3/5 10:00~3/6 12:00으로 보인다', async () => {
    const original = occurrence({ period: period('2027-03-03T10:00:00', '2027-03-04T12:00:00') });
    const moved = occurrence({ period: period('2027-03-05T10:00:00', '2027-03-06T12:00:00') });
    const ctx = await renderMonth([original], () => {
      ctx.setList([moved]);
      return jsonResponse(200, {
        id: SCHEDULE_ID,
        title: moved.title,
        access: 'OWNER',
        period: moved.period,
      });
    });
    const revert = vi.fn();

    act(() =>
      grid.current!.onMove(SCHEDULE_ID, { startDate: '2027-03-05', startTime: '10:00' }, revert),
    );

    expect(
      await screen.findByText('일정을 옮겼습니다. 2027-03-05 10:00 ~ 2027-03-06 12:00'),
    ).toBeInTheDocument();
    expect(revert).not.toHaveBeenCalled();
    // 본문은 새 시작만: 종료·길이를 보내지 않는다(BR-23)
    const [req] = reschedules(ctx.calls);
    expect(req).toMatchObject({ method: 'POST', path: `/schedules/${SCHEDULE_ID}/reschedule` });
    const body: unknown = JSON.parse(req!.body);
    expect(body).toEqual({ startDate: '2027-03-05', startTime: '10:00' });
    // 캘린더가 다시 불러와져 격자에 새 기간이 전달된다
    await waitFor(() =>
      expect(grid.current!.events[0]).toMatchObject({
        start: '2027-03-05T10:00:00',
        end: '2027-03-06T12:00:00',
      }),
    );
    expect(ctx.calls.filter((c) => c.path === '/calendar/occurrences').length).toBeGreaterThan(1);
  });

  it('성공하면 일정 쿼리 전체(캘린더·목록·상세)를 무효화한다', async () => {
    const ctx = await renderMonth([occurrence()], () =>
      jsonResponse(200, { id: SCHEDULE_ID, period: occurrence().period }),
    );
    const spy = vi.spyOn(ctx.client, 'invalidateQueries');
    act(() =>
      grid.current!.onMove(SCHEDULE_ID, { startDate: '2027-01-14', startTime: '10:00' }, vi.fn()),
    );
    await screen.findByText(/일정을 옮겼습니다\./);
    expect(spy).toHaveBeenCalledWith({ queryKey: ['schedules'] });
  });
});

describe('실패: 원위치와 이유 안내(NFR-53)', () => {
  it('AC90_뉴욕 B를 3/14로 놓으면 원위치하고 이유가 1초 안에 보인다', async () => {
    const b = occurrence({ period: period('2027-03-13T02:30:00', '2027-03-13T03:15:00') });
    const ctx = await renderMonth([b], () =>
      problem(422, 'VALIDATION_FAILED', [
        {
          field: 'period',
          code: 'START_AFTER_END',
          params: {
            resolvedStart: '2027-03-14T03:30:00-04:00',
            resolvedEnd: '2027-03-14T03:15:00-04:00',
          },
        },
      ]),
    );
    const revert = vi.fn();
    const t0 = performance.now();

    act(() =>
      grid.current!.onMove(SCHEDULE_ID, { startDate: '2027-03-14', startTime: '02:30' }, revert),
    );

    const alert = await screen.findByRole('alert');
    expect(performance.now() - t0).toBeLessThan(1000);
    expect(alert).toHaveTextContent(
      '옮기지 못했습니다. (정해진 시작 03:30이 종료 03:15보다 늦어 저장할 수 없습니다.) 일정 수정에서 날짜를 바꿀 수 있습니다.',
    );
    expect(revert).toHaveBeenCalledTimes(1);
    // 이전 기간 그대로(변경 없음)
    expect(grid.current!.events[0]).toMatchObject({
      start: '2027-03-13T02:30:00',
      end: '2027-03-13T03:15:00',
    });
    expect(reschedules(ctx.calls)).toHaveLength(1);
  });

  it.each([
    [422, 'SCHEDULE_NOT_MOVABLE', '반복 일정은 끌어서 옮길 수 없습니다'],
    [429, 'RATE_LIMITED', '잠시 뒤 다시 시도해 주세요.'],
  ])('%s %s는 원위치하고 사유를 안내한다(다시 불러오지 않는다)', async (status, code, reason) => {
    const ctx = await renderMonth([occurrence()], () => problem(status, code));
    const revert = vi.fn();
    act(() =>
      grid.current!.onMove(SCHEDULE_ID, { startDate: '2027-01-14', startTime: '10:00' }, revert),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent(`(${reason})`);
    expect(revert).toHaveBeenCalledTimes(1);
    expect(ctx.calls.filter((c) => c.path === '/calendar/occurrences')).toHaveLength(1);
  });

  it.each([
    [409, 'CONCURRENT_MODIFICATION', '다른 곳에서 일정이 먼저 바뀌었습니다'],
    [404, 'SCHEDULE_NOT_FOUND', '일정을 찾을 수 없습니다.'],
  ])('%s %s는 원위치하고 화면을 다시 불러온다', async (status, code, reason) => {
    const ctx = await renderMonth([occurrence()], () => problem(status, code));
    const revert = vi.fn();
    act(() =>
      grid.current!.onMove(SCHEDULE_ID, { startDate: '2027-01-14', startTime: '10:00' }, revert),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent(`(${reason})`);
    expect(revert).toHaveBeenCalledTimes(1);
    await waitFor(() =>
      expect(ctx.calls.filter((c) => c.path === '/calendar/occurrences').length).toBeGreaterThan(1),
    );
  });
});

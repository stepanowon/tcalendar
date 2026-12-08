// FE-20: 끌기 설정(내 단일 일정만, 15분 스냅, 길게 눌러 시작, 놓을 곳 검사, 놓기 → 요청).
// jsdom은 격자 좌표 끌기를 만들지 못해 라이브러리가 부르는 핸들러를 같은 모양의 값으로 직접 부른다.
import { describe, expect, it, vi } from 'vitest';
import { occurrence, sharedOccurrence } from '../testkit';
import { toCalendarEvent, type OccurrenceItem } from '../model/occurrence';
import {
  buildGridOptions,
  DRAG_LONG_PRESS_MS,
  DRAG_SNAP,
  eventClass,
  minorSlotClass,
  SLOT_HEIGHT,
  type DragContext,
} from './gridOptions';

const utc = (s: string) => new Date(`${s}Z`);

function setup(view: 'month' | 'week' | 'day' = 'month') {
  const drag: DragContext = { onMove: vi.fn(), onHint: vi.fn(), onActive: vi.fn() };
  const opts = buildGridOptions({
    view,
    isDesktop: true,
    selectedDate: null,
    now: () => utc('2027-03-01T09:00:00'),
    handlers: {
      onEventClick: vi.fn(),
      onDateClick: vi.fn(),
      onMore: vi.fn(),
      onHeaderDay: vi.fn(),
    },
    drag,
  });
  return { opts, drag };
}
const fn = (v: unknown) => v as (...a: unknown[]) => unknown;

const eventInfo = (item: OccurrenceItem, start: Date | null, allDay = false) => {
  const revert = vi.fn();
  return {
    revert,
    info: { event: { start, allDay, extendedProps: { occurrence: item } }, revert } as never,
  };
};

describe('끌기 설정(Q-87)', () => {
  it('Q288_시간 행은 15분 칸 12px 넷이 모인 48px이고 시각 글자와 선은 1시간마다다', () => {
    for (const v of ['week', 'day'] as const) {
      const o = setup(v).opts;
      expect(o.slotDuration).toBe('00:15:00');
      expect(o.slotMinHeight).toBe(SLOT_HEIGHT);
      expect(SLOT_HEIGHT * 4).toBe(48);
      expect(o.slotHeaderInterval).toBe('01:00:00');
      expect(o.slotLaneClass).toBe(minorSlotClass);
      expect(o.slotHeaderClass).toBe(minorSlotClass);
    }
    expect(minorSlotClass({ isMinor: true })).toContain('border-t-transparent');
    expect(minorSlotClass({ isMinor: false })).toBe('');
  });
  it('E2E SC-33 4b_칸 길이가 끌기 단위와 같다(제자리에 놓으면 이동량 0)', () => {
    // FullCalendar 7.1.5는 끌기 시작 칸을 누른 점에서, 이동 칸을 일정 가운데(일정 ∩ 칸)에서 계산한다.
    // 칸이 끌기 단위보다 길면 두 점이 다른 단위를 가리켜 잡은 위치만큼 시각이 바뀐다
    for (const v of ['week', 'day'] as const) {
      const o = setup(v).opts;
      expect(o.slotDuration).toBe(o.snapDuration);
    }
  });
  it('Q87_주·일뷰 끌기 단위는 15분이고 월뷰는 칸 단위(스냅은 시간 칸에만 쓰인다)', () => {
    expect(DRAG_SNAP).toBe('00:15:00');
    for (const v of ['month', 'week', 'day'] as const) {
      expect(setup(v).opts.snapDuration).toBe('00:15:00');
    }
  });

  it('Q87_터치는 길게 눌러 시작하고 길이는 끌어서 바꾸지 않는다', () => {
    const { opts } = setup();
    expect(opts.longPressDelay).toBe(DRAG_LONG_PRESS_MS);
    expect(DRAG_LONG_PRESS_MS).toBeGreaterThan(0);
    expect(opts.eventStartEditable).toBe(true);
    expect(opts.eventDurationEditable).toBe(false);
  });

  it('끌기 연결이 없으면 끌기를 켜지 않는다', () => {
    const opts = buildGridOptions({
      view: 'month',
      isDesktop: true,
      selectedDate: null,
      now: () => new Date(0),
      handlers: {
        onEventClick: vi.fn(),
        onDateClick: vi.fn(),
        onMore: vi.fn(),
        onHeaderDay: vi.fn(),
      },
    });
    expect(opts.eventStartEditable).toBe(false);
    expect(opts.eventDrop).toBeUndefined();
  });
});

describe('끌 수 있는 일정(AC-29)', () => {
  it('AC29_반복 회차와 공유받은 일정은 이벤트 단위로 끌기가 꺼져 있다', () => {
    const events = [
      occurrence(),
      occurrence({ recurring: true, occurrenceStartDate: '2027-03-03' }),
      sharedOccurrence(),
    ].map((i) => toCalendarEvent(i)?.startEditable);
    expect(events).toEqual([true, false, false]);
  });

  it.each([
    ['반복 회차', occurrence({ recurring: true, occurrenceStartDate: '2027-03-03' })],
    ['공유받은 일정', sharedOccurrence()],
  ])('AC29_%s가 어떻게든 놓이면 서버에 보내지 않고 원위치한다', (_n, item) => {
    const { opts, drag } = setup();
    const { info, revert } = eventInfo(item, utc('2027-03-05T10:00:00'));
    fn(opts.eventDrop)(info);
    expect(drag.onMove).not.toHaveBeenCalled();
    expect(revert).toHaveBeenCalledTimes(1);
  });

  it('시작이 없는 놓기도 보내지 않고 원위치한다', () => {
    const { opts, drag } = setup();
    const { info, revert } = eventInfo(occurrence(), null);
    fn(opts.eventDrop)(info);
    expect(drag.onMove).not.toHaveBeenCalled();
    expect(revert).toHaveBeenCalled();
  });
});

describe('놓기 → 새 현지 시작만 전송(AC-28, BR-23)', () => {
  it('AC28_월뷰에서 3/5 칸에 놓으면 그 날짜와 원래 시각만 보낸다', () => {
    const { opts, drag } = setup();
    const item = occurrence();
    const { info, revert } = eventInfo(item, utc('2027-03-05T10:00:00'));
    fn(opts.eventDrop)(info);
    expect(drag.onMove).toHaveBeenCalledWith(
      item.scheduleId,
      { startDate: '2027-03-05', startTime: '10:00' },
      revert,
    );
    expect(revert).not.toHaveBeenCalled(); // 원위치는 서버가 거부했을 때만(훅이 부른다)
  });

  it('Q87_주뷰 15분 단위로 놓은 시각이 그대로 간다', () => {
    const { opts, drag } = setup('week');
    const { info } = eventInfo(occurrence(), utc('2027-03-09T14:15:00'));
    fn(opts.eventDrop)(info);
    expect(vi.mocked(drag.onMove).mock.calls[0]![1]).toEqual({
      startDate: '2027-03-09',
      startTime: '14:15',
    });
  });

  it('종일 일정은 startTime이 null이다', () => {
    const { opts, drag } = setup();
    const { info } = eventInfo(occurrence(), utc('2027-03-09T00:00:00'), true);
    fn(opts.eventDrop)(info);
    expect(vi.mocked(drag.onMove).mock.calls[0]![1]).toEqual({
      startDate: '2027-03-09',
      startTime: null,
    });
  });
});

describe('끌기 중 표시(Q-157, 6.6절 ①④⑤)', () => {
  it('시작하면 끌기 중이 되고 "끌어서 옮기세요"가 보이며, 끝나면 모두 지운다', () => {
    const { opts, drag } = setup();
    fn(opts.eventDragStart)({});
    expect(drag.onActive).toHaveBeenLastCalledWith(true);
    expect(drag.onHint).toHaveBeenLastCalledWith({ blocked: false, text: '끌어서 옮기세요' });
    fn(opts.eventDragStop)({});
    expect(drag.onActive).toHaveBeenLastCalledWith(false);
    expect(drag.onHint).toHaveBeenLastCalledWith(null);
  });

  it('④ 놓을 위치의 새 기간을 글자로 알리고 허용한다', () => {
    const { opts, drag } = setup();
    const span = {
      start: utc('2027-03-09T10:00:00'),
      end: utc('2027-03-09T11:00:00'),
      allDay: false,
    };
    expect(fn(opts.eventAllow)(span, { allDay: false })).toBe(true);
    expect(drag.onHint).toHaveBeenLastCalledWith({
      blocked: false,
      text: '2027-03-09 10:00 ~ 11:00 로 이동합니다 (놓으면 바로 저장)',
    });
  });

  it.each([
    ['시각 일정을 종일 칸에', false, true],
    ['종일 일정을 시각 칸에', true, false],
  ])('Q87_⑤ %s 놓을 수 없다(종일↔시각은 편집으로)', (_n, movingAllDay, spanAllDay) => {
    const { opts, drag } = setup('week');
    const span = { start: utc('2027-03-09T00:00:00'), end: null, allDay: spanAllDay };
    expect(fn(opts.eventAllow)(span, { allDay: movingAllDay })).toBe(false);
    expect(drag.onHint).toHaveBeenLastCalledWith({
      blocked: true,
      text: '여기에는 놓을 수 없습니다',
    });
  });
});

describe('칩 모양(스타일 가이드 7.7절)', () => {
  const info = (over: Record<string, unknown>) =>
    ({
      isDraggable: false,
      isDragging: false,
      isMirror: false,
      event: { extendedProps: { occurrence: occurrence() } },
      ...over,
    }) as never;

  it('끌 수 있는 칩만 grab 커서이고, 끌 수 없는 칩에는 금지 표시를 두지 않는다', () => {
    expect(eventClass(info({ isDraggable: true }))).toContain('cursor-grab');
    const fixed = eventClass(info({}));
    expect(fixed).not.toContain('cursor-');
    expect(fixed).not.toContain('not-allowed');
  });

  it('끌고 있는 칩은 그림자와 2px 강조 윤곽, 원래 자리는 투명도 없는 회색 점선 흔적', () => {
    const mirror = eventClass(info({ isMirror: true }));
    expect(mirror).toContain('shadow-raised');
    expect(mirror).toContain('outline-2');
    expect(mirror).toContain('outline-accent');
    expect(mirror).toContain('cursor-grabbing');
    const trace = eventClass(info({ isDragging: true }));
    expect(trace).toContain('border-dashed');
    expect(trace).toContain('bg-bg-subtle');
    expect(trace).not.toContain('opacity');
  });
});

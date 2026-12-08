// FE-19: 캘린더 설정(시간대 고정, 일요일 시작, 클래스, 핸들러). jsdom은 격자 좌표 누름을 만들지 못해 핸들러를 직접 부른다.
import { render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { allDayOccurrence, occurrence, sharedOccurrence } from '../testkit';
import type { OccurrenceItem } from '../model/occurrence';
import type { CalendarView } from '../model/period';
import {
  buildGridOptions,
  dateOf,
  dayCellClass,
  dayHeaderClass,
  eventClass,
  FC_VIEW_NAME,
  MONTH_MAX_EVENTS,
  parseClicked,
  WEEK_COLUMN_MIN_WIDTH,
  WEEK_GRID_MIN_WIDTH,
  type GridContext,
  type GridHandlers,
} from './gridOptions';

function handlers(): GridHandlers {
  return {
    onEventClick: vi.fn(),
    onDateClick: vi.fn(),
    onMore: vi.fn(),
    onHeaderDay: vi.fn(),
  };
}

function options(over: Partial<GridContext> = {}) {
  const h = handlers();
  const ctx: GridContext = {
    view: 'month',
    isDesktop: true,
    selectedDate: null,
    now: () => new Date(Date.UTC(2027, 0, 11, 8, 30)),
    handlers: h,
    ...over,
  };
  return { opts: buildGridOptions(ctx), h };
}

const asInfo = (item: OccurrenceItem, allDay = false) =>
  ({ event: { allDay, extendedProps: { occurrence: item } } }) as never;

// 옵션 값은 함수일 수도 있는 유니온이라 시험에서는 함수로 좁혀 부른다
function call<T>(fn: unknown, arg: unknown): T {
  return (fn as (a: unknown) => T)(arg);
}
const show = (node: ReactNode) => render(<div>{node}</div>);

describe('설정', () => {
  it('AC36_달력은 UTC 고정이라 받은 현지 값이 변환되지 않는다', () => {
    expect(options().opts.timeZone).toBe('UTC');
  });

  it('Q91_일요일에 시작하고 월뷰는 6주 고정, 도구 줄은 직접 만든다', () => {
    const { opts } = options();
    expect(opts.firstDay).toBe(0);
    expect(opts.fixedWeekCount).toBe(true);
    expect(opts.headerToolbar).toBe(false);
  });

  it('뷰 이름 대응', () => {
    expect(FC_VIEW_NAME).toEqual({
      month: 'dayGridMonth',
      week: 'timeGridWeek',
      day: 'timeGridDay',
    });
    (['month', 'week', 'day'] as CalendarView[]).forEach((view) =>
      expect(options({ view }).opts.initialView).toBe(FC_VIEW_NAME[view]),
    );
  });

  it('Q298_현재 시각 선은 주·일뷰에서만 켠다', () => {
    expect(options({ view: 'month' }).opts.nowIndicator).toBe(false);
    expect(options({ view: 'week' }).opts.nowIndicator).toBe(true);
    expect(options({ view: 'day' }).opts.nowIndicator).toBe(true);
  });

  it('Q298_지금은 회원 시간대의 현지 값(UTC 필드)이다', () => {
    const { opts } = options();
    expect(call<Date>(opts.now, undefined).toISOString()).toBe('2027-01-11T08:30:00.000Z');
  });

  it('월뷰 칸의 칩 수는 데스크톱 3개, 모바일 2개이고 주·일뷰는 제한이 없다', () => {
    expect(options({ isDesktop: true }).opts.dayMaxEvents).toBe(MONTH_MAX_EVENTS.desktop);
    expect(options({ isDesktop: false }).opts.dayMaxEvents).toBe(MONTH_MAX_EVENTS.mobile);
    expect(options({ view: 'week' }).opts.dayMaxEvents).toBe(false);
  });

  it('FR44_모바일 주뷰는 열 최소 폭 56px(시간 축 44px)로 격자 안에서 가로로 민다', () => {
    expect(WEEK_COLUMN_MIN_WIDTH).toBe(56);
    expect(WEEK_GRID_MIN_WIDTH).toBe(44 + 7 * 56);
    expect(options({ view: 'week' }).opts.views?.timeGridWeek?.navLinks).toBe(true);
  });

  it('주뷰 요일 머리글을 누르면 그 날의 일뷰로 간다', () => {
    const { opts, h } = options({ view: 'week' });
    call(opts.navLinkDayClick, new Date(Date.UTC(2027, 0, 13)));
    expect(h.onHeaderDay).toHaveBeenCalledWith('2027-01-13');
  });
});

describe('핸들러', () => {
  it('parseClicked: 날짜만 / 날짜와 시각', () => {
    expect(parseClicked('2027-01-13')).toEqual({ date: '2027-01-13' });
    expect(parseClicked('2027-01-13T10:15:00Z')).toEqual({ date: '2027-01-13', time: '10:15' });
    expect(parseClicked('2027-01-13T10:15:00+00:00')).toEqual({
      date: '2027-01-13',
      time: '10:15',
    });
  });

  it('빈 날짜 누름은 날짜를, 빈 시간 누름은 날짜와 시각을 알린다', () => {
    const { opts, h } = options();
    call(opts.dateClick, { dateStr: '2027-01-13' });
    call(opts.dateClick, { dateStr: '2027-01-13T09:00:00Z' });
    expect(h.onDateClick).toHaveBeenNthCalledWith(1, { date: '2027-01-13' });
    expect(h.onDateClick).toHaveBeenNthCalledWith(2, { date: '2027-01-13', time: '09:00' });
  });

  it('빈 시간은 15분 칸 어디를 눌러도 그 1시간 행의 정시로 알린다', () => {
    const { opts, h } = options();
    call(opts.dateClick, { dateStr: '2027-01-13T09:45:00Z' });
    expect(h.onDateClick).toHaveBeenCalledWith({ date: '2027-01-13', time: '09:00' });
  });

  it('칩 누름은 회차를 알린다', () => {
    const { opts, h } = options();
    const item = occurrence({ recurring: true, occurrenceStartDate: '2027-01-20' });
    call(opts.eventClick, asInfo(item));
    expect(h.onEventClick).toHaveBeenCalledWith(item);
  });

  it('+N건 누름은 그 날을 알리고 라이브러리의 기본 동작은 막지 않는다', () => {
    const { opts, h } = options();
    const result = call(opts.moreLinkClick, { date: new Date(Date.UTC(2027, 0, 13)) });
    expect(h.onMore).toHaveBeenCalledWith('2027-01-13');
    expect(result).toBeUndefined();
  });

  it('dateOf는 UTC 날짜다', () => {
    expect(dateOf({ date: new Date(Date.UTC(2027, 0, 1, 23, 59)) })).toBe('2027-01-01');
  });
});

describe('클래스', () => {
  it('NFR32_내 일정은 실선, 공유받은 일정은 점선과 다른 토큰이다', () => {
    const own = eventClass(asInfo(occurrence()));
    const shared = eventClass(asInfo(sharedOccurrence()));
    expect(own).toContain('border-event-own-border');
    expect(own).not.toContain('border-dashed');
    expect(shared).toContain('border-dashed');
    expect(shared).toContain('border-event-shared-border');
  });

  it('칸: 오늘은 bg-today, 다른 달은 bg-subtle', () => {
    expect(dayCellClass({ isToday: true, isOther: false } as never)).toContain('bg-bg-today');
    expect(dayCellClass({ isToday: false, isOther: true } as never)).toContain('bg-bg-subtle');
    expect(dayCellClass({ isToday: false, isOther: false } as never)).not.toContain('bg-bg-today');
  });

  it('머리글: 일요일은 sunday 색, 오늘 열은 bg-today', () => {
    expect(dayHeaderClass({ dow: 0, isToday: false } as never)).toContain('text-sunday');
    expect(dayHeaderClass({ dow: 3, isToday: true } as never)).toContain('bg-bg-today');
    expect(dayHeaderClass({ dow: 3, isToday: true } as never)).not.toContain('text-sunday');
  });
});

describe('내용 렌더', () => {
  it('Q298_월뷰 날짜 숫자: 오늘 칸에 "오늘" 글자와 강조가 있다', () => {
    const { opts } = options();
    show(
      call(opts.dayCellTopContent, {
        date: new Date(Date.UTC(2027, 0, 11)),
        dow: 1,
        isToday: true,
        isOther: false,
      }),
    );
    expect(screen.getByText('오늘')).toBeInTheDocument();
  });

  it('주뷰 머리글: "월 11", 오늘이면 강조와 "오늘"', () => {
    const { opts } = options({ view: 'week' });
    const today = show(
      call(opts.dayHeaderContent, {
        date: new Date(Date.UTC(2027, 0, 11)),
        dow: 1,
        isToday: true,
      }),
    );
    expect(screen.getByText('월 11')).toBeInTheDocument();
    expect(today.container.querySelector('[data-today]')).not.toBeNull();
    expect(screen.getByText('오늘')).toBeInTheDocument();
    today.unmount();

    show(
      call(opts.dayHeaderContent, {
        date: new Date(Date.UTC(2027, 0, 10)),
        dow: 0,
        isToday: false,
      }),
    );
    expect(screen.getByText('일 10')).toBeInTheDocument();
    expect(screen.queryByText('오늘')).toBeNull();
  });

  it('월뷰 머리글은 요일 한 글자', () => {
    const { opts } = options();
    expect(call(opts.dayHeaderContent, { date: new Date(Date.UTC(2027, 0, 10)), dow: 0 })).toBe(
      '일',
    );
  });

  it('Q298_현재 시각 라벨은 낭독기용 글자 "현재 시각 HH:mm"', () => {
    const { opts } = options({ view: 'week' });
    show(call(opts.nowIndicatorHeaderContent, { date: new Date(Date.UTC(2027, 0, 11, 8, 30)) }));
    expect(screen.getByText('현재 시각 08:30')).toBeInTheDocument();
  });

  it('시간 축은 24시간제 "00:00"~', () => {
    const { opts } = options({ view: 'week' });
    expect(
      call(opts.slotHeaderContent, { isTime: true, date: new Date(Date.UTC(2027, 0, 11, 0, 0)) }),
    ).toBe('00:00');
    expect(
      call(opts.slotHeaderContent, { isTime: true, date: new Date(Date.UTC(2027, 0, 11, 13, 0)) }),
    ).toBe('13:00');
    expect(call(opts.slotHeaderContent, { isTime: false, date: new Date() })).toBeUndefined();
  });

  it('이벤트 내용: 월뷰 시각 일정은 칩(모바일에서 제목 접힘), 종일은 칩, 주뷰는 블록, 일뷰는 소유자까지', () => {
    const month = options({ view: 'month' }).opts;
    const chip = show(call(month.eventContent, asInfo(occurrence())));
    expect(chip.container.querySelector('.max-lg\\:hidden')).not.toBeNull();
    chip.unmount();

    const allDay = show(call(month.eventContent, asInfo(allDayOccurrence(), true)));
    expect(screen.getByText('부산 출장', { selector: 'span.block' })).toBeInTheDocument();
    allDay.unmount();

    const week = options({ view: 'week' }).opts;
    show(call(week.eventContent, asInfo(occurrence())));
    expect(screen.getByText('10:00 ~ 10:30')).toBeInTheDocument();
  });
});

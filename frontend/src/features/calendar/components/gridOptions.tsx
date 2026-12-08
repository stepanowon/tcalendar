// FullCalendar 설정 만들기(스타일 가이드 7.9절, 아키텍처 6.4절). 라이브러리를 불러오지 않는 순수 설정이라
// 시험에서 핸들러를 직접 부를 수 있다(jsdom은 격자 좌표 기반 누름을 만들지 못한다).
import type {
  CalendarOptions,
  DayCellInfo,
  DayHeaderInfo,
  EventDisplayInfo,
} from '@fullcalendar/react';
import type { RescheduleRequest } from '../api/moveApi';
import { calendarLabels } from '../labels';
import { formatTimeOfDay, utcDateString } from '../model/gridDates';
import { movePeriodText, toRescheduleRequest } from '../model/move';
import type { OccurrenceItem } from '../model/occurrence';
import { isDraggable, isShared, type CalendarEvent } from '../model/occurrence';
import { weekdayLabel, type CalendarView } from '../model/period';
import { DayNumber } from './DayNumber';
import type { DragHint } from './DragLabel';
import { EventContent, type EventLayout } from './EventContent';

export const FC_VIEW_NAME: Record<CalendarView, string> = {
  month: 'dayGridMonth',
  week: 'timeGridWeek',
  day: 'timeGridDay',
};

/** 월뷰 칸의 최대 칩 수: 데스크톱 3개, 모바일 배지 2개(와이어프레임 4.4절) */
export const MONTH_MAX_EVENTS = { desktop: 3, mobile: 2 } as const;
/**
 * 모바일 주뷰의 열 최소 폭(스타일 가이드 7.1절). `dayMinWidth`는 유료(scheduler) 기능이라 쓰지 못한다.
 * 대신 격자 영역에 최소 폭(시간 축 + 7열 × 이 값)을 주고 영역 안에서만 가로로 민다(CalendarGrid).
 */
export const WEEK_COLUMN_MIN_WIDTH = 56;
/** 시간 축 너비(모바일 44px, 스타일 가이드 7.1절) */
export const TIME_AXIS_WIDTH = 44;
/** 주뷰 격자의 최소 폭 */
export const WEEK_GRID_MIN_WIDTH = TIME_AXIS_WIDTH + 7 * WEEK_COLUMN_MIN_WIDTH;

export type GridHandlers = {
  /** 칩·블록 선택: 상세(SCR-09, 반복은 회차 지정) */
  onEventClick: (item: OccurrenceItem) => void;
  /** 빈 날짜·시간 선택: 데스크톱 월뷰와 주·일뷰는 등록(SCR-10), 모바일 월뷰는 날짜 선택 */
  onDateClick: (target: { date: string; time?: string }) => void;
  /** `+N건`: 데스크톱은 그 날의 일뷰, 모바일은 선택한 날 목록 */
  onMore: (date: string) => void;
  /** 주뷰 요일 머리글: 그 날의 일뷰 */
  onHeaderDay: (date: string) => void;
};

/** 터치로 끌기를 시작하려고 누르고 있어야 하는 시간(ms). 이보다 일찍 움직이면 화면 스크롤이다(Q-87) */
export const DRAG_LONG_PRESS_MS = 500;
/** 주·일뷰 끌기 단위(Q-87). 월뷰는 칸(날짜) 단위라 이 값과 무관하다 */
export const DRAG_SNAP = '00:15:00';

/** 끌어 옮기기에 쓰는 화면 쪽 연결(FR-25). 없으면 끌기를 켜지 않는다 */
export type DragContext = {
  /** 놓았을 때: 새 현지 시작만 보낸다. 실패하면 `revert`로 원위치한다 */
  onMove: (id: string, body: RescheduleRequest, revert: () => void) => void;
  /** 끌기 중 안내 글자(이동 라벨·놓을 수 없음). 끝나면 null */
  onHint: (hint: DragHint | null) => void;
  /** 끌기 시작·끝(터치 스크롤 멈춤에 쓴다, AC-30) */
  onActive: (active: boolean) => void;
};

export type GridContext = {
  view: CalendarView;
  isDesktop: boolean;
  /** 모바일 월뷰에서 고른 날(없으면 null) */
  selectedDate: string | null;
  /** 회원 시간대의 지금을 UTC 필드로 담은 Date */
  now: () => Date;
  handlers: GridHandlers;
  drag?: DragContext;
};

const EVENT_BASE =
  'overflow-hidden rounded-sm border text-xs focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus-ring';
const EVENT_OWN =
  'border-event-own-border bg-event-own-bg text-event-own-fg hover:bg-event-own-bg-hover';
const EVENT_SHARED =
  'border-dashed border-event-shared-border bg-event-shared-bg text-event-shared-fg hover:bg-event-shared-bg-hover';

const occurrenceOf = (info: {
  event: { extendedProps: Record<string, unknown> };
}): OccurrenceItem => (info.event.extendedProps as CalendarEvent['extendedProps']).occurrence;

/** 일정 칩·블록 클래스: 내 일정은 실선, 공유받은 일정은 점선(색을 빼도 구분, NFR-32) */
export function eventClass(info: EventDisplayInfo): string {
  const item = occurrenceOf(info);
  const base = `${EVENT_BASE} ${isShared(item) ? EVENT_SHARED : EVENT_OWN}`;
  // 끌기 표시(스타일 가이드 7.7절): 원래 자리는 회색 점선 흔적, 끌고 있는 칩은 그림자와 2px 강조 윤곽.
  // 끌 수 있는 칩만 grab 커서이고 끌 수 없는 칩은 그대로 눌러 상세를 여는 칩이다(별도 금지 표시 없음, 6.6절)
  if (info.isMirror) return `${base} cursor-grabbing shadow-raised outline-2 outline-accent`;
  if (info.isDragging) {
    return `${EVENT_BASE} border-dashed border-border-default bg-bg-subtle text-text-muted`;
  }
  return info.isDraggable ? `${base} cursor-grab` : base;
}

/** 칸·열 클래스. 오늘은 `bg-today`, 다른 달은 `bg-subtle`(스타일 가이드 7.2절) */
export function dayCellClass(info: DayCellInfo): string {
  return [
    'min-h-14 lg:min-h-28',
    info.isToday ? 'bg-bg-today' : info.isOther ? 'bg-bg-subtle' : '',
    'hover:bg-bg-subtle',
  ]
    .filter(Boolean)
    .join(' ');
}

/** 요일·날짜 머리글 클래스. 일요일은 글자색을 달리하고 오늘 열은 `bg-today` */
export function dayHeaderClass(info: DayHeaderInfo): string {
  return [
    'text-xs font-medium',
    info.dow === 0 ? 'text-sunday' : 'text-text-secondary',
    info.isToday ? 'bg-bg-today' : '',
  ]
    .filter(Boolean)
    .join(' ');
}

function layoutOf(info: EventDisplayInfo, view: CalendarView): EventLayout {
  if (view === 'month' || info.event.allDay) return 'chip';
  return view === 'day' ? 'detailed' : 'block';
}

/** 날짜 칸·열의 현지 날짜 */
export const dateOf = (info: { date: Date }): string => utcDateString(info.date);

/** 클릭 정보의 `dateStr`(`2027-01-13` 또는 `2027-01-13T10:00:00...`)에서 날짜와 시각을 읽는다 */
export function parseClicked(dateStr: string): { date: string; time?: string } {
  const date = dateStr.slice(0, 10);
  const time = /^\d{4}-\d{2}-\d{2}T(\d{2}:\d{2})/.exec(dateStr)?.[1];
  return time ? { date, time } : { date };
}

/** 시간 칸 높이(px): 15분 칸 12px = 1시간 48px(Q-288) */
export const SLOT_HEIGHT = 12;
/** 시각 글자·구분선 간격 */
export const SLOT_HEADER_INTERVAL = '01:00:00';

/** 정시가 아닌 15분 칸은 위 선을 감춰 1시간 행처럼 보이게 한다 */
export const minorSlotClass = (info: { isMinor: boolean }): string =>
  info.isMinor ? 'border-t-transparent' : '';

/** 빈 시간 선택은 그 칸의 정시로 등록한다(15분 칸 어디를 눌러도 1시간 행의 시각) */
export function hourOf(target: { date: string; time?: string }): { date: string; time?: string } {
  return target.time ? { ...target, time: `${target.time.slice(0, 2)}:00` } : target;
}

/** 놓을 곳 검사와 이동 라벨: 종일 ↔ 시각 전환은 드래그로 하지 않는다(Q-87) */
function dragOptions(drag: DragContext): CalendarOptions {
  return {
    eventStartEditable: true,
    eventDurationEditable: false,
    longPressDelay: DRAG_LONG_PRESS_MS,
    eventAllow: (span, moving) => {
      const blocked = !!moving && moving.allDay !== span.allDay;
      drag.onHint(
        blocked
          ? { blocked: true, text: calendarLabels.dragBlocked }
          : { blocked: false, text: calendarLabels.dragTo(movePeriodText(span)) },
      );
      return !blocked;
    },
    eventDragStart: () => {
      drag.onActive(true);
      drag.onHint({ blocked: false, text: calendarLabels.dragStart });
    },
    eventDragStop: () => {
      drag.onActive(false);
      drag.onHint(null);
    },
    eventDrop: (info) => {
      const item = occurrenceOf(info);
      const start = info.event.start;
      // 방어: 끌 수 없는 일정이거나 시작이 없으면 아무것도 보내지 않고 원위치한다(AC-29)
      if (!isDraggable(item) || !start) {
        info.revert();
        return;
      }
      drag.onMove(item.scheduleId, toRescheduleRequest(start, info.event.allDay), info.revert);
    },
  };
}

export function buildGridOptions(ctx: GridContext): CalendarOptions {
  const { view, isDesktop, handlers } = ctx;
  const month = view === 'month';
  return {
    ...(ctx.drag ? dragOptions(ctx.drag) : { eventStartEditable: false }),
    initialView: FC_VIEW_NAME[view],
    // 받은 현지 값을 변환 없이 배치한다: 달력은 UTC 고정, 이벤트 값은 오프셋을 뗀 현지 값(AC-36, NFR-41)
    timeZone: 'UTC',
    now: ctx.now,
    firstDay: 0, // 일요일 시작(Q-91)
    headerToolbar: false, // 도구 줄은 화면의 접근 가능한 컴포넌트로 직접 만든다(2줄 배치)
    fixedWeekCount: true, // 월뷰는 항상 6주 = 42일(EP-50 한도와 같다)
    allDaySlot: true,
    allDayText: calendarLabels.allDay,
    moreLinkText: (n: number) => calendarLabels.moreEvents(n),
    nowIndicator: !month,
    eventInteractive: true,
    // 시간 행 48px(15분 12px): 1시간 블록에 배지·제목이 보인다(스타일 가이드 7.1절, Q-288).
    // 칸(slot)은 끌기 단위와 같은 15분 12px로 두고, 시각 글자와 선은 1시간마다만 보인다.
    // 칸을 1시간으로 두면 FullCalendar 7.1.5가 끌기 시작 칸은 누른 점에서, 이동 칸은 일정 가운데에서
    // 계산해 제자리에 놓아도 잡은 위치에 따라 시각이 바뀐다(위쪽 +15분, 아래쪽 −30분. E2E SC-33 4b).
    // 칸이 끌기 단위와 같으면 두 계산이 같은 칸을 가리켜 이동량이 0이 된다.
    slotDuration: DRAG_SNAP,
    slotHeaderInterval: SLOT_HEADER_INTERVAL,
    slotMinHeight: SLOT_HEIGHT,
    snapDuration: DRAG_SNAP,
    slotLaneClass: minorSlotClass,
    slotHeaderClass: minorSlotClass,
    // 시각 글자 높이가 칸(12px)보다 크면 라이브러리가 모든 칸을 글자 높이로 늘린다. 글자 상자 높이를
    // 칸 안으로 줄이고 글자는 아래 칸으로 넘쳐 보이게 한다
    slotHeaderInnerClass: 'my-0 h-2 pt-0.5 overflow-visible',
    scrollTime: '07:00:00',
    height: month ? 'auto' : '36rem',
    expandRows: false,
    dayMaxEvents: month ? (isDesktop ? MONTH_MAX_EVENTS.desktop : MONTH_MAX_EVENTS.mobile) : false,
    views: {
      timeGridWeek: { navLinks: true },
    },
    navLinkDayClick: (date: Date) => handlers.onHeaderDay(utcDateString(date)),
    moreLinkClick: (info) => {
      handlers.onMore(utcDateString(info.date));
    },
    dateClick: (info) => {
      const target = hourOf(parseClicked(info.dateStr));
      handlers.onDateClick(target);
    },
    eventClick: (info) => handlers.onEventClick(occurrenceOf(info)),
    eventClass,
    dayCellClass,
    dayHeaderClass,
    eventContent: (info) => (
      <EventContent
        item={occurrenceOf(info)}
        layout={layoutOf(info, view)}
        titleHiddenOnNarrow={month && !info.event.allDay}
      />
    ),
    dayCellTopContent: (info) => {
      const date = dateOf(info);
      return (
        <DayNumber
          date={date}
          dow={info.dow}
          today={info.isToday}
          other={info.isOther}
          selected={ctx.selectedDate === date}
        />
      );
    },
    dayHeaderContent: (info) => {
      const date = dateOf(info);
      const weekday = weekdayLabel(date);
      if (month) return weekday;
      const day = Number(date.slice(8));
      return (
        <span className="tabular inline-flex items-center gap-1">
          <span
            data-today={info.isToday ? '' : undefined}
            aria-label={info.isToday ? `${weekday} ${day}, ${calendarLabels.todayAria}` : undefined}
            className={
              info.isToday
                ? 'rounded-full bg-today-pill px-1.5 py-0.5 text-today-pill-fg'
                : undefined
            }
          >
            <span aria-hidden={info.isToday ? 'true' : undefined}>{`${weekday} ${day}`}</span>
          </span>
          {info.isToday ? (
            <span aria-hidden="true" className="text-xs font-medium text-info-fg max-lg:hidden">
              {calendarLabels.today}
            </span>
          ) : null}
        </span>
      );
    },
    slotHeaderContent: (info) => (info.isTime ? formatTimeOfDay(info.date) : undefined),
    nowIndicatorLineClass: 'tc-now-line border-t-2 border-now-line pointer-events-none',
    nowIndicatorDotClass: 'tc-now-dot rounded-full bg-now-line',
    nowIndicatorHeaderContent: (info) => (
      <span className="sr-only">{calendarLabels.nowLine(formatTimeOfDay(info.date))}</span>
    ),
    moreLinkClass: 'text-xs font-medium text-text-link hover:underline',
  };
}

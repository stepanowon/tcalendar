'use client';

// FullCalendar를 직접 쓰는 유일한 컴포넌트. 화면(CalendarScreen)이 `React.lazy`로 불러와
// 캘린더 코드가 첫 화면 LCP에 영향을 주지 않는다(아키텍처 6.4절, NFR-11).
import FullCalendar, { type CalendarRef } from '@fullcalendar/react';
import dayGridPlugin from '@fullcalendar/react/daygrid';
import interactionPlugin from '@fullcalendar/react/interaction';
import koLocale from '@fullcalendar/react/locales/ko';
import classicTheme from '@fullcalendar/react/themes/classic';
import timeGridPlugin from '@fullcalendar/react/timegrid';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTouchScrollLock } from '../hooks/useTouchScrollLock';
import type { CalendarEvent } from '../model/occurrence';
import type { CalendarView } from '../model/period';
import './calendar.css';
import { DragLabel, type DragHint } from './DragLabel';
import {
  buildGridOptions,
  FC_VIEW_NAME,
  WEEK_GRID_MIN_WIDTH,
  type DragContext,
  type GridContext,
} from './gridOptions';

const PLUGINS = [dayGridPlugin, timeGridPlugin, interactionPlugin, classicTheme];

type Props = Omit<GridContext, 'view' | 'drag'> & {
  /** 놓았을 때(내 단일 일정만 끌 수 있다). 끌기 표시와 터치 스크롤 멈춤은 이 컴포넌트가 맡는다 */
  onMove: DragContext['onMove'];
  view: CalendarView;
  /** 기준 날짜 YYYY-MM-DD */
  date: string;
  events: CalendarEvent[];
};

export default function CalendarGrid({
  view,
  date,
  events,
  isDesktop,
  selectedDate,
  now,
  handlers,
  onMove,
}: Props) {
  const ref = useRef<CalendarRef>(null);
  const [hint, setHint] = useState<DragHint | null>(null);
  const [dragging, setDragging] = useState(false);
  useTouchScrollLock(dragging);
  const drag = useMemo<DragContext>(
    () => ({
      onMove,
      onActive: setDragging,
      // 같은 글자가 계속 오므로 같으면 상태를 바꾸지 않는다(끌기 중 불필요한 다시 그리기 방지)
      onHint: (next) =>
        setHint((prev) =>
          prev?.text === next?.text && prev?.blocked === next?.blocked ? prev : next,
        ),
    }),
    [onMove],
  );
  const options = useMemo(
    () => buildGridOptions({ view, isDesktop, selectedDate, now, handlers, drag }),
    [view, isDesktop, selectedDate, now, handlers, drag],
  );

  // 뷰·날짜는 주소가 원본이다. 바뀌면 라이브러리를 그 자리로 옮긴다(다시 마운트하지 않는다)
  useEffect(() => {
    ref.current?.getApi().changeView(FC_VIEW_NAME[view], date);
  }, [view, date]);

  return (
    <div
      className="tc-calendar min-w-0"
      data-dragging={dragging ? '' : undefined}
      style={view === 'week' ? { minWidth: WEEK_GRID_MIN_WIDTH } : undefined}
    >
      <DragLabel hint={hint} />
      <FullCalendar
        ref={ref}
        plugins={PLUGINS}
        locale={koLocale}
        initialDate={date}
        events={events}
        {...options}
      />
    </div>
  );
}

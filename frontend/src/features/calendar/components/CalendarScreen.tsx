'use client';

import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import {
  ScheduleFilter,
  useScheduleDetailNavigation,
  useScheduleFilters,
  useScheduleFormNavigation,
} from '@/features/schedule';
import { useSession } from '@/shared/api';
import { messages } from '@/shared/messages';
import { Button, EmptyState, ErrorState, Loading } from '@/shared/ui';
import { calendarLabels } from '../labels';
import { useCalendarOccurrences } from '../hooks/useCalendarOccurrences';
import { useMoveSchedule } from '../hooks/useMoveSchedule';
import { useCalendarParams } from '../hooks/useCalendarParams';
import { useIsDesktop } from '../hooks/useIsDesktop';
import { useWallClock } from '../hooks/useWallClock';
import { itemsOn, toCalendarEvents } from '../model/occurrence';
import { shiftDate, type CalendarView } from '../model/period';
import { wallClockIn } from '../model/wallClock';
import { CalendarLegend } from './CalendarLegend';
import { CalendarNav, ViewSwitch } from './CalendarToolbar';
import type { DragContext, GridHandlers } from './gridOptions';
import { SelectedDayList } from './SelectedDayList';

// 캘린더 코드(FullCalendar)는 이 화면에서만 지연 로딩한다(아키텍처 6.4절, NFR-11)
const CalendarGrid = lazy(() => import('./CalendarGrid'));

const EMPTY: never[] = [];

/**
 * SCR-07 캘린더 화면(월·주·일뷰). 뷰·기준 날짜·필터는 주소 검색 파라미터가 원본이다(NFR-04).
 * 도구 줄은 데스크톱 한 줄, 모바일 2줄(① 이동, ② 뷰 전환과 `[필터 (n)]`)이다(와이어프레임 4.4절).
 * 라우트는 `useSearchParams` 때문에 이 컴포넌트를 Suspense 경계 안에 둔다.
 */
export function CalendarScreen() {
  const session = useSession();
  const timeZone = session?.member.timeZone ?? 'UTC';
  const clock = useWallClock(timeZone);
  const { view, date, range, go } = useCalendarParams(clock.date);
  const filters = useScheduleFilters();
  const detail = useScheduleDetailNavigation();
  const form = useScheduleFormNavigation();
  const isDesktop = useIsDesktop();
  const moveSchedule = useMoveSchedule();
  const [pickedDate, setPickedDate] = useState<string | null>(null);

  const { sharer, category, status } = filters.value;
  const query = useCalendarOccurrences(range, { sharer, category, status });
  const items = query.data?.items ?? EMPTY;
  const ignored = query.data?.meta.ignoredFilters;
  const { dropIgnored } = filters;

  // 서버가 선택지에 없다고 알린 필터 값은 주소에서 지운다(Q-216)
  useEffect(() => {
    if (ignored) dropIgnored(ignored);
  }, [ignored, dropIgnored]);

  const events = useMemo(() => toCalendarEvents(items), [items]);

  // 모바일 월뷰의 "선택한 날". 고르지 않았으면 기준 날짜다
  const selectedDate = view === 'month' ? (pickedDate ?? date) : null;

  const move = useCallback(
    (next: { view?: CalendarView; date?: string }) => {
      setPickedDate(null);
      go(next);
    },
    [go],
  );

  const handlers = useMemo<GridHandlers>(() => {
    const pickOrCreate = (target: { date: string; time?: string }) => {
      if (view === 'month' && !isDesktop) {
        setPickedDate(target.date);
        return;
      }
      form.openCreate({
        startDate: target.date,
        ...(target.time ? { startTime: target.time } : {}),
      });
    };
    return {
      onEventClick: (item) =>
        detail.open({
          id: item.scheduleId,
          ...(item.occurrenceStartDate ? { occurrence: item.occurrenceStartDate } : {}),
        }),
      onDateClick: pickOrCreate,
      onMore: (d) => (isDesktop ? move({ view: 'day', date: d }) : setPickedDate(d)),
      onHeaderDay: (d) => move({ view: 'day', date: d }),
    };
  }, [view, isDesktop, form, detail, move]);

  const onMove = useCallback<DragContext['onMove']>(
    (id, body, revert) => void moveSchedule(id, body, revert),
    [moveSchedule],
  );
  const now = useCallback(() => wallClockIn(timeZone).asUtc, [timeZone]);

  const filtered = filters.count > 0;
  const empty = query.isSuccess && items.length === 0;

  return (
    <div
      aria-label={calendarLabels.region}
      className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-x-2 gap-y-3 [grid-template-areas:'nav_nav'_'view_filter'_'body_body'] lg:grid-cols-[auto_minmax(0,1fr)_auto] lg:gap-x-4 lg:[grid-template-areas:'filter_nav_view'_'filter_body_body']"
    >
      <div className="[grid-area:nav]">
        <CalendarNav
          view={view}
          date={date}
          onPrev={() => move({ date: shiftDate(view, date, -1) })}
          onNext={() => move({ date: shiftDate(view, date, 1) })}
          onToday={() => move({ date: clock.date })}
        />
      </div>
      <div className="[grid-area:view] justify-self-start lg:justify-self-end">
        <ViewSwitch view={view} onChange={(v) => move({ view: v })} />
      </div>
      <div className="[grid-area:filter] justify-self-end lg:justify-self-start">
        <ScheduleFilter kind="calendar" />
      </div>

      <div className="flex min-w-0 flex-col gap-3 [grid-area:body]">
        {query.isPending ? <Loading lines={1} /> : null}
        {query.isError ? (
          <ErrorState message={calendarLabels.loadFailed} onRetry={() => void query.refetch()} />
        ) : null}
        {empty ? (
          <EmptyState
            message={filtered ? messages.filterEmpty : messages.periodEmpty}
            action={
              filtered ? (
                <Button onClick={filters.reset}>{messages.filterReset}</Button>
              ) : (
                <Button onClick={() => form.openCreate({ startDate: date })}>
                  {calendarLabels.periodEmptyAction}
                </Button>
              )
            }
          />
        ) : null}

        <div role="region" aria-label={calendarLabels.grid} className="min-w-0 overflow-x-auto">
          <Suspense fallback={<Loading lines={4} label={calendarLabels.gridLoading} />}>
            <CalendarGrid
              view={view}
              date={date}
              events={events}
              isDesktop={isDesktop}
              selectedDate={isDesktop ? null : selectedDate}
              now={now}
              handlers={handlers}
              onMove={onMove}
            />
          </Suspense>
        </div>

        {selectedDate ? (
          <SelectedDayList
            date={selectedDate}
            items={itemsOn(items, selectedDate)}
            onOpen={handlers.onEventClick}
            onCreate={(d) => form.openCreate({ startDate: d })}
          />
        ) : null}
        <CalendarLegend />
      </div>
    </div>
  );
}

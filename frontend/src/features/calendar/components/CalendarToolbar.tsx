import { Button } from '@/shared/ui';
import { calendarLabels } from '../labels';
import { CALENDAR_VIEWS, periodTitle, type CalendarView } from '../model/period';

/** 도구 줄 ①: 기간 이동 `[<] 제목 [>] [오늘]`(와이어프레임 5.7절 ①). 모든 폭에서 도구 줄에 있다. */
export function CalendarNav({
  view,
  date,
  onPrev,
  onNext,
  onToday,
}: {
  view: CalendarView;
  date: string;
  onPrev: () => void;
  onNext: () => void;
  onToday: () => void;
}) {
  return (
    // 모바일 도구 줄은 2줄(① 이동, ② 뷰·필터)이라 이동 줄이 접히지 않게 한다(와이어프레임 4.4절). 긴 주 제목은 제목 안에서 줄을 바꾼다.
    <div className="flex min-w-0 flex-nowrap items-center gap-2">
      <Button onClick={onPrev} className="shrink-0" aria-label={calendarLabels.prev[view]}>
        {calendarLabels.prevText}
      </Button>
      <h2 aria-live="polite" className="tabular min-w-0 text-base font-bold lg:text-lg">
        {periodTitle(view, date)}
      </h2>
      <Button onClick={onNext} className="shrink-0" aria-label={calendarLabels.next[view]}>
        {calendarLabels.nextText}
      </Button>
      <Button onClick={onToday} className="shrink-0 whitespace-nowrap">
        {calendarLabels.today}
      </Button>
    </div>
  );
}

/** 도구 줄 ②: 뷰 전환 월·주·일. 고른 뷰는 `aria-pressed`와 진한 버튼으로 알린다. */
export function ViewSwitch({
  view,
  onChange,
}: {
  view: CalendarView;
  onChange: (view: CalendarView) => void;
}) {
  return (
    <div role="group" aria-label={calendarLabels.viewGroup} className="flex gap-1">
      {CALENDAR_VIEWS.map((v) => (
        <Button
          key={v}
          variant={v === view ? 'primary' : 'secondary'}
          aria-pressed={v === view}
          onClick={() => onChange(v)}
        >
          {calendarLabels.views[v]}
        </Button>
      ))}
    </div>
  );
}

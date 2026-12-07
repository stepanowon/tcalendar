import { Button, OwnershipBadge, ProgressBadge, ReadOnlyLabel } from '@/shared/ui';
import { calendarLabels } from '../labels';
import { badgeName, isShared, periodText, type OccurrenceItem } from '../model/occurrence';
import { weekdayIndex, weekdayLabel } from '../model/period';

/**
 * 모바일 월뷰의 "선택한 날" 목록(와이어프레임 5.7절 ⑨, 스타일 가이드 7.8절). 월뷰 칸에 다 담지 못하는
 * 제목·상태·시각·소유자를 여기서 보여 주고 `[+ 이 날 일정 등록]`을 둔다. 항목을 누르면 상세(SCR-09).
 */
export function SelectedDayList({
  date,
  items,
  onOpen,
  onCreate,
}: {
  date: string;
  items: readonly OccurrenceItem[];
  onOpen: (item: OccurrenceItem) => void;
  onCreate: (date: string) => void;
}) {
  return (
    <section aria-label={calendarLabels.selectedDay} className="flex flex-col gap-2 lg:hidden">
      <h3
        className={`tabular text-lg font-bold ${weekdayIndex(date) === 0 ? 'text-sunday' : 'text-text-primary'}`}
      >
        {calendarLabels.dayHeading(date, weekdayLabel(date), items.length)}
      </h3>
      <div>
        <Button onClick={() => onCreate(date)}>{calendarLabels.dayCreate}</Button>
      </div>
      {items.length === 0 ? (
        <p className="text-sm text-text-secondary">{calendarLabels.dayEmpty}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {items.map((item) => {
            const shared = isShared(item);
            return (
              <li key={`${item.scheduleId}:${item.occurrenceStartDate ?? ''}`}>
                <button
                  type="button"
                  onClick={() => onOpen(item)}
                  className={`flex min-h-11 w-full min-w-0 flex-col gap-1 rounded-md border bg-bg-surface p-3 text-left ${
                    shared ? 'border-dashed border-event-shared-border' : 'border-border-default'
                  }`}
                >
                  <ProgressBadge status={item.progressStatus} />
                  <span className="flex min-w-0 items-center gap-1">
                    <OwnershipBadge kind={shared ? 'shared' : 'own'} name={badgeName(item)} />
                    <span className="min-w-0 break-words font-medium">{item.title}</span>
                    {shared ? <ReadOnlyLabel /> : null}
                  </span>
                  <span className="text-xs text-text-secondary">
                    {shared && item.owner
                      ? `${item.owner.displayName} / ${item.category.name}`
                      : item.category.name}
                  </span>
                  <span className="tabular text-xs text-text-secondary">{periodText(item)}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

// SCR-08 행의 표시 문자열(와이어프레임 5.8절 ④). 시각은 서버가 회원 시간대로 준 현지 값을 변환 없이 읽는다.
import { formatDate, formatTime } from '@/shared/lib';
import type { Recurrence, ScheduleSort, ScheduleSummary } from '../api/scheduleApi';
import { detailLabels, listLabels } from '../labels';

/**
 * 행의 기간(시간대 이름 없이): 시각 일정은 `2027-01-06 10:00 ~ 10:30`(날짜가 다르면 종료에도 날짜),
 * 종일은 `2027-01-12 ~ 2027-01-14 종일`(하루면 `2027-01-12 종일`).
 */
export function formatRowPeriod(period: ScheduleSummary['period']): string {
  if (period.allDay || !period.start || !period.end) {
    const start = formatDate(period.startDate ?? period.start ?? '');
    const end = formatDate(period.endDate ?? period.end ?? start);
    return `${end === start ? start : `${start} ~ ${end}`} ${detailLabels.allDay}`;
  }
  const startDate = formatDate(period.start);
  const endDate = formatDate(period.end);
  const end =
    endDate === startDate ? formatTime(period.end) : `${endDate} ${formatTime(period.end)}`;
  return `${startDate} ${formatTime(period.start)} ~ ${end}`;
}

const FREQUENCY_TEXT: Record<Recurrence['frequency'], string> = {
  DAILY: detailLabels.recurrenceDaily,
  WEEKLY: detailLabels.recurrenceWeekly,
  MONTHLY: detailLabels.recurrenceMonthly,
  YEARLY: detailLabels.recurrenceYearly,
};

/**
 * 반복 표시: `매주 반복`. 정렬이 종료 일시 오름차순이면 행이 놓인 자리를 설명하려고
 * `무기한` 또는 `~YYYY-MM-DD까지`를 덧붙인다(Q-177). 반복이 없으면 빈 문자열이다.
 */
export function formatRecurrenceMark(recurrence: Recurrence | null, sort: ScheduleSort): string {
  if (!recurrence) return '';
  const base = `${FREQUENCY_TEXT[recurrence.frequency]} ${listLabels.recurring}`;
  if (sort !== 'endAsc') return base;
  const until =
    recurrence.end.type === 'UNTIL_DATE' && recurrence.end.untilDate
      ? listLabels.untilDate(formatDate(recurrence.end.untilDate))
      : detailLabels.recurrenceEndNone;
  return `${base} ${until}`;
}

/** 2행의 카테고리: 공유받은 일정은 '표시 이름 / 카테고리명', 내 일정은 카테고리명 */
export function formatRowCategory(item: ScheduleSummary): string {
  return item.owner
    ? detailLabels.sharedCategory(item.owner.displayName, item.category.name)
    : item.category.name;
}

/** 이어 붙인 쪽들을 하나의 목록으로 합친다. 같은 일정이 두 쪽에 걸치면 먼저 나온 것만 둔다(AC-93) */
export function mergePages(pages: readonly { items: readonly ScheduleSummary[] }[]) {
  const seen = new Set<string>();
  const merged: ScheduleSummary[] = [];
  for (const page of pages) {
    for (const item of page.items) {
      if (seen.has(item.id)) continue;
      seen.add(item.id);
      merged.push(item);
    }
  }
  return merged;
}

// EP-50 회차를 캘린더 이벤트로 바꾸고 낭독기 이름·기간 문구를 만든다(와이어프레임 6.2절, BR-17, BR-25, NFR-33).
// 받은 현지 일시는 오프셋을 떼고 적힌 그대로 배치한다. 변환하지 않으므로 브라우저 시간대가 달라도 같다(AC-36, NFR-41).
import type { components } from '@/shared/api';
import { addDays } from '@/shared/lib/date';
import { formatDate, formatTime } from '@/shared/lib';
import { messages } from '@/shared/messages';
import { calendarLabels } from '../labels';

export type OccurrenceItem = components['schemas']['OccurrenceItem'];
export type OccurrenceMeta = components['schemas']['OccurrenceListMeta'];

/** 회차의 고유 키. 단일 일정은 회차 날짜가 없다. */
export function occurrenceKey(item: OccurrenceItem): string {
  return `${item.scheduleId}:${item.occurrenceStartDate ?? ''}`;
}

export const isShared = (item: OccurrenceItem): boolean => item.access === 'SHARED_READ_ONLY';

/** 끌 수 있는 것은 내 단일 일정뿐이다. 반복 회차와 공유받은 일정은 시작되지 않는다(BR-23, BR-40, AC-29) */
export const isDraggable = (item: OccurrenceItem): boolean =>
  item.access === 'OWNER' && !item.recurring;

/** `2027-01-13T01:00:00-05:00` → `2027-01-13T01:00:00`(오프셋을 뗀 현지 값) */
export function wallDateTime(value: string): string {
  return value.slice(0, 19);
}

/** 캘린더 라이브러리에 줄 이벤트(시간대 변환 없는 현지 값). 기간 값이 없으면 null. */
export type CalendarEvent = {
  id: string;
  title: string;
  start: string;
  end: string;
  allDay: boolean;
  /** 내 단일 일정만 끌 수 있다(BR-23, BR-40). 기간 길이는 끌어서 바꾸지 않는다 */
  startEditable: boolean;
  durationEditable: false;
  extendedProps: { occurrence: OccurrenceItem };
};

export function toCalendarEvent(item: OccurrenceItem): CalendarEvent | null {
  const p = item.period;
  if (p.allDay) {
    if (!p.startDate || !p.endDate) return null;
    // 종일의 종료일은 포함이고 캘린더의 종료는 배타적이라 하루를 더한다
    return {
      id: occurrenceKey(item),
      title: item.title,
      start: p.startDate,
      end: addDays(p.endDate, 1),
      allDay: true,
      startEditable: isDraggable(item),
      durationEditable: false,
      extendedProps: { occurrence: item },
    };
  }
  if (!p.start || !p.end) return null;
  return {
    id: occurrenceKey(item),
    title: item.title,
    start: wallDateTime(p.start),
    end: wallDateTime(p.end),
    allDay: false,
    startEditable: isDraggable(item),
    durationEditable: false,
    extendedProps: { occurrence: item },
  };
}

export function toCalendarEvents(items: readonly OccurrenceItem[]): CalendarEvent[] {
  return items.flatMap((item) => {
    const event = toCalendarEvent(item);
    return event ? [event] : [];
  });
}

/** 기간 글자: `2027-01-13 10:00 ~ 10:30`, 날을 넘기면 끝에도 날짜, 종일은 `2027-01-12 ~ 2027-01-14 종일` */
export function periodText(item: OccurrenceItem): string {
  return periodTextOf(item.period);
}

/** 기간 값만으로 만드는 `periodText`(EP-47 응답처럼 회차 없이 기간만 있을 때) */
export function periodTextOf(p: OccurrenceItem['period']): string {
  if (p.allDay) {
    const start = p.startDate ? formatDate(p.startDate) : '';
    const end = p.endDate ? formatDate(p.endDate) : start;
    return start === end || end === ''
      ? `${start} ${calendarLabels.allDay}`
      : `${start} ~ ${end} ${calendarLabels.allDay}`;
  }
  if (!p.start || !p.end) return '';
  const startDate = formatDate(p.start);
  const endDate = formatDate(p.end);
  const end = startDate === endDate ? formatTime(p.end) : `${endDate} ${formatTime(p.end)}`;
  return `${startDate} ${formatTime(p.start)} ~ ${end}`;
}

/** 시각 글자만(블록 2줄): `09:00 ~ 10:00`. 종일은 "종일" */
export function timeRangeText(item: OccurrenceItem): string {
  const p = item.period;
  if (p.allDay || !p.start || !p.end) return calendarLabels.allDay;
  return `${formatTime(p.start)} ~ ${formatTime(p.end)}`;
}

/**
 * 낭독기 이름(와이어프레임 6.2절): 제목, 기간, 진행 상태, 반복이면 "반복".
 * 공유받은 일정은 "공유받은 일정, 김민호, 읽기 전용"을 더한다.
 */
export function accessibleName(item: OccurrenceItem): string {
  const parts = [item.title, periodText(item), calendarLabels.statusLabel[item.progressStatus]];
  if (item.recurring) parts.push(calendarLabels.recurring);
  if (isShared(item)) {
    parts.push(calendarLabels.legendShared, item.owner?.displayName ?? '', messages.readOnly);
  }
  return parts.filter((s) => s !== '').join(', ');
}

/** 배지 글자의 원본 이름: 내 일정은 카테고리, 공유받은 일정은 소유자(BR-17, 낭독기 이름은 소유자 표시 이름) */
export function badgeName(item: OccurrenceItem): string {
  if (isShared(item)) return item.owner?.displayName ?? item.owner?.initial ?? '';
  return item.category.initial ?? item.category.name;
}

/** 그 날(`YYYY-MM-DD`)에 걸치는 회차인지. 끝이 다음 날 00:00이면 그 날은 포함하지 않는다. */
export function occursOn(item: OccurrenceItem, date: string): boolean {
  const p = item.period;
  if (p.allDay) return !!p.startDate && !!p.endDate && p.startDate <= date && date <= p.endDate;
  if (!p.start || !p.end) return false;
  const startDate = formatDate(p.start);
  let endDate = formatDate(p.end);
  if (endDate > startDate && formatTime(p.end) === '00:00') endDate = addDays(endDate, -1);
  return startDate <= date && date <= endDate;
}

/** 그 날의 회차(응답의 시작 오름차순 유지) */
export function itemsOn(items: readonly OccurrenceItem[], date: string): OccurrenceItem[] {
  return items.filter((item) => occursOn(item, date));
}

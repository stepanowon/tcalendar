// SCR-07의 뷰·기준 날짜(주소 파라미터)와 보이는 범위·이동·제목 계산(와이어프레임 5.7절 ①②, API 설계 EP-50).
// 날짜는 시간대와 무관한 달력 날짜 'YYYY-MM-DD'이며 주 시작은 일요일이다(Q-91).
import { addDays, addMonths, endOfWeek, startOfMonth, startOfWeek } from '@/shared/lib/date';

export type CalendarView = 'month' | 'week' | 'day';

export const VIEW_PARAM = 'view';
export const DATE_PARAM = 'date';
export const CALENDAR_VIEWS: readonly CalendarView[] = ['month', 'week', 'day'];
export const DEFAULT_VIEW: CalendarView = 'month';

/** 월뷰는 항상 6주 격자(42일)다. EP-50의 기간 한도와 같다(Q-220). */
export const MONTH_GRID_DAYS = 42;

type ParamReader = { get(name: string): string | null };

export function isValidDate(value: string): boolean {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!m) return false;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(Date.UTC(y, mo - 1, d));
  return date.getUTCFullYear() === y && date.getUTCMonth() === mo - 1 && date.getUTCDate() === d;
}

export function isCalendarView(value: string | null): value is CalendarView {
  return value !== null && (CALENDAR_VIEWS as readonly string[]).includes(value);
}

/** 주소에서 뷰와 기준 날짜를 읽는다. 없거나 올바르지 않으면 월뷰, 오늘(회원 시간대)로 본다. */
export function parseCalendarParams(
  params: ParamReader,
  today: string,
): { view: CalendarView; date: string } {
  const view = params.get(VIEW_PARAM);
  const date = params.get(DATE_PARAM);
  return {
    view: isCalendarView(view) ? view : DEFAULT_VIEW,
    date: date !== null && isValidDate(date) ? date : today,
  };
}

/** 뷰와 날짜를 바꾼 주소. 필터·오버레이 같은 다른 검색 파라미터는 그대로 둔다. */
export function calendarHref(
  pathname: string,
  search: string,
  next: { view: CalendarView; date: string },
): string {
  const params = new URLSearchParams(search);
  params.set(VIEW_PARAM, next.view);
  params.set(DATE_PARAM, next.date);
  return `${pathname}?${params.toString()}`;
}

/** 화면에 보이는 첫날과 마지막 날(둘 다 포함). 월뷰는 6주 격자 전체다(다른 달 날짜 포함). */
export function visibleRange(view: CalendarView, date: string): { from: string; to: string } {
  if (view === 'month') {
    const from = startOfWeek(startOfMonth(date));
    return { from, to: addDays(from, MONTH_GRID_DAYS - 1) };
  }
  if (view === 'week') return { from: startOfWeek(date), to: endOfWeek(date) };
  return { from: date, to: date };
}

/** 이전(-1)·다음(+1): 뷰 단위로 옮긴다. 월뷰는 달 단위(말일을 넘으면 그 달 말일). */
export function shiftDate(view: CalendarView, date: string, direction: -1 | 1): string {
  if (view === 'month') return addMonths(date, direction);
  return addDays(date, direction * (view === 'week' ? 7 : 1));
}

const WEEKDAYS = ['일', '월', '화', '수', '목', '금', '토'] as const;

/** 'YYYY-MM-DD'의 요일 번호(0=일). 실행 환경 시간대와 무관하다. */
export function weekdayIndex(date: string): number {
  const [y, m, d] = date.split('-').map(Number) as [number, number, number];
  return new Date(Date.UTC(y, m - 1, d)).getUTCDay();
}

/** 요일 글자 '일'~'토' */
export function weekdayLabel(date: string): string {
  return WEEKDAYS[weekdayIndex(date)] ?? '';
}

/** 도구 줄 제목: 월뷰 `2027-01`, 주뷰 `2027-01-10 ~ 2027-01-16`, 일뷰 `2027-01-13 (수)`(와이어프레임 5.7절 ①) */
export function periodTitle(view: CalendarView, date: string): string {
  if (view === 'month') return date.slice(0, 7);
  if (view === 'week') return `${startOfWeek(date)} ~ ${endOfWeek(date)}`;
  return `${date} (${weekdayLabel(date)})`;
}

/** 두 날짜 문자열의 일 수 차이(to - from) */
export function daysBetween(from: string, to: string): number {
  const f = from.split('-').map(Number) as [number, number, number];
  const t = to.split('-').map(Number) as [number, number, number];
  return Math.round((Date.UTC(t[0], t[1] - 1, t[2]) - Date.UTC(f[0], f[1] - 1, f[2])) / 86_400_000);
}

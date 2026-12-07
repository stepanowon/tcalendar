// SCR-10 오버레이를 여는 검색 파라미터(Q-166, 원칙 8.4절). 별도 주소 없이 지금 화면 위에 연다.
//   ?schedule=new                       등록. 선택으로 startDate=YYYY-MM-DD, startTime=HH:mm를 채워 연다(SCR-07 빈 칸)
//   ?schedule=<일정 id>&edit=1          수정(SCR-09의 [수정])
//   ?schedule=<일정 id>                 상세(SCR-09). 반복 일정의 회차는 `&occurrence=YYYY-MM-DD`(없으면 서버가 기본 회차를 연다, Q-170·Q-217)
// 다른 검색 파라미터(필터 등)는 그대로 보존한다.
import { SCHEDULE_OVERLAY_CREATE, SCHEDULE_OVERLAY_PARAM } from '@/shared/ui';
import { isCalendarDate, isLocalTime } from './scheduleSchema';

export const SCHEDULE_PARAM = SCHEDULE_OVERLAY_PARAM;
export const EDIT_PARAM = 'edit';
export const OCCURRENCE_PARAM = 'occurrence';
export const START_DATE_PARAM = 'startDate';
export const START_TIME_PARAM = 'startTime';
export const NEW_VALUE = SCHEDULE_OVERLAY_CREATE;

export type ScheduleFormTarget =
  { mode: 'create'; startDate?: string; startTime?: string } | { mode: 'edit'; id: string };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type ParamReader = { get(name: string): string | null };

/** 검색 파라미터에서 열 폼을 읽는다. 알 수 없는 값이면 null(열지 않는다). */
export function parseScheduleFormTarget(params: ParamReader): ScheduleFormTarget | null {
  const value = params.get(SCHEDULE_PARAM);
  if (value === NEW_VALUE) {
    const date = params.get(START_DATE_PARAM);
    const time = params.get(START_TIME_PARAM);
    return {
      mode: 'create',
      ...(date && isCalendarDate(date) ? { startDate: date } : {}),
      // 시각만 있고 일자가 없으면 시각은 쓰지 않는다
      ...(date && isCalendarDate(date) && time && isLocalTime(time) ? { startTime: time } : {}),
    };
  }
  if (value && UUID.test(value) && params.get(EDIT_PARAM) === '1')
    return { mode: 'edit', id: value };
  return null;
}

const OWN_PARAMS = [
  SCHEDULE_PARAM,
  EDIT_PARAM,
  OCCURRENCE_PARAM,
  START_DATE_PARAM,
  START_TIME_PARAM,
];

/** 열 상세(SCR-09). `occurrence`는 반복 일정의 회차 시작 일자 */
export type ScheduleDetailTarget = { id: string; occurrence?: string };

/** 검색 파라미터에서 열 상세를 읽는다. `edit=1`이면 수정 폼의 몫이라 null이다. */
export function parseScheduleDetailTarget(params: ParamReader): ScheduleDetailTarget | null {
  const id = params.get(SCHEDULE_PARAM);
  if (!id || !UUID.test(id) || params.get(EDIT_PARAM) === '1') return null;
  const occurrence = params.get(OCCURRENCE_PARAM);
  return occurrence && isCalendarDate(occurrence) ? { id, occurrence } : { id };
}

/** 상세를 여는(회차를 옮기는) 주소. 기존 파라미터는 보존한다. */
export function openDetailHref(
  pathname: string,
  search: string,
  target: ScheduleDetailTarget,
): string {
  const params = new URLSearchParams(search);
  for (const k of OWN_PARAMS) params.delete(k);
  params.set(SCHEDULE_PARAM, target.id);
  if (target.occurrence) params.set(OCCURRENCE_PARAM, target.occurrence);
  return `${pathname}?${params.toString()}`;
}

/** 지금 주소(`search`는 `?`로 시작해도 된다)에 폼 파라미터를 더한 주소. 기존 파라미터는 보존한다. */
export function openFormHref(pathname: string, search: string, target: ScheduleFormTarget): string {
  const params = new URLSearchParams(search);
  for (const k of OWN_PARAMS) params.delete(k);
  if (target.mode === 'create') {
    params.set(SCHEDULE_PARAM, NEW_VALUE);
    if (target.startDate) params.set(START_DATE_PARAM, target.startDate);
    if (target.startDate && target.startTime) params.set(START_TIME_PARAM, target.startTime);
  } else {
    params.set(SCHEDULE_PARAM, target.id);
    params.set(EDIT_PARAM, '1');
  }
  return `${pathname}?${params.toString()}`;
}

/** 폼 파라미터만 지운 주소 */
export function closeFormHref(pathname: string, search: string): string {
  const params = new URLSearchParams(search);
  for (const k of OWN_PARAMS) params.delete(k);
  const rest = params.toString();
  return rest ? `${pathname}?${rest}` : pathname;
}

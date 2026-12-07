// 날짜 이동·"오늘" 계산. @date-fns/tz는 이 디렉터리에서만 쓴다(CODE-09, Q-241).
// 날짜는 'YYYY-MM-DD' 문자열이며 시간대와 무관한 달력 날짜로 다룬다. 주 시작은 일요일이다(Q-91).
import { TZDate } from '@date-fns/tz';
import {
  addDays as fnsAddDays,
  addMonths as fnsAddMonths,
  endOfMonth as fnsEndOfMonth,
  startOfMonth as fnsStartOfMonth,
  startOfWeek as fnsStartOfWeek,
} from 'date-fns';

const pad = (n: number, w = 2): string => String(n).padStart(w, '0');

// 달력 날짜 계산은 UTC 자정 기준 TZDate로 해 실행 환경 시간대와 일광 절약 시간의 영향을 받지 않는다
const parse = (date: string): TZDate => {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) throw new RangeError(`YYYY-MM-DD 형식이 아닙니다: ${date}`);
  return new TZDate(Number(m[1]), Number(m[2]) - 1, Number(m[3]), 'UTC');
};

const toStr = (d: Date): string =>
  `${pad(d.getFullYear(), 4)}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

/** 회원 시간대(IANA)의 오늘 날짜. now는 시험용 주입. */
export function todayIn(timeZone: string, now: Date = new Date()): string {
  const d = new TZDate(now.getTime(), timeZone);
  return toStr(d);
}

export function addDays(date: string, n: number): string {
  return toStr(fnsAddDays(parse(date), n));
}

/** 달 단위 이동. 대상 달에 없는 날이면 그 달 말일로 맞춘다. */
export function addMonths(date: string, n: number): string {
  return toStr(fnsAddMonths(parse(date), n));
}

/** 그 날이 속한 주의 일요일. */
export function startOfWeek(date: string): string {
  return toStr(fnsStartOfWeek(parse(date), { weekStartsOn: 0 }));
}

/** 그 날이 속한 주의 토요일. */
export function endOfWeek(date: string): string {
  return addDays(startOfWeek(date), 6);
}

export function startOfMonth(date: string): string {
  return toStr(fnsStartOfMonth(parse(date)));
}

export function endOfMonth(date: string): string {
  return toStr(fnsEndOfMonth(parse(date)));
}

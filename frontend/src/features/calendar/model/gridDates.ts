// 달력 라이브러리가 주는 Date(UTC 필드에 현지 값이 담겨 있다)를 문자열로 읽는다.
const pad = (n: number) => String(n).padStart(2, '0');

/** UTC 필드 기준 `YYYY-MM-DD`. 브라우저 시간대와 무관하다. */
export function utcDateString(d: Date): string {
  return `${String(d.getUTCFullYear()).padStart(4, '0')}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
}

/** UTC 필드 기준 `HH:mm`(24시간제, NFR-43) */
export function formatTimeOfDay(d: Date): string {
  return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
}

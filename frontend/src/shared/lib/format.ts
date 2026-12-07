// 표시 형식: 날짜 YYYY-MM-DD, 시각 24시간제 HH:mm(NFR-43, Q-91).
// 문자열 입력(API의 날짜 `YYYY-MM-DD`, RFC 3339 일시)은 적힌 현지 값을 변환 없이 그대로 읽는다.
// Date 입력은 실행 환경의 현지 값으로 읽는다. 회원 시간대로의 변환은 서버가 이미 한 값을 받는다(API 2.3절).
const pad = (n: number, w = 2): string => String(n).padStart(w, '0');

export function formatDate(d: Date | string): string {
  if (typeof d === 'string') {
    const m = /^(\d{4}-\d{2}-\d{2})/.exec(d);
    if (!m?.[1]) throw new RangeError(`날짜 형식이 아닙니다: ${d}`);
    return m[1];
  }
  return `${pad(d.getFullYear(), 4)}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function formatTime(d: Date | string): string {
  if (typeof d === 'string') {
    const m = /^(?:\d{4}-\d{2}-\d{2}T)?(\d{2}:\d{2})/.exec(d);
    if (!m?.[1]) throw new RangeError(`시각 형식이 아닙니다: ${d}`);
    return m[1];
  }
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

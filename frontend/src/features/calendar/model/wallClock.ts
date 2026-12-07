// 회원 시간대 기준 "지금"(오늘 칸 강조와 현재 시각 선, Q-298, NFR-32).
// 화면의 캘린더는 시간대 변환이 없는 UTC 달력으로 값을 배치한다(아키텍처 6.4절). 그래서 "지금"도
// 회원 시간대의 현지 시각을 UTC 필드에 담은 Date로 넘긴다.

export type WallClock = {
  /** 회원 시간대의 오늘 날짜 YYYY-MM-DD */
  date: string;
  /** 회원 시간대의 현재 시각 HH:mm */
  time: string;
  /** 현지 시각을 UTC 필드로 담은 Date(캘린더 `now`에 준다) */
  asUtc: Date;
};

const pad = (n: number, w = 2) => String(n).padStart(w, '0');

const formatters = new Map<string, Intl.DateTimeFormat>();

function formatterFor(timeZone: string): Intl.DateTimeFormat {
  let f = formatters.get(timeZone);
  if (!f) {
    f = new Intl.DateTimeFormat('en-US', {
      timeZone,
      hourCycle: 'h23',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
    formatters.set(timeZone, f);
  }
  return f;
}

/** `instant`(기본: 지금)를 회원 시간대의 현지 일시로 읽는다. 브라우저 시간대와 무관하다(NFR-41). */
export function wallClockIn(timeZone: string, instant: Date = new Date()): WallClock {
  const parts = Object.fromEntries(
    formatterFor(timeZone)
      .formatToParts(instant)
      .map((p) => [p.type, p.value]),
  ) as Record<string, string>;
  const [y, mo, d, h, mi, s] = [
    Number(parts.year),
    Number(parts.month),
    Number(parts.day),
    Number(parts.hour) % 24,
    Number(parts.minute),
    Number(parts.second),
  ] as [number, number, number, number, number, number];
  return {
    date: `${pad(y, 4)}-${pad(mo)}-${pad(d)}`,
    time: `${pad(h)}:${pad(mi)}`,
    asUtc: new Date(Date.UTC(y, mo - 1, d, h, mi, s)),
  };
}

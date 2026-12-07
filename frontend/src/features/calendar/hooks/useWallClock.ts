'use client';

import { useEffect, useMemo, useState } from 'react';
import { wallClockIn, type WallClock } from '../model/wallClock';

/** 회원 시간대의 지금. 분 단위로 다시 읽는다(현재 시각 선, 오늘 강조). */
export function useWallClock(timeZone: string): WallClock {
  const [tick, setTick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => setTick((n) => n + 1), 60_000);
    return () => clearInterval(id);
  }, []);
  // tick이 바뀔 때마다 새로 읽는다
  // eslint-disable-next-line react-hooks/exhaustive-deps
  return useMemo(() => wallClockIn(timeZone), [timeZone, tick]);
}

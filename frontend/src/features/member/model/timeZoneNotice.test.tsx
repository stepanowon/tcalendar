import { renderToString } from 'react-dom/server';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearSession, setSession, type Session } from '@/shared/api';
import { TimeZoneBanner } from '../ui/TimeZoneBanner';
import {
  browserTimeZone,
  dismissTimeZoneNotice,
  isTimeZoneNoticeDismissed,
  subscribeTimeZoneNotice,
} from './timeZoneNotice';

afterEach(() => {
  vi.restoreAllMocks();
  clearSession();
});

describe('Q-84 시간대 안내 띠 상태', () => {
  it('Q-84 브라우저 시간대를 얻지 못하면(Intl 예외) undefined다', () => {
    vi.spyOn(Intl, 'DateTimeFormat').mockImplementation(() => {
      throw new RangeError('no Intl');
    });
    expect(browserTimeZone()).toBeUndefined();
  });

  it('Q-84 브라우저가 빈 시간대 이름을 주면 undefined다', () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({
      timeZone: '',
    } as Intl.ResolvedDateTimeFormatOptions);
    expect(browserTimeZone()).toBeUndefined();
  });

  it('Q-84 닫기를 두 번 눌러도 알림은 한 번이고, 세션이 비워지면 다시 보인다', () => {
    setSession({
      accessToken: 't',
      member: { loginId: 'kim', displayName: '김', timeZone: 'Asia/Seoul' },
    } as Session);
    const listener = vi.fn();
    const off = subscribeTimeZoneNotice(listener);
    dismissTimeZoneNotice();
    dismissTimeZoneNotice();
    expect(listener).toHaveBeenCalledTimes(1);
    expect(isTimeZoneNoticeDismissed()).toBe(true);
    clearSession();
    expect(isTimeZoneNoticeDismissed()).toBe(false);
    expect(listener).toHaveBeenCalledTimes(2);
    off();
    dismissTimeZoneNotice();
    expect(listener).toHaveBeenCalledTimes(2);
    clearSession();
  });

  it('Q-84 서버 렌더(정적 내보내기)에서는 띠를 그리지 않는다', () => {
    expect(renderToString(<TimeZoneBanner />)).toBe('');
  });
});

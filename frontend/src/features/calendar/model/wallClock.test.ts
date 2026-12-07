// FE-19: 회원 시간대의 현재 시각(Q-298, AC-36, NFR-41, NFR-32)
import { describe, expect, it } from 'vitest';
import { wallClockIn } from './wallClock';

describe('wallClockIn', () => {
  const instant = new Date('2027-01-11T13:30:15Z');

  it('NFR41_같은 순간을 회원 시간대의 현지 일시로 읽는다', () => {
    expect(wallClockIn('America/New_York', instant)).toMatchObject({
      date: '2027-01-11',
      time: '08:30',
    });
    expect(wallClockIn('Asia/Seoul', instant)).toMatchObject({ date: '2027-01-11', time: '22:30' });
  });

  it('날짜가 시간대에 따라 달라진다', () => {
    const late = new Date('2027-01-11T20:00:00Z');
    expect(wallClockIn('Asia/Seoul', late).date).toBe('2027-01-12');
    expect(wallClockIn('America/New_York', late).date).toBe('2027-01-11');
  });

  it('asUtc는 현지 값을 UTC 필드에 담는다(브라우저 시간대와 무관)', () => {
    const c = wallClockIn('America/New_York', instant);
    expect(c.asUtc.toISOString()).toBe('2027-01-11T08:30:15.000Z');
  });

  it('일광 절약 시간 전환 직후도 현지 값으로 읽는다(뉴욕 2027-03-14 02:00 → 03:00)', () => {
    expect(wallClockIn('America/New_York', new Date('2027-03-14T06:59:00Z')).time).toBe('01:59');
    expect(wallClockIn('America/New_York', new Date('2027-03-14T07:00:00Z')).time).toBe('03:00');
  });

  it('자정은 24:00이 아니라 00:00이다', () => {
    expect(wallClockIn('UTC', new Date('2027-01-12T00:05:00Z'))).toMatchObject({
      date: '2027-01-12',
      time: '00:05',
    });
  });

  it('기본값은 지금이다', () => {
    expect(wallClockIn('UTC').date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});

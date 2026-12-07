// FE-04 완료조건 3: 주 탐색 항목·순서·라벨 (Q-161, NFR-02, 와이어프레임 4.1절 ②, 4.2절)
import { describe, expect, it } from 'vitest';
import { isCurrent, navItems, shareBadgeLabel } from './nav';

describe('FE-04 완료조건3 (Q-161) 주 탐색 항목', () => {
  it('와이어프레임 라벨 그대로 5개를 같은 순서로 둔다', () => {
    expect(navItems.map((i) => i.label)).toEqual(['캘린더', '목록', '카테고리', '공유', '계정']);
    expect(navItems.map((i) => i.href)).toEqual([
      '/calendar',
      '/schedules',
      '/categories',
      '/sharing',
      '/account',
    ]);
  });

  it('공유 항목에만 받은 요청 배지(Q-151)가 붙는다', () => {
    expect(navItems.filter((i) => i.badge).map((i) => i.label)).toEqual(['공유']);
  });

  it('배지의 화면 읽기 문구가 와이어프레임 4.2절과 같다', () => {
    expect(shareBadgeLabel(1)).toBe('받은 공유 요청 1건 대기 중');
  });
});

describe('FE-04 완료조건3 (Q-161) 현재 위치 판정', () => {
  it.each([
    ['/sharing', '/sharing', true],
    ['/sharing/received', '/sharing', true],
    ['/sharing/', '/sharing', true],
    ['/sharingx', '/sharing', false],
    ['/calendar', '/sharing', false],
    [null, '/calendar', false],
    ['/', '/calendar', false],
  ])('isCurrent(%s, %s) = %s', (pathname, href, want) => {
    expect(isCurrent(pathname, href)).toBe(want);
  });
});

// 주 탐색 항목과 순서(와이어프레임 4.1절 ②, 4.2절). 6.7절 밖의 화면 고정 라벨이라 여기에 둔다.
export type NavItem = {
  href: string;
  label: string;
  /** 받은 대기 요청 수 배지를 붙이는 항목(Q-151) */
  badge?: 'share';
};

export const navItems: readonly NavItem[] = [
  { href: '/calendar', label: '캘린더' },
  { href: '/schedules', label: '목록' },
  { href: '/categories', label: '카테고리' },
  { href: '/sharing', label: '공유', badge: 'share' },
  { href: '/account', label: '계정' },
];

export const shellLabels = {
  brand: 'TCalendar',
  topNav: '주 탐색',
  tabBar: '주 탐색 탭 바',
  createSchedule: '일정 등록',
  createScheduleVisible: '일정',
  userMenu: '사용자 메뉴',
  profile: '회원 정보',
  logout: '로그아웃',
  mainRegion: '본문',
} as const;

/** 받은 공유 요청 건수의 화면 읽기 문구(와이어프레임 4.2절) */
export function shareBadgeLabel(count: number): string {
  return `받은 공유 요청 ${count}건 대기 중`;
}

/** 현재 경로가 항목의 화면(또는 하위 화면)인지. 끝의 `/`는 무시한다. */
export function isCurrent(pathname: string | null, href: string): boolean {
  if (!pathname) return false;
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, '') : pathname;
  return path === href || path.startsWith(`${href}/`);
}

/** SCR-10 등록·수정 오버레이를 여는 검색 파라미터(Q-166, 원칙 8.4절). 형식은 `features/schedule/model/overlayParams`가 정한다. */
export const SCHEDULE_OVERLAY_PARAM = 'schedule';
export const SCHEDULE_OVERLAY_CREATE = 'new';

/** `[+ 일정]`이 가는 주소: 지금 화면 위에 등록 폼을 연다. 다른 검색 파라미터(필터 등)는 보존한다. */
export function createScheduleHref(pathname: string, search: string): string {
  const params = new URLSearchParams(search);
  params.set(SCHEDULE_OVERLAY_PARAM, SCHEDULE_OVERLAY_CREATE);
  return `${pathname}?${params.toString()}`;
}

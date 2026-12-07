// SCR-07 화면 문구. 와이어프레임 5.7절·6.2절에 글자가 있는 것은 그대로 쓰고, 문서에 없는 짧은 라벨은 [결정] 후보다(보고 참고).
import { uiLabels } from '@/shared/ui/labels';
import type { CalendarView } from './model/period';

export const calendarLabels = {
  region: '캘린더',
  grid: '캘린더 격자',
  viewGroup: '보기 방식',
  views: { month: '월', week: '주', day: '일' } satisfies Record<CalendarView, string>,
  prev: { month: '이전 달', week: '이전 주', day: '이전 날' } satisfies Record<
    CalendarView,
    string
  >,
  next: { month: '다음 달', week: '다음 주', day: '다음 날' } satisfies Record<
    CalendarView,
    string
  >,
  prevText: '<',
  nextText: '>',
  today: '오늘',
  todayAria: '오늘',
  selectedDay: '선택한 날',
  allDay: '종일',
  moreEvents: (n: number) => `+${n}건`,
  nowLine: (time: string) => `현재 시각 ${time}`,
  loadFailed: '일정을 불러오지 못했습니다.',
  periodEmptyAction: '+ 일정 등록',
  gridLoading: '캘린더를 불러오는 중',
  legendOpen: '범례 보기',
  legendClose: '범례 닫기',
  legendTitle: '범례',
  legendOwn: uiLabels.ownership.own,
  legendShared: uiLabels.ownership.shared,
  recurring: '반복',
  statusLabel: uiLabels.progress,
  dayHeading: (date: string, weekday: string, count: number) => `${date} (${weekday}) ${count}건`,
  dayCreate: '+ 이 날 일정 등록',
  dayEmpty: '이 날 일정이 없습니다.',
  // 드래그 이동(와이어프레임 6.6절 ①④⑤). 사유 두 개는 문서에 글자가 없어 정한 문구다
  dragStart: '끌어서 옮기세요',
  dragTo: (period: string) => `${period} 로 이동합니다 (놓으면 바로 저장)`,
  dragBlocked: '여기에는 놓을 수 없습니다',
  moveNotMovable: '반복 일정은 끌어서 옮길 수 없습니다',
  moveConflict: '다른 곳에서 일정이 먼저 바뀌었습니다',
} as const;

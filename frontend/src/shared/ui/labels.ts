// 공통 UI의 보조 글자. 와이어프레임에 문구 원본이 없는 짧은 라벨이며 `shared/messages`에 없어 여기에 둔다(문서 확인 필요).
// 고정 문구(불러오는 중, 다시 시도, 닫기, 읽기 전용 등)는 `@/shared/messages`를 쓴다.

export const uiLabels = {
  cancel: '취소',
  expand: '전체 보기',
  collapse: '접기',
  messageKind: { info: '안내', success: '완료', warning: '주의', error: '오류' },
  toastRegion: '알림',
  progress: {
    NOT_STARTED: '시작 전',
    IN_PROGRESS: '진행 중',
    COMPLETED: '완료',
    OVERDUE: '기한 초과',
  },
  ownership: { own: '내 일정', shared: '공유받은 일정' },
} as const;

/** 오류 요약 제목 뒤의 건수 표기 "(2건)" */
export function errorCountLabel(count: number): string {
  return `(${count}건)`;
}

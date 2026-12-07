// SCR-11 화면 문구(와이어프레임 5.11절, 6.1절). 오류 코드 → 문구는 shared/messages가 맡는다.
import type { Category, CategoryShareImpact } from './api/categoryApi';

export const DEFAULT_CATEGORY_NAME = '기본';

export const categoryLabels = {
  heading: '카테고리',
  newCategory: '새 카테고리',
  add: '추가',
  adding: '추가 중',
  save: '저장',
  saving: '저장 중',
  cancel: '취소',
  rename: '이름 수정',
  remove: '삭제',
  renameField: '카테고리 이름',
  listLabel: '내 카테고리',
  protectedNote: '이름 변경과 삭제를 할 수 없습니다',
  empty: '카테고리를 추가해 일정을 분류해 보세요.',
  loadFailed: '카테고리를 불러오지 못했습니다.',
  impactLoadFailed: '삭제 영향을 불러오지 못했습니다.',
  nameLength: '카테고리 이름은 1~20자로 입력해 주세요.',
  added: '카테고리를 추가했습니다',
  renamed: '카테고리 이름을 수정했습니다. 소속 일정의 캘린더 첫 글자도 바뀝니다.',
  deleteConfirm: '카테고리 삭제',
  deleting: '삭제 중',
  irreversible: '이 작업은 되돌릴 수 없습니다.',
  selectLabel: '카테고리',
  selectLoading: '불러오는 중',
} as const;

export const categoryCountLabel = (n: number) => `일정 ${n}건`;
export const categoryListHeading = (n: number) => `내 카테고리 (${n})`;
export const renameAria = (c: Category) => `${c.name} 이름 수정`;
export const deleteAria = (c: Category) => `${c.name} 삭제`;
export const deleteTitle = (name: string) => `'${name}' 카테고리를 삭제할까요?`;
export const deletedMessage = (movedCount: number) =>
  movedCount > 0
    ? `카테고리를 삭제했습니다. 일정 ${movedCount}건을 '${DEFAULT_CATEGORY_NAME}'으로 옮겼습니다.`
    : '카테고리를 삭제했습니다.';

export const movedLine = (count: number) =>
  count > 0
    ? `일정 ${count}건이 '${DEFAULT_CATEGORY_NAME}' 카테고리로 옮겨집니다.`
    : '옮겨질 일정이 없습니다.';

// 받침 유무로 '으로'/'로'를 고른다(ㄹ 받침은 '로'). 한글이 아니면 '(으)로'
function eulo(word: string): string {
  const code = word.charCodeAt(word.length - 1);
  if (code < 0xac00 || code > 0xd7a3) return '(으)로';
  const jong = (code - 0xac00) % 28;
  return jong === 0 || jong === 8 ? '로' : '으로';
}

/** 공유 상대 이름. 탈퇴했으면 '탈퇴한 회원'(BR-07) */
export function requesterName(r: CategoryShareImpact['requester']): string {
  if (r.withdrawn) return '탈퇴한 회원';
  return r.displayName ?? r.loginId ?? '알 수 없는 회원';
}

export function shareImpactLine(s: CategoryShareImpact): string {
  const who = requesterName(s.requester);
  if (s.result === 'REVOKED' || s.remainingScope.length === 0) {
    return `${who} 님과의 공유는 범위가 비어 끝납니다(철회됨, 범위 소멸).`;
  }
  const last = s.remainingScope[s.remainingScope.length - 1]!.name;
  const names = s.remainingScope.map((c) => `'${c.name}'`).join(', ');
  return `${who} 님과의 공유 범위가 ${names}${eulo(last)} 줄어듭니다.`;
}

export function defaultExposureLine(who: CategoryShareImpact['requester']): string {
  const name = requesterName(who);
  return `'${DEFAULT_CATEGORY_NAME}'이 ${name} 님과의 공유 범위에 있어 옮겨진 일정이 ${name} 님에게 보이게 됩니다.`;
}

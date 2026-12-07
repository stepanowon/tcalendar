import { filterLabels } from '../labels';
import type { CategoryOption, SharerOption } from '../api/scheduleApi';
import { SHARER_ME } from './filterParams';

/** 공유자 선택지의 글자: '나'(`me`) 또는 표시 이름 */
export function sharerLabel(option: SharerOption): string {
  return option.value === SHARER_ME ? filterLabels.me : (option.displayName ?? option.value);
}

/** 카테고리 선택지의 글자: 내 것은 이름, 공유받은 것은 '표시 이름 / 카테고리명'(Q-42) */
export function categoryLabel(option: CategoryOption): string {
  return option.owner ? `${option.owner.displayName} / ${option.name}` : option.name;
}

/** 그룹 제목 옆 글자: "(전체)" 또는 "(2개 선택)"(Q-164) */
export function selectionSummary(count: number): string {
  return count === 0 ? filterLabels.all : filterLabels.selected(count);
}

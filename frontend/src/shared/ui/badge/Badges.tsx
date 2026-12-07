import { messages } from '@/shared/messages';
import { Icon, type IconName } from '../icons';
import { uiLabels } from '../labels';

export type ProgressStatus = 'NOT_STARTED' | 'IN_PROGRESS' | 'COMPLETED' | 'OVERDUE';

const progressStyle: Record<ProgressStatus, { icon: IconName; box: string }> = {
  NOT_STARTED: { icon: 'circle', box: 'bg-status-todo-bg text-status-todo-fg' }, // 빈 원
  IN_PROGRESS: { icon: 'play', box: 'bg-status-doing-bg text-status-doing-fg' }, // 오른쪽 삼각형
  COMPLETED: { icon: 'check', box: 'bg-status-done-bg text-status-done-fg' }, // 체크
  OVERDUE: { icon: 'alert', box: 'bg-status-overdue-bg text-status-overdue-fg' }, // 삼각형 안 느낌표
};

/**
 * 진행 상태 배지(스타일 가이드 3.3절). 기호와 글자 라벨이 본체이고 색은 보조라 흑백에서도 구분된다(NFR-32, Q-156).
 * `symbolOnly`는 칩처럼 좁은 곳용으로 기호만 보이고 라벨은 접근성 이름으로 남는다.
 */
export function ProgressBadge({
  status,
  symbolOnly = false,
}: {
  status: ProgressStatus;
  symbolOnly?: boolean;
}) {
  const style = progressStyle[status];
  const label = uiLabels.progress[status];
  return (
    <span
      data-status={status}
      className={`inline-flex h-5 items-center gap-1 rounded-sm px-1.5 text-xs font-medium ${style.box}`}
    >
      <Icon name={style.icon} size="xs" />
      {symbolOnly ? <span className="sr-only">{label}</span> : <span>{label}</span>}
    </span>
  );
}

export type OwnershipKind = 'own' | 'shared';
export type BadgeSize = 'xs' | 'sm' | 'md' | 'lg';

const badgeSize: Record<BadgeSize, string> = {
  xs: 'size-3.5 text-[0.625rem]',
  sm: 'size-4 text-[0.6875rem]',
  md: 'size-5 text-xs',
  lg: 'size-6 text-sm',
};

function firstChar(name: string): string {
  const trimmed = name.trim();
  if (typeof Intl !== 'undefined' && 'Segmenter' in Intl) {
    const segments = new Intl.Segmenter('ko', { granularity: 'grapheme' }).segment(trimmed);
    const first = segments[Symbol.iterator]().next();
    return first.done ? '' : first.value.segment;
  }
  return Array.from(trimmed)[0] ?? '';
}

/**
 * 내 일정 / 공유받은 일정 배지(와이어프레임 6.2절, 스타일 가이드 3.5절·6.6절).
 * 내 일정은 사각 `[기]`(카테고리 첫 글자), 공유받은 일정은 원형 `(김)`(소유자 표시 이름 첫 글자)이라 색을 빼도 모양과 글자로 구분된다.
 * 접근성 이름: 내 일정 "내 일정", 공유받은 일정 "공유받은 일정, 김민호, 읽기 전용".
 * `showLabel`이면 곁에 글자("내 일정" / "공유받은 일정"과 자물쇠 "읽기 전용")도 보인다.
 */
export function OwnershipBadge({
  kind,
  name,
  size = 'md',
  showLabel = false,
}: {
  kind: OwnershipKind;
  /** 내 일정은 카테고리 이름, 공유받은 일정은 소유자 표시 이름 */
  name: string;
  size?: BadgeSize;
  showLabel?: boolean;
}) {
  const shared = kind === 'shared';
  const accessibleName = shared
    ? `${uiLabels.ownership.shared}, ${name}, ${messages.readOnly}`
    : uiLabels.ownership.own;
  const shape = shared ? 'rounded-full bg-event-shared-badge' : 'rounded-sm bg-event-own-badge';
  return (
    <span className="inline-flex items-center gap-1">
      <span
        role="img"
        aria-label={accessibleName}
        data-ownership={kind}
        className={`inline-flex shrink-0 items-center justify-center font-bold text-text-inverse ${shape} ${badgeSize[size]}`}
      >
        <span aria-hidden="true">{firstChar(name)}</span>
      </span>
      {showLabel ? (
        <span
          aria-hidden="true"
          className="inline-flex items-center gap-1 text-xs text-text-secondary"
        >
          <span>{uiLabels.ownership[kind]}</span>
          {shared ? (
            <>
              <Icon name="lock" size="xs" />
              <span>{messages.readOnly}</span>
            </>
          ) : null}
        </span>
      ) : null}
    </span>
  );
}

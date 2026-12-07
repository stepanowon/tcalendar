import { OwnershipBadge, ProgressBadge, TruncatedText, ReadOnlyLabel } from '@/shared/ui';
import { messages } from '@/shared/messages';
import {
  accessibleName,
  badgeName,
  isShared,
  timeRangeText,
  type OccurrenceItem,
} from '../model/occurrence';

/** `chip`: 월뷰 칸·종일 줄(한 줄), `block`: 주·일뷰 시간 블록(제목 줄 + 시각 줄), `detailed`: 일뷰 블록(소유자 항상) */
export type EventLayout = 'chip' | 'block' | 'detailed';

/**
 * 일정 칩·블록의 안쪽(와이어프레임 6.2절, 스타일 가이드 7.5절).
 * 상태 기호 + 배지(내 일정 사각 첫 글자, 공유받은 일정 원형 소유자 첫 글자) + 제목.
 * 낭독기는 시각 요소 대신 낭독용 이름 하나를 읽는다(제목, 기간, 상태, 반복, 공유받은 일정이면 소유자와 읽기 전용, NFR-33).
 * 모바일 월뷰 칸은 배지만 보인다(`max-lg:hidden`으로 제목을 접는다. 같은 트리, NFR-04).
 */
export function EventContent({
  item,
  layout,
  titleHiddenOnNarrow = false,
}: {
  item: OccurrenceItem;
  layout: EventLayout;
  /** 모바일 월 칸처럼 좁으면 상태 기호·제목을 접고 배지만 남긴다 */
  titleHiddenOnNarrow?: boolean;
}) {
  const shared = isShared(item);
  const narrow = titleHiddenOnNarrow ? 'max-lg:hidden' : '';
  const owner = item.owner?.displayName ?? '';
  const hint = shared ? `${owner} · ${messages.readOnly}` : undefined;
  const badge = (
    <OwnershipBadge
      kind={shared ? 'shared' : 'own'}
      name={badgeName(item)}
      size={titleHiddenOnNarrow ? 'xs' : 'sm'}
    />
  );

  return (
    <div title={hint} data-ownership={shared ? 'shared' : 'own'} className="min-w-0">
      <span className="sr-only">{accessibleName(item)}</span>
      <div aria-hidden="true">
        <div className="flex min-w-0 items-center gap-1 px-1">
          <span className={narrow}>
            <ProgressBadge status={item.progressStatus} symbolOnly />
          </span>
          {badge}
          <span
            className={`min-w-0 flex-1 ${narrow} ${layout === 'chip' ? 'font-normal' : 'font-medium'}`}
          >
            <TruncatedText>{item.title}</TruncatedText>
          </span>
        </div>
        {layout === 'chip' ? null : (
          <div className="flex min-w-0 flex-wrap items-center gap-x-1 px-1 text-xs">
            <span className="tabular">{timeRangeText(item)}</span>
            <span className="max-lg:hidden">
              <ProgressBadge status={item.progressStatus} />
            </span>
            {shared ? (
              <span className={layout === 'detailed' ? '' : 'hidden'}>
                <ReadOnlyLabel />
                {owner ? <span className="ml-1">{owner}</span> : null}
              </span>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}

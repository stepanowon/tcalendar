'use client';

import { useId } from 'react';
import { messages } from '@/shared/messages';
import {
  Button,
  EmptyState,
  ErrorState,
  Loading,
  OwnershipBadge,
  ProgressBadge,
  ReadOnlyLabel,
} from '@/shared/ui';
import type { ScheduleSort, ScheduleSummary } from '../api/scheduleApi';
import { useScheduleDetailNavigation } from '../hooks/useScheduleDetailNavigation';
import { useScheduleFormNavigation } from '../hooks/useScheduleFormNavigation';
import { useScheduleList } from '../hooks/useScheduleList';
import { listLabels } from '../labels';
import { SCHEDULE_SORTS } from '../model/listParams';
import { formatRecurrenceMark, formatRowCategory, formatRowPeriod } from '../model/listView';
import { ScheduleFilter } from './ScheduleFilter';

/**
 * 일정 행(데스크톱 2줄) / 카드(모바일 4줄). 같은 마크업을 `lg`에서 줄 구성만 바꾼다(와이어프레임 5.8절 ④, 스타일 가이드 6.9절).
 * 행 전체가 누를 수 있는 영역이며 변경 수단은 두지 않는다. 공유받은 일정은 원형 배지, 읽기 전용 글자, 점선 윤곽으로 구분한다(6.2절).
 */
function ScheduleRow({
  item,
  sort,
  onOpen,
}: {
  item: ScheduleSummary;
  sort: ScheduleSort;
  onOpen: (id: string) => void;
}) {
  const shared = item.access === 'SHARED_READ_ONLY';
  const recurrence = formatRecurrenceMark(item.recurrence, sort);
  return (
    <li>
      <button
        type="button"
        onClick={() => onOpen(item.id)}
        data-ownership={shared ? 'shared' : 'own'}
        className={`block min-h-11 w-full cursor-pointer px-3 py-2 text-left hover:bg-bg-subtle active:bg-bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-focus-ring lg:min-h-13 ${
          shared
            ? 'border border-dashed border-event-shared-border'
            : 'border-b border-border-subtle'
        }`}
      >
        {/* 모바일: ①상태 + 표시 ②배지 + 제목 ③카테고리 ④기간. 데스크톱: 1행(상태, 배지, 제목, 표시) / 2행(카테고리, 기간) */}
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1 lg:flex-nowrap">
          <span className="order-1">
            <ProgressBadge status={item.progressStatus} />
          </span>
          <span className="order-3 flex min-w-0 basis-full items-start gap-2 lg:order-2 lg:basis-auto">
            <OwnershipBadge
              kind={shared ? 'shared' : 'own'}
              name={item.owner?.displayName ?? item.category.initial ?? item.category.name}
            />
            <span className="min-w-0 wrap-anywhere text-sm font-medium text-text-primary">
              {item.title}
            </span>
          </span>
          <span className="order-2 ml-auto flex items-center gap-2 lg:order-3 lg:ml-0">
            {shared ? <ReadOnlyLabel /> : null}
            {item.recurrence ? (
              <span className="rounded-sm border border-border-default px-1 text-xs font-medium text-text-secondary">
                {listLabels.recurring}
              </span>
            ) : null}
          </span>
        </span>
        <span className="mt-1 flex flex-col text-xs text-text-muted lg:mt-0 lg:flex-row lg:gap-2">
          <span className="min-w-0 wrap-anywhere">{formatRowCategory(item)}</span>
          <span aria-hidden="true" className="hidden lg:inline">
            |
          </span>
          <span className="tabular-nums">
            {formatRowPeriod(item.period)}
            {recurrence ? ` ${recurrence}` : ''}
          </span>
        </span>
      </button>
    </li>
  );
}

function SortSelect({
  sort,
  onChange,
}: {
  sort: ScheduleSort;
  onChange: (s: ScheduleSort) => void;
}) {
  const id = useId();
  return (
    <div className="flex items-center gap-2">
      <label htmlFor={id} className="text-sm font-bold text-text-primary">
        {listLabels.sort}
      </label>
      <select
        id={id}
        value={sort}
        onChange={(e) => onChange(e.target.value as ScheduleSort)}
        className="h-(--size-control-md) rounded-md border border-border-input bg-bg-surface px-2 text-sm text-text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
      >
        {SCHEDULE_SORTS.map((s) => (
          <option key={s} value={s}>
            {listLabels.sortOptions[s]}
          </option>
        ))}
      </select>
    </div>
  );
}

/**
 * SCR-08 일정 목록 화면(UC-12). 왼쪽 필터 열(모바일은 위 버튼 한 줄)과 정렬·목록으로 이루어진다.
 * 필터·정렬은 주소에 담겨 새로고침·회전에도 유지되고, 바꾸면 처음부터 다시 불러온다(NFR-04, AC-92).
 * `useSearchParams`를 쓰므로 라우트에서 Suspense 경계 안에 둔다.
 */
export function ScheduleList() {
  const list = useScheduleList();
  const detail = useScheduleDetailNavigation();
  const form = useScheduleFormNavigation();
  const filtering = list.filters.count > 0;
  const noneRegistered = !list.isPending && !list.isFailed && list.items.length === 0 && !filtering;

  let body;
  if (list.isPending) {
    body = <Loading lines={3} />;
  } else if (list.isFailed) {
    body = <ErrorState message={listLabels.loadFailed} onRetry={() => void list.refetch()} />;
  } else if (list.items.length === 0) {
    body = filtering ? (
      <EmptyState
        message={messages.filterEmpty}
        action={<Button onClick={list.filters.reset}>{messages.filterReset}</Button>}
      />
    ) : (
      <EmptyState
        message={messages.scheduleListEmpty}
        action={
          <Button variant="primary" onClick={() => form.openCreate()}>
            {listLabels.createSchedule}
          </Button>
        }
      />
    );
  } else {
    body = (
      <>
        <ul aria-label={listLabels.listName}>
          {list.items.map((item) => (
            <ScheduleRow
              key={item.id}
              item={item}
              sort={list.sort}
              onOpen={(id) => detail.open({ id })}
            />
          ))}
        </ul>
        {list.isLoadMoreFailed ? (
          <ErrorState message={listLabels.loadFailed} onRetry={() => void list.loadMore()} />
        ) : null}
        {list.hasMore ? (
          <div className="flex justify-center py-3">
            <Button
              onClick={() => void list.loadMore()}
              pending={list.isFetchingMore}
              pendingLabel={listLabels.loadingMore}
            >
              {listLabels.loadMore}
            </Button>
          </div>
        ) : null}
      </>
    );
  }

  return (
    <div className="flex flex-col gap-4 lg:flex-row">
      <ScheduleFilter kind="list" />
      <section aria-label={listLabels.title} className="min-w-0 flex-1" aria-busy={list.isPending}>
        <h1 className="sr-only">{listLabels.title}</h1>
        {noneRegistered ? null : (
          <div className="mb-2">
            <SortSelect sort={list.sort} onChange={list.setSort} />
          </div>
        )}
        {body}
      </section>
    </div>
  );
}

'use client';

import { useId, useState, type ReactNode } from 'react';
import {
  Button,
  ErrorState,
  Loading,
  ProgressBadge,
  Sheet,
  TextField,
  type ProgressStatus,
} from '@/shared/ui';
import type { ScheduleFilterOptions } from '../api/scheduleApi';
import { useScheduleFilterOptions } from '../hooks/useScheduleFilterOptions';
import { useScheduleFilters } from '../hooks/useScheduleFilters';
import { categoryLabel, selectionSummary, sharerLabel } from '../model/filterOptions';
import { PROGRESS_STATUSES, type ScheduleFilterValue } from '../model/filterParams';
import { isCalendarDate } from '../model/scheduleSchema';
import { filterLabels } from '../labels';

/** 쓰는 화면: 목록(SCR-08)은 기간 입력이 있고 상태는 반복 일정 전체 기준, 캘린더(SCR-07)는 회차 기준이다 */
export type ScheduleFilterKind = 'list' | 'calendar';

function Group({
  legend,
  count,
  note,
  children,
}: {
  legend: string;
  count: number;
  note?: string;
  children: ReactNode;
}) {
  return (
    <fieldset className="min-w-0">
      <legend className="mb-1 text-sm font-bold text-text-primary">
        {legend}{' '}
        <span className="text-xs font-normal text-text-muted">{selectionSummary(count)}</span>
      </legend>
      {note ? <p className="mb-1 text-xs text-text-muted">{note}</p> : null}
      <div className="flex flex-col">{children}</div>
    </fieldset>
  );
}

function CheckRow({
  checked,
  onChange,
  children,
}: {
  checked: boolean;
  onChange: () => void;
  children: ReactNode;
}) {
  return (
    <label className="flex min-h-8 cursor-pointer items-start gap-2 rounded-sm py-1 text-sm hover:bg-accent-subtle pointer-coarse:min-h-11">
      <input
        type="checkbox"
        checked={checked}
        onChange={onChange}
        className="mt-0.5 size-4 shrink-0 accent-accent pointer-coarse:size-5"
      />
      <span className="min-w-0 break-words">{children}</span>
    </label>
  );
}

/** 기간(목록만): 둘 다 올바를 때만 주소에 담는다. 입력 중인 값은 이 안에 두고 오류는 입력 아래에 보인다. */
function PeriodFields({
  period,
  onChange,
}: {
  period: ScheduleFilterValue['period'];
  onChange: (next: ScheduleFilterValue['period']) => void;
}) {
  const urlKey = period ? `${period.from}|${period.to}` : '';
  const [seenKey, setSeenKey] = useState(urlKey);
  const [draft, setDraft] = useState({ from: period?.from ?? '', to: period?.to ?? '' });
  // 주소가 밖에서 바뀌면(초기화 등) 입력도 따라간다
  if (seenKey !== urlKey) {
    setSeenKey(urlKey);
    setDraft({ from: period?.from ?? '', to: period?.to ?? '' });
  }

  const fromBad = draft.from !== '' && !isCalendarDate(draft.from);
  const toBad = draft.to !== '' && !isCalendarDate(draft.to);
  const incomplete = (draft.from === '') !== (draft.to === '');
  const order = !fromBad && !toBad && draft.from !== '' && draft.to !== '' && draft.from > draft.to;

  const edit = (key: 'from' | 'to', text: string) => {
    const next = { ...draft, [key]: text };
    setDraft(next);
    if (next.from === '' && next.to === '') onChange(null);
    else if (isCalendarDate(next.from) && isCalendarDate(next.to) && next.from <= next.to) {
      onChange({ from: next.from, to: next.to });
    }
  };

  return (
    <fieldset className="min-w-0">
      <legend className="mb-1 text-sm font-bold text-text-primary">{filterLabels.period}</legend>
      <div className="flex flex-col gap-2">
        <TextField
          label={filterLabels.periodFrom}
          value={draft.from}
          placeholder={filterLabels.periodPlaceholder}
          inputMode="numeric"
          autoComplete="off"
          onChange={(e) => edit('from', e.target.value)}
          error={fromBad ? filterLabels.periodInvalid : undefined}
        />
        <TextField
          label={filterLabels.periodTo}
          value={draft.to}
          placeholder={filterLabels.periodPlaceholder}
          inputMode="numeric"
          autoComplete="off"
          onChange={(e) => edit('to', e.target.value)}
          error={
            toBad
              ? filterLabels.periodInvalid
              : order
                ? filterLabels.periodOrder
                : incomplete && !fromBad
                  ? filterLabels.periodIncomplete
                  : undefined
          }
        />
      </div>
    </fieldset>
  );
}

type FieldsProps = {
  kind: ScheduleFilterKind;
  filters: ReturnType<typeof useScheduleFilters>;
  options: {
    data: ScheduleFilterOptions | undefined;
    isPending: boolean;
    isError: boolean;
    refetch: () => unknown;
  };
};

/** 데스크톱 패널과 모바일 시트가 같이 쓰는 선택지(와이어프레임 4.4절 "같은 선택지와 같은 동작") */
function FilterFields({ kind, filters, options }: FieldsProps) {
  const { value } = filters;
  const { data } = options;
  return (
    <div className="flex flex-col gap-4">
      {options.isPending ? (
        <Loading lines={2} />
      ) : options.isError || !data ? (
        // 선택지만 못 불러온 것이다. 진행 상태는 고정이라 아래에서 그대로 쓴다(6.8절: 이미 보이던 필터는 유지)
        <ErrorState
          message={filterLabels.optionsLoadFailed}
          onRetry={() => void options.refetch()}
        />
      ) : (
        <>
          <Group legend={filterLabels.sharer} count={value.sharer.length}>
            {data.sharers.map((s) => (
              <CheckRow
                key={s.value}
                checked={value.sharer.includes(s.value)}
                onChange={() => filters.toggleSharer(s.value)}
              >
                {sharerLabel(s)}
              </CheckRow>
            ))}
          </Group>
          <Group legend={filterLabels.category} count={value.category.length}>
            {data.categories.map((c) => (
              <CheckRow
                key={c.id}
                checked={value.category.includes(c.id)}
                onChange={() => filters.toggleCategory(c.id)}
              >
                {categoryLabel(c)}
              </CheckRow>
            ))}
          </Group>
        </>
      )}
      <Group
        legend={filterLabels.status}
        count={value.status.length}
        note={
          kind === 'list' ? filterLabels.recurringBasisList : filterLabels.recurringBasisCalendar
        }
      >
        {PROGRESS_STATUSES.map((s: ProgressStatus) => (
          <CheckRow
            key={s}
            checked={value.status.includes(s)}
            onChange={() => filters.toggleStatus(s)}
          >
            <ProgressBadge status={s} />
          </CheckRow>
        ))}
      </Group>
      {kind === 'list' ? <PeriodFields period={value.period} onChange={filters.setPeriod} /> : null}
    </div>
  );
}

const help = <p className="text-xs text-text-muted">{filterLabels.help}</p>;

/**
 * 필터 패널(데스크톱, 접을 수 있음)과 `[필터 (n)]` 시트(모바일·태블릿)를 한 번에 그린다(와이어프레임 4.4절, 6.3절).
 * 선택은 즉시 주소에 반영되고 같은 선택지를 어느 쪽에서든 쓴다. 목록(SCR-08)과 캘린더(SCR-07)가 같은 컴포넌트를 쓴다.
 * 배치: 왼쪽 열(데스크톱 폭 240px)에 두고, 좁은 화면에서는 본문 위 버튼 한 줄이 된다.
 */
export function ScheduleFilter({ kind }: { kind: ScheduleFilterKind }) {
  const filters = useScheduleFilters();
  const query = useScheduleFilterOptions();
  const [sheetOpen, setSheetOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const panelId = useId();
  const options = {
    data: query.data,
    isPending: query.isPending,
    isError: query.isError,
    refetch: query.refetch,
  };
  const count = filters.count;

  return (
    <div className={collapsed ? 'lg:w-auto' : 'lg:w-60 lg:shrink-0'} data-filter-root="">
      {/* 모바일·태블릿: 시트를 여는 버튼 */}
      <div className="lg:hidden" data-filter-mobile="">
        <Button onClick={() => setSheetOpen(true)} aria-haspopup="dialog">
          {filterLabels.buttonLabel(count)}
        </Button>
        <Sheet
          open={sheetOpen}
          onClose={() => setSheetOpen(false)}
          title={filterLabels.buttonLabel(count)}
          footer={
            <div className="flex justify-between gap-2">
              <Button onClick={filters.reset}>{filterLabels.reset}</Button>
              <Button variant="primary" onClick={() => setSheetOpen(false)}>
                {filterLabels.showResults}
              </Button>
            </div>
          }
        >
          <FilterFields kind={kind} filters={filters} options={options} />
          <div className="mt-4">{help}</div>
        </Sheet>
      </div>

      {/* 데스크톱: 접는 패널. 접으면 `[필터 (n)]`만 남아 다시 펼친다 */}
      <div className="hidden lg:block" data-filter-desktop="">
        {collapsed ? (
          <Button onClick={() => setCollapsed(false)} aria-expanded={false}>
            {filterLabels.buttonLabel(count)}
          </Button>
        ) : (
          <section
            id={panelId}
            aria-label={filterLabels.title}
            className="flex flex-col gap-4 border-r border-border-subtle pr-4"
          >
            <div className="flex items-center justify-between gap-2">
              <h2 className="text-base font-bold">{filterLabels.panelHeading(count)}</h2>
              <Button variant="text" size="sm" onClick={() => setCollapsed(true)} aria-expanded>
                {filterLabels.collapse}
              </Button>
            </div>
            <FilterFields kind={kind} filters={filters} options={options} />
            {help}
            <div>
              <Button onClick={filters.reset}>{filterLabels.reset}</Button>
            </div>
          </section>
        )}
      </div>
    </div>
  );
}

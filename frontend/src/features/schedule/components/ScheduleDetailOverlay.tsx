'use client';

import { useSearchParams } from 'next/navigation';
import { useState, type ReactNode } from 'react';
import { ApiError, useSession } from '@/shared/api';
import { messageForError, messages } from '@/shared/messages';
import {
  Button,
  ConfirmDialog,
  ErrorState,
  ExpandableText,
  ForbiddenState,
  Loading,
  OwnershipBadge,
  Panel,
  ProgressBadge,
  ReadOnlyLabel,
  useToast,
} from '@/shared/ui';
import type { ScheduleDetail } from '../api/scheduleApi';
import { useDeleteSchedule, useScheduleDetail, useSetCompletion } from '../hooks/useScheduleDetail';
import { useScheduleDetailNavigation } from '../hooks/useScheduleDetailNavigation';
import { detailLabels, scheduleLabels } from '../labels';
import { formatPeriod, formatRecurrence } from '../model/detailView';
import { parseScheduleDetailTarget, type ScheduleDetailTarget } from '../model/overlayParams';

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5 sm:flex-row sm:gap-3">
      <dt className="w-20 shrink-0 text-sm text-text-secondary">{label}</dt>
      <dd className="min-w-0 flex-1 wrap-anywhere">{children}</dd>
    </div>
  );
}

/** 회차 이동(반복만, ④): 보고 있는 회차의 시작 일자와 `[<]` `[>]` */
function OccurrenceNav({
  detail,
  onMove,
}: {
  detail: ScheduleDetail;
  onMove: (date: string) => void;
}) {
  const occurrence = detail.occurrence;
  if (!occurrence) return null;
  const { previousOccurrenceStartDate: prev, nextOccurrenceStartDate: next } = occurrence;
  return (
    <div className="flex items-center gap-2" role="group" aria-label={detailLabels.occurrenceNav}>
      <span className="text-sm text-text-secondary">{detailLabels.occurrenceNav}</span>
      <Button
        size="sm"
        aria-label={detailLabels.previousOccurrence}
        disabled={!prev}
        onClick={() => prev && onMove(prev)}
      >
        &lt;
      </Button>
      <span className="text-body font-medium">{occurrence.occurrenceStartDate}</span>
      <Button
        size="sm"
        aria-label={detailLabels.nextOccurrence}
        disabled={!next}
        onClick={() => next && onMove(next)}
      >
        &gt;
      </Button>
    </div>
  );
}

function DetailBody({
  detail,
  timeZone,
  onMove,
}: {
  detail: ScheduleDetail;
  timeZone: string;
  onMove: (date: string) => void;
}) {
  const shared = detail.access !== 'OWNER';
  const ownerName = detail.owner?.displayName ?? '';
  // 반복 일정은 보고 있는 회차의 기간(BR-24)
  const period = detail.occurrence?.period ?? detail.period;
  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <div className="flex items-start justify-between gap-2">
          <h3 className="flex min-w-0 items-start gap-2 text-lg font-bold">
            <OwnershipBadge
              kind={shared ? 'shared' : 'own'}
              name={shared ? ownerName : detail.category.name}
            />
            <span className="min-w-0 wrap-anywhere">{detail.title}</span>
          </h3>
          <ProgressBadge status={detail.progressStatus} />
        </div>
        {shared ? (
          <p className="flex flex-wrap items-center gap-2 text-sm text-text-secondary">
            <ReadOnlyLabel />
            <span>{detailLabels.sharedBy(ownerName)}</span>
          </p>
        ) : null}
        {detail.occurrence ? (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <OccurrenceNav detail={detail} onMove={onMove} />
            <span className="text-xs font-medium text-text-secondary">
              {detailLabels.recurringBadge}
            </span>
          </div>
        ) : null}
      </div>
      <dl className="space-y-3 text-body">
        <Row label={detailLabels.period}>{formatPeriod(period, timeZone)}</Row>
        <Row label={detailLabels.category}>
          {shared
            ? detailLabels.sharedCategory(ownerName, detail.category.name)
            : detail.category.name}
        </Row>
        <Row label={detailLabels.recurrence}>{formatRecurrence(detail.recurrence)}</Row>
        <Row label={detailLabels.memo}>
          {detail.memo ? (
            <ExpandableText text={detail.memo} lines={6} collapseAt={400} />
          ) : (
            <span className="text-text-muted">{detailLabels.noMemo}</span>
          )}
        </Row>
      </dl>
    </div>
  );
}

function DetailActions({
  detail,
  pending,
  onToggle,
  onEdit,
  onDelete,
  onClose,
}: {
  detail: ScheduleDetail;
  pending: boolean;
  onToggle: () => void;
  onEdit: () => void;
  onDelete: () => void;
  onClose: () => void;
}) {
  // 공유받은 일정은 변경 수단을 숨기고(비활성으로 남기지 않는다) 닫기만 둔다(⑬)
  if (detail.access !== 'OWNER') {
    return (
      <div className="flex justify-end">
        <Button onClick={onClose}>{messages.closeAction}</Button>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <Button
        variant="primary"
        pending={pending}
        pendingLabel={detailLabels.completing}
        onClick={onToggle}
      >
        {detail.completed ? detailLabels.markIncomplete : detailLabels.markComplete}
      </Button>
      <div className="flex gap-2">
        <Button className="flex-1" onClick={onEdit}>
          {detailLabels.edit}
        </Button>
        <Button className="flex-1" variant="danger" onClick={onDelete}>
          {detailLabels.deleteShort}
        </Button>
      </div>
    </div>
  );
}

/**
 * 데스크톱 오른쪽 패널·모바일 전체 화면 시트(Q-166). 불러오는 중 → 본문이 한 패널 안에서 바뀌어
 * 닫을 때 연 칩·행으로 포커스가 돌아간다.
 */
function DetailPanel({
  target,
  timeZone,
  onClose,
}: {
  target: ScheduleDetailTarget;
  timeZone: string;
  onClose: () => void;
}) {
  const nav = useScheduleDetailNavigation();
  const toast = useToast();
  const query = useScheduleDetail(target.id, target.occurrence);
  const completion = useSetCompletion(target.id, target.occurrence);
  const remove = useDeleteSchedule(target.id);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string>();
  const detail = query.data;

  const toggle = (d: ScheduleDetail) =>
    completion.mutate(
      { completed: !d.completed, occurrenceStartDate: d.occurrence?.occurrenceStartDate },
      {
        // 확인 없이 바로 적용하고 토스트로 알린다(Q-169)
        onSuccess: (r) => {
          setError(undefined);
          toast.success(r.completed ? detailLabels.completed : detailLabels.uncompleted);
        },
        onError: (e) => setError(messageForError(e)),
      },
    );

  const confirmDelete = () =>
    remove.mutate(undefined, {
      onSuccess: () => {
        toast.success(detailLabels.deleted);
        onClose();
      },
    });

  let body: ReactNode;
  if (detail) {
    body = (
      <div className="space-y-3">
        <DetailBody
          detail={detail}
          timeZone={timeZone}
          onMove={(occurrence) => nav.moveTo({ id: detail.id, occurrence })}
        />
        {error ? (
          <p role="alert" className="text-sm text-error-fg">
            {error}
          </p>
        ) : null}
      </div>
    );
  } else if (query.error instanceof ApiError && query.error.code === 'SCHEDULE_NOT_FOUND') {
    // 없는 일정·남의 일정·공유 범위 밖은 같은 "찾을 수 없습니다"(Q-94)
    body = <ForbiddenState message={messages.scheduleNotFound} onClose={onClose} />;
  } else if (query.isError) {
    body = (
      <div className="space-y-3">
        <ErrorState
          message={`${scheduleLabels.loadFailed} ${messageForError(query.error)}`}
          onRetry={() => void query.refetch()}
        />
        <Button onClick={onClose}>{messages.closeAction}</Button>
      </div>
    );
  } else {
    body = <Loading lines={5} />;
  }

  return (
    <>
      <Panel
        open
        onClose={onClose}
        title={detailLabels.title}
        footer={
          detail ? (
            <DetailActions
              detail={detail}
              pending={completion.isPending}
              onToggle={() => toggle(detail)}
              onEdit={() => nav.edit(detail.id)}
              onDelete={() => setConfirming(true)}
              onClose={onClose}
            />
          ) : undefined
        }
      >
        {body}
      </Panel>
      {detail ? (
        <ConfirmDialog
          open={confirming}
          title={detailLabels.deleteTitle(detail.title)}
          confirmLabel={detailLabels.delete}
          pendingLabel={detailLabels.deleting}
          pending={remove.isPending}
          error={remove.isError ? messageForError(remove.error) : undefined}
          onConfirm={confirmDelete}
          onCancel={() => {
            remove.reset();
            setConfirming(false);
          }}
        >
          <p>{detailLabels.deleteImpact}</p>
          {detail.recurrence ? <p>{detailLabels.deleteRecurringImpact}</p> : null}
        </ConfirmDialog>
      ) : null}
    </>
  );
}

/**
 * SCR-09 오버레이 호스트. 검색 파라미터 `?schedule=<id>`(반복은 `&occurrence=YYYY-MM-DD`)가 있고
 * `edit=1`이 아니면 지금 화면 위에 상세를 연다(Q-166, Q-303). `(member)` 레이아웃이 `Suspense`로 감싸 배치한다.
 */
export function ScheduleDetailOverlay() {
  const params = useSearchParams();
  const session = useSession();
  const { close } = useScheduleDetailNavigation();
  const target = parseScheduleDetailTarget(params);
  if (!target) return null;
  // 회차를 옮겨도 같은 패널을 유지한다(키는 일정 id만)
  return (
    <DetailPanel
      key={target.id}
      target={target}
      timeZone={session?.member.timeZone ?? 'UTC'}
      onClose={close}
    />
  );
}

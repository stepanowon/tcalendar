'use client';

import { useSearchParams } from 'next/navigation';
import { ApiError, useSession } from '@/shared/api';
import { todayIn } from '@/shared/lib/date';
import { messageForError, messages } from '@/shared/messages';
import { Button, ErrorState, ForbiddenState, Loading, Sheet } from '@/shared/ui';
import { useSaveSchedule, useSchedule } from '../hooks/useSchedule';
import { useScheduleFormNavigation } from '../hooks/useScheduleFormNavigation';
import { scheduleLabels } from '../labels';
import { parseScheduleFormTarget, type ScheduleFormTarget } from '../model/overlayParams';
import { emptyValues, valuesFromDetail } from '../model/scheduleSchema';
import { SCHEDULE_FORM_ID, ScheduleForm } from './ScheduleForm';

/**
 * 대화상자(lg 이상 가운데)·전체 화면 시트(lg 미만). 같은 DOM을 CSS로 바꾸므로 회전·크기 변경에도 입력이 유지된다(NFR-04).
 * 수정 모드의 불러오는 중 → 폼도 한 대화상자 안에서 바뀌어 닫을 때 연 버튼으로 포커스가 돌아간다.
 */
function ScheduleDialog({
  target,
  timeZone,
  onClose,
}: {
  target: ScheduleFormTarget;
  timeZone: string;
  onClose: () => void;
}) {
  const isEdit = target.mode === 'edit';
  const scheduleId = target.mode === 'edit' ? target.id : undefined;
  const query = useSchedule(scheduleId);
  const save = useSaveSchedule(scheduleId);
  const detail = query.data;
  const pending = save.isPending;

  let body;
  let canSave = false;
  if (!isEdit) {
    canSave = true;
    const startDate =
      target.mode === 'create' ? (target.startDate ?? todayIn(timeZone)) : todayIn(timeZone);
    body = (
      <ScheduleForm
        save={save}
        initialValues={emptyValues({
          startDate,
          startTime: target.mode === 'create' ? target.startTime : undefined,
        })}
        timeZone={timeZone}
        onSaved={onClose}
      />
    );
  } else if (detail && detail.access === 'OWNER') {
    canSave = true;
    body = (
      <ScheduleForm
        isEdit
        scheduleId={scheduleId}
        save={save}
        initialValues={valuesFromDetail(detail)}
        recurrence={detail.recurrence}
        timeZone={timeZone}
        onSaved={onClose}
      />
    );
  } else if (
    detail !== undefined ||
    (query.error instanceof ApiError && query.error.code === 'SCHEDULE_NOT_FOUND')
  ) {
    // 남의 일정·공유받은 일정·없는 일정은 같은 "찾을 수 없습니다"(Q-94)
    body = <ForbiddenState message={messages.scheduleNotFound} />;
  } else if (query.isError) {
    body = (
      <ErrorState
        message={`${scheduleLabels.loadFailed} ${messageForError(query.error)}`}
        onRetry={() => void query.refetch()}
      />
    );
  } else {
    body = <Loading lines={5} />;
  }

  return (
    <Sheet
      open
      fullScreen
      size="md"
      onClose={onClose}
      closeOnBackdrop={false}
      title={isEdit ? scheduleLabels.editTitle : scheduleLabels.createTitle}
      footer={
        <div className="flex items-center justify-between gap-2">
          <Button onClick={onClose} disabled={pending}>
            {scheduleLabels.cancel}
          </Button>
          {canSave ? (
            <Button
              type="submit"
              form={SCHEDULE_FORM_ID}
              variant="primary"
              pending={pending}
              pendingLabel={scheduleLabels.saving}
            >
              {scheduleLabels.save}
            </Button>
          ) : null}
        </div>
      }
    >
      {body}
    </Sheet>
  );
}

/**
 * SCR-10 오버레이 호스트. 검색 파라미터(`?schedule=new` 등, `model/overlayParams`)가 있으면
 * 지금 화면 위에 등록·수정 폼을 연다(Q-166). `(member)` 레이아웃이 `Suspense`로 감싸 배치한다.
 */
export function ScheduleFormOverlay() {
  const params = useSearchParams();
  const session = useSession();
  const { close } = useScheduleFormNavigation();
  const target = parseScheduleFormTarget(params);
  if (!target) return null;
  const key =
    target.mode === 'edit' ? target.id : `new|${target.startDate ?? ''}|${target.startTime ?? ''}`;
  return (
    <ScheduleDialog
      key={key}
      target={target}
      timeZone={session?.member.timeZone ?? 'UTC'}
      onClose={close}
    />
  );
}

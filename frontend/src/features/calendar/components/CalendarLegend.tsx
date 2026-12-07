'use client';

import { useId, useState } from 'react';
import { messages } from '@/shared/messages';
import { Button, OwnershipBadge, ProgressBadge } from '@/shared/ui';
import { PROGRESS_STATUSES } from '@/features/schedule';
import { calendarLabels } from '../labels';

/**
 * 범례(와이어프레임 5.7절 ⑥): 내 일정 사각 배지, 공유받은 일정 원형 배지와 읽기 전용, 상태 기호 4종.
 * 데스크톱은 격자 아래에 항상 보이고 모바일은 `[범례 보기]`로 연다(같은 트리, 보임만 CSS로 바꾼다).
 */
export function CalendarLegend() {
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <section aria-label={calendarLabels.legendTitle} className="min-w-0">
      <div className="lg:hidden">
        <Button aria-expanded={open} aria-controls={id} onClick={() => setOpen((v) => !v)}>
          {open ? calendarLabels.legendClose : calendarLabels.legendOpen}
        </Button>
      </div>
      <ul
        id={id}
        className={`${open ? 'flex' : 'hidden'} mt-2 flex-wrap items-center gap-x-4 gap-y-2 text-xs text-text-secondary lg:mt-0 lg:flex`}
      >
        <li className="inline-flex items-center gap-1">
          <OwnershipBadge kind="own" name="가" size="sm" />
          <span>{calendarLabels.legendOwn}</span>
        </li>
        <li className="inline-flex items-center gap-1">
          <OwnershipBadge kind="shared" name="나" size="sm" />
          <span>
            {calendarLabels.legendShared} ({messages.readOnly})
          </span>
        </li>
        {PROGRESS_STATUSES.map((s) => (
          <li key={s}>
            <ProgressBadge status={s} />
          </li>
        ))}
      </ul>
    </section>
  );
}

import { InlineMessage } from '@/shared/ui';
import type { Notice } from '../model/validationNotice';

/** 입력 가까이의 안내(일광 절약 시간으로 정해진 시각 등, 와이어프레임 6.4절). 입력이 바뀌면 갱신된다 */
export function ScheduleNotices({ notices }: { notices: Notice[] }) {
  if (notices.length === 0) return null;
  return (
    <div className="flex flex-col gap-2" data-testid="schedule-notices">
      {notices.map((n) => (
        <InlineMessage key={n.text} kind={n.kind}>
          {n.text}
        </InlineMessage>
      ))}
    </div>
  );
}

// SCR-09 표시 문자열. 시각은 서버가 보는 회원 시간대로 준 오프셋 문자열이라 적힌 현지 값을 그대로 읽는다(변환하지 않는다, API 2.3절).
import { formatDate, formatTime } from '@/shared/lib';
import { detailLabels, scheduleLabels } from '../labels';
import type { Recurrence } from '../api/scheduleApi';
import type { ScheduleDetail } from '../api/scheduleApi';

type Period = ScheduleDetail['period'];

/**
 * 기간 표시(와이어프레임 5.9절 ⑤): 시각 일정은 `2027-01-04 09:00 ~ 10:00 (Asia/Seoul)`(날짜가 다르면 종료에도 날짜),
 * 종일은 `종일 2027-01-04`(여러 날이면 `종일 시작 ~ 종료`)이며 시간대 이름을 덧붙인다.
 */
export function formatPeriod(period: Period, timeZone: string): string {
  let text: string;
  if (period.allDay || !period.start || !period.end) {
    const start = formatDate(period.startDate ?? period.start ?? '');
    const end = formatDate(period.endDate ?? period.end ?? start);
    text = `${detailLabels.allDay} ${start}${end === start ? '' : ` ~ ${end}`}`;
  } else {
    const startDate = formatDate(period.start);
    const endDate = formatDate(period.end);
    const end =
      endDate === startDate ? formatTime(period.end) : `${endDate} ${formatTime(period.end)}`;
    text = `${startDate} ${formatTime(period.start)} ~ ${end}`;
  }
  return `${text} (${timeZone})`;
}

/** 반복 규칙 문장(⑤ 아래 ⑦): `매주 월요일, 무기한`. 반복이 없으면 "없음". */
export function formatRecurrence(recurrence: Recurrence | null): string {
  if (!recurrence) return detailLabels.recurrenceNone;
  const base = {
    DAILY: detailLabels.recurrenceDaily,
    WEEKLY: detailLabels.recurrenceWeekly,
    MONTHLY: detailLabels.recurrenceMonthly,
    YEARLY: detailLabels.recurrenceYearly,
  }[recurrence.frequency];
  const names = recurrence.weekdays.map((d) => scheduleLabels.weekdayNames[d]);
  const head = names.length > 0 ? `${base} ${detailLabels.weekdayList(names)}` : base;
  const end =
    recurrence.end.type === 'UNTIL_DATE' && recurrence.end.untilDate
      ? detailLabels.recurrenceEndUntil(formatDate(recurrence.end.untilDate))
      : detailLabels.recurrenceEndNone;
  return `${head}, ${end}`;
}

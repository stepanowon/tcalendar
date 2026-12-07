import { calendarLabels } from '../labels';

type Props = {
  /** YYYY-MM-DD */
  date: string;
  dow: number;
  today: boolean;
  /** 보이는 달이 아닌 날(6주 격자의 앞뒤) */
  other: boolean;
  /** 모바일 월뷰에서 고른 날 */
  selected: boolean;
};

/**
 * 월뷰 칸의 날짜 숫자(와이어프레임 5.7절 ⑦). 오늘은 둥근 표시와 글자 "오늘"(데스크톱 보임, 모바일은 `<11>` 표기),
 * 선택한 날은 윤곽과 `[13]` 표기다. 색이 아니라 모양과 글자로 구분한다(NFR-32, Q-298).
 * FullCalendar가 날짜 숫자를 낭독 대상에서 빼고(`aria-hidden`) 칸에 날짜 낭독 글자를 따로 두므로 눌림 대상이 아니다.
 * 누름은 캘린더의 날짜 누름(`dateClick`)이 처리한다.
 */
export function DayNumber({ date, dow, today, other, selected }: Props) {
  const day = Number(date.slice(8));
  const color = dow === 0 ? 'text-sunday' : other ? 'text-text-muted' : 'text-text-primary';
  const shape = today
    ? 'rounded-full bg-today-pill px-1.5 text-today-pill-fg'
    : selected
      ? 'rounded-full ring-2 ring-selected-ring px-1.5'
      : 'px-1.5';
  const mark = today ? `<${day}>` : selected ? `[${day}]` : null;
  return (
    <span data-date={date} className="tabular inline-flex min-h-6 items-center gap-1 text-xs">
      <span
        data-today={today ? '' : undefined}
        data-selected={selected ? '' : undefined}
        className={`inline-flex min-w-6 items-center justify-center py-0.5 ${color} ${shape}`}
      >
        {mark ? (
          <>
            <span className="lg:hidden">{mark}</span>
            <span className="max-lg:hidden">{day}</span>
          </>
        ) : (
          day
        )}
      </span>
      {today ? (
        <span className="text-xs font-medium text-info-fg max-lg:hidden">
          {calendarLabels.today}
        </span>
      ) : null}
    </span>
  );
}

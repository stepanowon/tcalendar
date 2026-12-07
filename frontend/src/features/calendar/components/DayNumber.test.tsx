// FE-19: 월뷰 날짜 숫자(Q-298, NFR-32, AC-46)
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { DayNumber } from './DayNumber';

const base = { date: '2027-01-11', dow: 1, today: false, other: false, selected: false };

describe('DayNumber', () => {
  it('Q298_오늘은 글자 "오늘"과 둥근 강조, 모바일 표기 <11>이 있다', () => {
    const { container } = render(<DayNumber {...base} today />);
    expect(screen.getByText('오늘')).toBeInTheDocument();
    expect(screen.getByText('<11>')).toBeInTheDocument();
    expect(container.querySelector('[data-today]')).toHaveClass('rounded-full', 'bg-today-pill');
  });

  it('오늘이 아니면 "오늘" 글자와 강조가 없다', () => {
    const { container } = render(<DayNumber {...base} />);
    expect(screen.queryByText('오늘')).toBeNull();
    expect(container.querySelector('[data-today]')).toBeNull();
    expect(screen.getByText('11')).toBeInTheDocument();
  });

  it('모바일에서 고른 날은 [13]과 윤곽으로 구분된다', () => {
    const { container } = render(<DayNumber {...base} date="2027-01-13" dow={3} selected />);
    expect(screen.getByText('[13]')).toBeInTheDocument();
    expect(container.querySelector('[data-selected]')).toHaveClass('ring-2');
  });

  it('일요일과 다른 달 날짜의 글자색', () => {
    const { container, rerender } = render(<DayNumber {...base} date="2027-01-10" dow={0} />);
    expect(container.querySelector('[data-date] > span')).toHaveClass('text-sunday');
    rerender(<DayNumber {...base} date="2026-12-30" dow={3} other />);
    expect(container.querySelector('[data-date] > span')).toHaveClass('text-text-muted');
  });
});

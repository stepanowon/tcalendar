// FE-19: 일정 칩·블록(BR-17, BR-25, FR-42, NFR-32, NFR-33, 와이어프레임 6.2절)
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { allDayOccurrence, occurrence, sharedOccurrence } from '../testkit';
import { EventContent } from './EventContent';

describe('EventContent', () => {
  it('AC48_내 일정 칩: 사각 배지(카테고리 첫 글자)와 제목, 낭독 이름에 제목·기간·상태', () => {
    const { container } = render(
      <EventContent item={occurrence({ progressStatus: 'IN_PROGRESS' })} layout="chip" />,
    );
    expect(container.querySelector('[data-ownership="own"]')).not.toBeNull();
    expect(screen.getByRole('img', { name: '내 일정', hidden: true })).toHaveTextContent('기');
    expect(screen.getByText('주간 1:1, 2027-01-13 10:00 ~ 10:30, 진행 중')).toHaveClass('sr-only');
    expect(screen.getByText('주간 1:1', { selector: 'span.block' })).toBeInTheDocument();
    // 칩에는 시각 줄이 없다
    expect(screen.queryByText('10:00 ~ 10:30')).toBeNull();
  });

  it('NFR32_공유받은 일정: 원형 배지(소유자 글자), 점선 계열 윤곽 표식, 읽기 전용 이름', () => {
    render(<EventContent item={sharedOccurrence()} layout="chip" />);
    const badge = screen.getByRole('img', {
      name: '공유받은 일정, 김민호, 읽기 전용',
      hidden: true,
    });
    expect(badge).toHaveClass('rounded-full');
    expect(badge).toHaveTextContent('김');
    expect(screen.getByTitle('김민호 · 읽기 전용')).toHaveAttribute('data-ownership', 'shared');
  });

  it('블록(주뷰): 시각 줄이 있고 소유자는 일뷰(detailed)에서만 보인다', () => {
    const { container, rerender } = render(
      <EventContent item={sharedOccurrence()} layout="block" />,
    );
    expect(screen.getByText('01:00 ~ 02:00')).toBeInTheDocument();
    expect(container.querySelector('.hidden')).not.toBeNull(); // 소유자·읽기 전용 줄은 접힘
    rerender(<EventContent item={sharedOccurrence()} layout="detailed" />);
    expect(container.querySelector('.hidden')).toBeNull();
    expect(screen.getAllByText('김민호').length).toBeGreaterThan(0);
    expect(screen.getByText('읽기 전용', { selector: 'span.inline-flex' })).toBeInTheDocument();
  });

  it('종일 일정 블록은 시각 대신 "종일"', () => {
    render(<EventContent item={allDayOccurrence()} layout="block" />);
    expect(screen.getByText('종일')).toBeInTheDocument();
  });

  it('모바일 월 칸에서는 기호·제목이 접히고 배지만 남는다(CSS 클래스로)', () => {
    const { container } = render(
      <EventContent item={occurrence()} layout="chip" titleHiddenOnNarrow />,
    );
    expect(container.querySelectorAll('.max-lg\\:hidden').length).toBe(2);
    expect(screen.getByRole('img', { name: '내 일정', hidden: true })).toBeInTheDocument();
  });

  it('내 일정은 소유자·읽기 전용 표시가 없다', () => {
    render(<EventContent item={occurrence()} layout="detailed" />);
    expect(screen.queryByText('읽기 전용')).toBeNull();
  });
});

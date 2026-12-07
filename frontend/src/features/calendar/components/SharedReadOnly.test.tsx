// FE-25: 공유받은 일정 읽기 전용 표시(AC-48, NFR-32, NFR-33, FR-42, BR-40, BR-48, Q-156) - 칩과 "선택한 날" 항목
import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { accessibleName } from '../model/occurrence';
import { occurrence, sharedOccurrence } from '../testkit';
import { EventContent } from './EventContent';
import { SelectedDayList } from './SelectedDayList';

const WORK = { id: '0190f3a0-1000-7000-8000-0000000000d1', name: '업무', initial: '업' };

describe('AC48 칩 구분', () => {
  it('내 일정은 사각 "업" 배지, 공유받은 일정은 원형 소유자 글자 배지다', () => {
    const { container } = render(
      <>
        <EventContent item={occurrence({ category: WORK })} layout="chip" />
        <EventContent item={sharedOccurrence()} layout="chip" />
      </>,
    );
    const own = screen.getByRole('img', { name: '내 일정', hidden: true });
    expect(own).toHaveTextContent('업');
    expect(own).toHaveClass('rounded-sm', 'bg-event-own-badge');
    expect(own).not.toHaveClass('rounded-full');
    const shared = screen.getByRole('img', { name: /^공유받은 일정/, hidden: true });
    expect(shared).toHaveTextContent('김');
    expect(shared).toHaveClass('rounded-full', 'bg-event-shared-badge');
    expect(container.querySelectorAll('[data-ownership="shared"]').length).toBeGreaterThan(0);
  });
});

describe('NFR33 낭독 이름', () => {
  it.each([
    ['NOT_STARTED', '시작 전'],
    ['IN_PROGRESS', '진행 중'],
    ['COMPLETED', '완료'],
    ['OVERDUE', '기한 초과'],
  ] as const)(
    '공유받은 일정(%s)은 제목, 기간, 상태, 소유자, 읽기 전용을 읽는다',
    (status, label) => {
      const name = accessibleName(sharedOccurrence({ progressStatus: status }));
      expect(name).toBe(
        `고객사 화상 회의, 2027-01-13 01:00 ~ 02:00, ${label}, 공유받은 일정, 김민호, 읽기 전용`,
      );
    },
  );

  it('칩의 낭독 전용 글자에 같은 이름이 들어 있다', () => {
    render(<EventContent item={sharedOccurrence({ progressStatus: 'COMPLETED' })} layout="chip" />);
    expect(
      screen.getByText(
        '고객사 화상 회의, 2027-01-13 01:00 ~ 02:00, 완료, 공유받은 일정, 김민호, 읽기 전용',
      ),
    ).toHaveClass('sr-only');
  });
});

describe('"선택한 날" 항목(모바일)', () => {
  it('공유받은 항목은 점선 윤곽, 원형 배지, 읽기 전용, 소유자 / 카테고리, 상태를 보이고 내 항목은 아니다', () => {
    render(
      <SelectedDayList
        date="2027-01-13"
        items={[
          occurrence({ title: '내 회의', category: WORK, progressStatus: 'IN_PROGRESS' }),
          sharedOccurrence({ progressStatus: 'OVERDUE' }),
        ]}
        onOpen={vi.fn()}
        onCreate={vi.fn()}
      />,
    );
    const items = screen.getAllByRole('listitem');
    const own = within(items[0]!).getByRole('button');
    const shared = within(items[1]!).getByRole('button');
    expect(own).not.toHaveClass('border-dashed');
    expect(within(own).getByRole('img', { name: '내 일정' })).toHaveTextContent('업');
    expect(within(own).getByText('진행 중')).toBeInTheDocument();
    expect(within(own).queryByText('읽기 전용')).toBeNull();

    expect(shared).toHaveClass('border-dashed');
    expect(
      within(shared).getByRole('img', { name: '공유받은 일정, 김민호, 읽기 전용' }),
    ).toHaveClass('rounded-full');
    expect(within(shared).getByText('읽기 전용')).toBeInTheDocument();
    expect(within(shared).getByText('김민호 / 출장')).toBeInTheDocument();
    expect(within(shared).getByText('기한 초과')).toBeInTheDocument();
    expect(within(shared).queryByRole('button')).toBeNull(); // 변경 수단 없음
  });
});

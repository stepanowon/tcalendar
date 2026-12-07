// FE-05 완료 조건 2: 진행 상태와 배지가 흑백에서도 기호·모양·글자로 구분된다 (NFR-32, Q-156, 와이어프레임 6.2절)
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { OwnershipBadge, ProgressBadge, type ProgressStatus } from './Badges';

const STATUSES: ProgressStatus[] = ['NOT_STARTED', 'IN_PROGRESS', 'COMPLETED', 'OVERDUE'];

describe('NFR-32, Q-156 진행 상태 배지', () => {
  it('4종이 시작 전/진행 중/완료/기한 초과 글자를 가지고 서로 다르다', () => {
    const texts = STATUSES.map((status) => {
      const { container, unmount } = render(<ProgressBadge status={status} />);
      const text = container.textContent;
      unmount();
      return text;
    });
    expect(texts).toEqual(['시작 전', '진행 중', '완료', '기한 초과']);
    expect(new Set(texts).size).toBe(4);
  });

  it('4종의 기호(아이콘 모양)도 서로 다르다', () => {
    const shapes = STATUSES.map((status) => {
      const { container, unmount } = render(<ProgressBadge status={status} />);
      const d = container.querySelector('svg')!.innerHTML;
      unmount();
      return d;
    });
    expect(new Set(shapes).size).toBe(4);
  });

  it('기호는 장식이라 보조기기에서 숨기고 글자가 이름이다', () => {
    const { container } = render(<ProgressBadge status="OVERDUE" />);
    expect(container.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
    expect(screen.getByText('기한 초과')).toBeVisible();
  });

  it('기호만 보이는 형태에서도 라벨이 접근성 이름으로 남는다', () => {
    render(<ProgressBadge status="COMPLETED" symbolOnly />);
    expect(screen.getByText('완료')).toHaveClass('sr-only');
  });
});

describe('NFR-32, Q-156 내 일정 / 공유받은 일정 배지', () => {
  it('두 종이 접근성 이름(글자)으로 구분된다', () => {
    render(
      <>
        <OwnershipBadge kind="own" name="기본" />
        <OwnershipBadge kind="shared" name="김민호" />
      </>,
    );
    expect(screen.getByRole('img', { name: '내 일정' })).toBeInTheDocument();
    expect(
      screen.getByRole('img', { name: '공유받은 일정, 김민호, 읽기 전용' }),
    ).toBeInTheDocument();
  });

  it('첫 글자를 보이고(카테고리/소유자) 모양이 사각과 원형으로 다르다', () => {
    render(
      <>
        <OwnershipBadge kind="own" name="기본" />
        <OwnershipBadge kind="shared" name="김민호" />
      </>,
    );
    const own = screen.getByRole('img', { name: '내 일정' });
    const shared = screen.getByRole('img', { name: /공유받은 일정/ });
    expect(own).toHaveTextContent('기');
    expect(shared).toHaveTextContent('김');
    expect(own.className).toContain('rounded-sm');
    expect(own.className).not.toContain('rounded-full');
    expect(shared.className).toContain('rounded-full');
  });

  it('색 클래스를 빼도 글자와 모양 클래스가 서로 다르다', () => {
    const strip = (el: HTMLElement) =>
      el.className
        .split(/\s+/)
        .filter((c) => !/^(bg|text|border)-/.test(c))
        .sort();
    render(
      <>
        <OwnershipBadge kind="own" name="기본" />
        <OwnershipBadge kind="shared" name="기본" />
      </>,
    );
    const own = screen.getByRole('img', { name: '내 일정' });
    const shared = screen.getByRole('img', { name: /공유받은 일정/ });
    expect(strip(own)).not.toEqual(strip(shared));
    expect(own.getAttribute('aria-label')).not.toEqual(shared.getAttribute('aria-label'));
  });

  it('showLabel이면 글자가 보이고 공유받은 일정에는 자물쇠와 "읽기 전용"이 붙는다', () => {
    const { container } = render(
      <>
        <OwnershipBadge kind="own" name="기본" showLabel />
        <OwnershipBadge kind="shared" name="김민호" showLabel />
      </>,
    );
    expect(container).toHaveTextContent('내 일정');
    expect(container).toHaveTextContent('공유받은 일정');
    expect(container.querySelectorAll('[data-icon="lock"]')).toHaveLength(1);
    expect(container).toHaveTextContent('읽기 전용');
  });

  it('이모지·결합 문자도 첫 글자 하나로 자른다', () => {
    render(<OwnershipBadge kind="own" name="👨‍👩‍👧 가족" />);
    expect(screen.getByRole('img')).toHaveTextContent(/^👨‍👩‍👧$/);
  });

  it('크기별 클래스가 다르다', () => {
    render(
      <>
        <OwnershipBadge kind="own" name="가" size="xs" />
        <OwnershipBadge kind="own" name="나" size="lg" />
      </>,
    );
    const [xs, lg] = screen.getAllByRole('img');
    expect(xs!.className).toContain('size-3.5');
    expect(lg!.className).toContain('size-6');
  });
});

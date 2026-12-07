// 와이어프레임 6.8절 불러오는 중·빈 상태·오류·읽기 전용·권한 없음·긴 내용, 스타일 가이드 6.9절
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { messages } from '@/shared/messages';
import { Button } from '../form/Button';
import {
  EmptyState,
  ErrorState,
  ExpandableText,
  ForbiddenState,
  Loading,
  ReadOnlyLabel,
  TruncatedText,
} from './States';

describe('6.8절 불러오는 중', () => {
  it('자리 표시 줄 3개와 "불러오는 중" 글자, aria-busy를 가진다', () => {
    const { container } = render(<Loading />);
    const region = screen.getByRole('status');
    expect(region).toHaveAttribute('aria-busy', 'true');
    expect(region).toHaveTextContent('불러오는 중');
    expect(container.querySelectorAll('[aria-hidden="true"] > div')).toHaveLength(3);
  });

  it('줄 수와 글자를 바꿀 수 있고 회전은 reduced-motion에서 멈추는 클래스를 가진다', () => {
    const { container } = render(<Loading lines={5} label="일정을 불러오는 중" />);
    expect(container.querySelectorAll('[aria-hidden="true"] > div')).toHaveLength(5);
    expect(screen.getByText('일정을 불러오는 중')).toBeVisible();
    expect(container.querySelector('[data-icon="spinner"]')!.getAttribute('class')).toContain(
      'motion-reduce:animate-none',
    );
  });
});

describe('6.8절 빈 상태', () => {
  it('왜 비었는지 한 문장과 행동 하나를 보인다', async () => {
    const onReset = vi.fn();
    render(
      <EmptyState
        message={messages.filterEmpty}
        action={<Button onClick={onReset}>{messages.filterReset}</Button>}
      />,
    );
    expect(screen.getByText('조건에 맞는 일정이 없습니다.')).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: '필터 초기화' }));
    expect(onReset).toHaveBeenCalled();
  });

  it('행동 없이도 그려진다', () => {
    render(<EmptyState message={messages.sentRequestsEmpty} />);
    expect(screen.getByText('보낸 요청이 없습니다.')).toBeVisible();
    expect(screen.queryByRole('button')).toBeNull();
  });
});

describe('6.8절 오류', () => {
  it('role=alert, 아이콘, 문장, [다시 시도]를 가진다', async () => {
    const onRetry = vi.fn();
    const { container } = render(
      <ErrorState message={messages.profileLoadFailed} onRetry={onRetry} />,
    );
    expect(screen.getByRole('alert')).toHaveTextContent('회원 정보를 불러오지 못했습니다.');
    expect(container.querySelector('[data-icon="alert"]')).not.toBeNull();
    await userEvent.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('onRetry가 없으면 버튼이 없다', () => {
    render(<ErrorState message="실패" />);
    expect(screen.queryByRole('button')).toBeNull();
  });
});

describe('6.8절 권한 없음·읽기 전용', () => {
  it('존재 여부를 드러내지 않는 문구와 [닫기]를 보인다 (Q-94)', async () => {
    const onClose = vi.fn();
    render(<ForbiddenState message={messages.scheduleNotFound} onClose={onClose} />);
    expect(screen.getByText('일정을 찾을 수 없습니다.')).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: '닫기' }));
    expect(onClose).toHaveBeenCalled();
  });

  it('onClose가 없으면 닫기가 없다', () => {
    render(<ForbiddenState message={messages.scheduleNotFound} />);
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('읽기 전용은 자물쇠와 "읽기 전용" 글자이고 변경 수단(버튼)이 아니다', () => {
    const { container } = render(<ReadOnlyLabel />);
    expect(container).toHaveTextContent('읽기 전용');
    expect(container.querySelector('[data-icon="lock"]')).not.toBeNull();
    expect(screen.queryByRole('button')).toBeNull();
  });
});

describe('6.8절 긴 내용', () => {
  it('한 줄 요약은 말줄임하고 전체를 title로 가진다', () => {
    render(<TruncatedText>아주 긴 일정 제목입니다</TruncatedText>);
    const el = screen.getByText('아주 긴 일정 제목입니다');
    expect(el).toHaveAttribute('title', '아주 긴 일정 제목입니다');
    expect(el.className).toContain('truncate');
  });

  it('짧은 내용은 전체를 보이고 펼침 버튼이 없다', () => {
    render(<ExpandableText text="짧은 메시지" />);
    expect(screen.getByText('짧은 메시지')).toBeVisible();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('긴 내용은 줄 수 제한으로 접히고 [전체 보기]로 펼치고 [접기]로 되돌린다', async () => {
    const user = userEvent.setup();
    const text = '가'.repeat(200);
    render(<ExpandableText text={text} lines={2} />);
    const p = screen.getByText(text);
    expect(p.style.webkitLineClamp).toBe('2');
    const toggle = screen.getByRole('button', { name: '전체 보기' });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(toggle).toHaveAttribute('aria-controls', p.id);
    await user.click(toggle);
    expect(screen.getByRole('button', { name: '접기' })).toHaveAttribute('aria-expanded', 'true');
    expect(p.style.webkitLineClamp).toBe('');
    await user.click(screen.getByRole('button', { name: '접기' }));
    expect(p.style.webkitLineClamp).toBe('2');
  });

  it('글자 수는 코드 포인트로 센다', () => {
    // UTF-16으로는 120이지만 코드 포인트로는 60이라 임계값 100 이하
    render(<ExpandableText text={'😀'.repeat(60)} collapseAt={100} />);
    expect(screen.queryByRole('button')).toBeNull();
  });
});

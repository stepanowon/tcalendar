// 와이어프레임 6.4절 토스트·안내 메시지(글자와 아이콘, 낭독기 역할), NFR-53, Q-171, 스타일 가이드 6.7절
import { act, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { InlineMessage } from './InlineMessage';
import { SUCCESS_TOAST_MS, ToastList, ToastProvider, useToast, type ToastApi } from './Toast';

afterEach(() => vi.useRealTimers());

describe('6.4절 안내 메시지', () => {
  it.each([
    ['info', '안내', 'info', 'status'],
    ['success', '완료', 'success', 'status'],
    ['warning', '주의', 'alert', 'status'],
    ['error', '오류', 'alert', 'alert'],
  ] as const)('%s: 종류 글자(%s)와 아이콘(%s)이 있고 role=%s', (kind, label, icon, role) => {
    render(<InlineMessage kind={kind}>본문 문장</InlineMessage>);
    const box = screen.getByRole(role);
    expect(box).toHaveTextContent(`${label}: 본문 문장`);
    expect(box.querySelector(`[data-icon="${icon}"]`)).toHaveAttribute('aria-hidden', 'true');
  });

  it('정보와 성공은 글자와 아이콘이 서로 다르다', () => {
    const a = render(<InlineMessage kind="info">같은 문장</InlineMessage>);
    const infoText = a.container.textContent;
    const infoIcon = a.container.querySelector('svg')!.innerHTML;
    a.unmount();
    const b = render(<InlineMessage kind="success">같은 문장</InlineMessage>);
    expect(b.container.textContent).not.toEqual(infoText);
    expect(b.container.querySelector('svg')!.innerHTML).not.toEqual(infoIcon);
  });

  it('action과 닫기 <x>를 둘 수 있고 닫기는 onDismiss를 부른다', async () => {
    const onDismiss = vi.fn();
    render(
      <InlineMessage kind="info" action={<button type="button">확인</button>} onDismiss={onDismiss}>
        받은 공유 요청 2건이 기다립니다.
      </InlineMessage>,
    );
    expect(screen.getByRole('button', { name: '확인' })).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: '닫기' }));
    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  it('onDismiss가 없으면 닫기가 없다', () => {
    render(<InlineMessage kind="warning">시간대가 다릅니다.</InlineMessage>);
    expect(screen.queryByRole('button', { name: '닫기' })).toBeNull();
  });
});

describe('6.4절 토스트', () => {
  let api: ToastApi;
  function Capture() {
    api = useToast();
    return null;
  }
  function setup() {
    return render(
      <ToastProvider>
        <Capture />
        <div aria-live="polite">
          <ToastList />
        </div>
      </ToastProvider>,
    );
  }

  it('성공은 role=status, 오류는 role=alert로 나타나고 포커스를 가져가지 않는다', () => {
    setup();
    const before = document.activeElement;
    act(() => {
      api.success('저장했습니다.');
      api.error('저장하지 못했습니다.');
    });
    expect(screen.getByRole('status')).toHaveTextContent('저장했습니다.');
    expect(screen.getByRole('alert')).toHaveTextContent('저장하지 못했습니다.');
    expect(document.activeElement).toBe(before);
  });

  it('성공은 5초 뒤 사라지고 오류는 닫을 때까지 남는다 (Q-171)', () => {
    vi.useFakeTimers();
    setup();
    act(() => {
      api.success('성공');
      api.error('오류');
    });
    act(() => {
      vi.advanceTimersByTime(SUCCESS_TOAST_MS - 1);
    });
    expect(screen.getByText(/성공/)).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(screen.queryByText(/성공/)).toBeNull();
    act(() => {
      vi.advanceTimersByTime(60_000);
    });
    expect(screen.getByRole('alert')).toHaveTextContent('오류');
  });

  it('닫기 버튼으로 닫는다', async () => {
    setup();
    act(() => {
      api.error('오류');
    });
    await userEvent.click(screen.getByRole('button', { name: '닫기' }));
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('마우스를 올리면 사라지는 시간이 멈추고 벗어나면 다시 센다', () => {
    vi.useFakeTimers();
    setup();
    act(() => {
      api.success('성공');
    });
    const toast = screen.getByRole('status');
    fireEvent.mouseEnter(toast);
    act(() => {
      vi.advanceTimersByTime(SUCCESS_TOAST_MS * 3);
    });
    expect(screen.getByText(/성공/)).toBeInTheDocument();
    fireEvent.mouseLeave(toast);
    act(() => {
      vi.advanceTimersByTime(SUCCESS_TOAST_MS);
    });
    expect(screen.queryByText(/성공/)).toBeNull();
  });

  it('포커스가 들어가 있는 동안에도 시간이 멈춘다', () => {
    vi.useFakeTimers();
    setup();
    act(() => {
      api.success('성공');
    });
    const toast = screen.getByRole('status');
    fireEvent.focus(toast);
    act(() => {
      vi.advanceTimersByTime(SUCCESS_TOAST_MS * 2);
    });
    expect(screen.getByText(/성공/)).toBeInTheDocument();
    fireEvent.blur(toast);
    act(() => {
      vi.advanceTimersByTime(SUCCESS_TOAST_MS);
    });
    expect(screen.queryByText(/성공/)).toBeNull();
  });

  it('토스트는 종류 글자와 아이콘이 있어 색 없이도 구분된다', () => {
    setup();
    act(() => {
      api.success('a');
      api.error('b');
      api.info('c');
    });
    for (const n of ['success', 'alert', 'info']) {
      expect(document.querySelector(`[data-icon="${n}"]`)).not.toBeNull();
    }
    expect(screen.getByRole('alert')).toHaveTextContent('오류: b');
    expect(screen.getAllByRole('status')[0]).toHaveTextContent('완료: a');
    expect(screen.getAllByRole('status')[1]).toHaveTextContent('안내: c');
  });

  it('여러 개가 쌓이고 id로 개별 닫을 수 있다', () => {
    setup();
    let first = 0;
    act(() => {
      first = api.info('하나');
      api.info('둘');
    });
    expect(screen.getAllByRole('status')).toHaveLength(2);
    act(() => api.dismiss(first));
    expect(screen.getAllByRole('status')).toHaveLength(1);
    expect(screen.getByText(/둘/)).toBeInTheDocument();
  });

  it('ToastProvider 밖에서 쓰면 오류를 던진다', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    expect(() => render(<Capture />)).toThrow();
  });
});

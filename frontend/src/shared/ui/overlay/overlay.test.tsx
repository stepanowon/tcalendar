// FE-05 완료 조건 1: 키보드만으로 대화상자를 열고 닫고, 포커스가 보이며 연 요소로 돌아간다 (NFR-31, 와이어프레임 4.5절·6.1절, NFR-50)
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { ConfirmDialog } from './ConfirmDialog';
import { Dialog, Panel, Sheet } from './Dialog';

function Harness({ kind = 'dialog' }: { kind?: 'dialog' | 'sheet' | 'panel' }) {
  const [open, setOpen] = useState(false);
  const Comp = kind === 'dialog' ? Dialog : kind === 'sheet' ? Sheet : Panel;
  return (
    <div>
      <button type="button" onClick={() => setOpen(true)}>
        열기
      </button>
      <Comp
        open={open}
        onClose={() => setOpen(false)}
        title="일정 등록"
        footer={<button type="button">저장</button>}
      >
        <input aria-label="제목" />
      </Comp>
    </div>
  );
}

describe('NFR-31 키보드로 대화상자 열기·닫기', () => {
  it.each(['dialog', 'sheet', 'panel'] as const)(
    '%s: 버튼에서 Enter로 열면 role=dialog, aria-modal, aria-labelledby로 제목이 연결된다',
    async (kind) => {
      const user = userEvent.setup();
      render(<Harness kind={kind} />);
      expect(screen.queryByRole('dialog')).toBeNull();
      screen.getByRole('button', { name: '열기' }).focus();
      await user.keyboard('{Enter}');
      const dialog = screen.getByRole('dialog', { name: '일정 등록' });
      expect(dialog).toHaveAttribute('aria-modal', 'true');
      expect(dialog).toHaveAccessibleName('일정 등록');
    },
  );

  it('열리면 포커스가 대화상자 안으로 이동한다', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.click(screen.getByRole('button', { name: '열기' }));
    expect(screen.getByRole('dialog')).toContainElement(document.activeElement as HTMLElement);
  });

  it('Tab 순환이 대화상자 안에 갇히고 Shift+Tab은 거꾸로 돈다', async () => {
    const user = userEvent.setup();
    render(
      <div>
        <button type="button">밖 앞</button>
        <Harness />
        <button type="button">밖 뒤</button>
      </div>,
    );
    screen.getByRole('button', { name: '열기' }).focus();
    await user.keyboard('{Enter}');
    const dialog = screen.getByRole('dialog');

    // 닫기 -> 제목 입력 -> 저장 -> 다시 닫기. 여섯 번 눌러도 안에 있다
    const seen = new Set<Element | null>();
    for (let i = 0; i < 6; i += 1) {
      expect(dialog.contains(document.activeElement)).toBe(true);
      seen.add(document.activeElement);
      await user.tab();
    }
    expect(dialog.contains(document.activeElement)).toBe(true);
    expect(seen.size).toBe(3);

    // 맨 앞 요소에서 Shift+Tab하면 맨 뒤(저장)로 가고, 맨 뒤에서 Tab하면 맨 앞으로 간다
    screen.getByRole('button', { name: '닫기' }).focus();
    await user.tab({ shift: true });
    expect(screen.getByRole('button', { name: '저장' })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole('button', { name: '닫기' })).toHaveFocus();
  });

  it('바깥 요소로 포커스가 나가려 하면 안으로 되돌린다', async () => {
    render(
      <div>
        <button type="button">밖</button>
        <Harness />
      </div>,
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: '열기' }));
    screen.getByRole('button', { name: '밖' }).focus();
    expect(screen.getByRole('dialog')).toContainElement(document.activeElement as HTMLElement);
  });

  it('Esc로 닫으면 연 버튼으로 포커스가 돌아간다', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole('button', { name: '열기' });
    opener.focus();
    await user.keyboard('{Enter}');
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(opener).toHaveFocus();
  });

  it('닫기 버튼과 바깥 영역 누르기로도 닫히고 포커스가 돌아간다', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole('button', { name: '열기' });
    await user.click(opener);
    await user.click(screen.getByRole('button', { name: '닫기' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(opener).toHaveFocus();

    await user.click(opener);
    await user.pointer({
      target: document.querySelector('[data-modal-backdrop]')!,
      keys: '[MouseLeft]',
    });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(opener).toHaveFocus();
  });

  it('열려 있는 동안 배경 스크롤을 잠그고 닫으면 원래대로 돌린다', async () => {
    const user = userEvent.setup();
    document.body.style.overflow = 'auto';
    render(<Harness />);
    await user.click(screen.getByRole('button', { name: '열기' }));
    expect(document.body.style.overflow).toBe('hidden');
    await user.keyboard('{Escape}');
    expect(document.body.style.overflow).toBe('auto');
    document.body.style.overflow = '';
  });

  it('포커스 요소에 보이는 윤곽 클래스가 있고 윤곽을 지우지 않는다', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.click(screen.getByRole('button', { name: '열기' }));
    const close = screen.getByRole('button', { name: '닫기' });
    expect(close.className).toContain('focus-visible:outline-2');
    expect(close.className).toContain('focus-visible:outline-focus-ring');
    for (const el of screen.getByRole('dialog').querySelectorAll('button, a, input')) {
      expect(el.className).not.toMatch(/outline-none/);
    }
  });

  it('겹친 대화상자는 맨 위 층만 Esc에 닫히고 닫으면 아래 층의 연 요소로 돌아간다', async () => {
    const user = userEvent.setup();
    function Nested() {
      const [a, setA] = useState(false);
      const [b, setB] = useState(false);
      return (
        <>
          <button type="button" onClick={() => setA(true)}>
            첫째 열기
          </button>
          <Dialog open={a} onClose={() => setA(false)} title="첫째">
            <button type="button" onClick={() => setB(true)}>
              둘째 열기
            </button>
          </Dialog>
          <Dialog open={b} onClose={() => setB(false)} title="둘째">
            <p>내용</p>
          </Dialog>
        </>
      );
    }
    render(<Nested />);
    await user.click(screen.getByRole('button', { name: '첫째 열기' }));
    await user.click(screen.getByRole('button', { name: '둘째 열기' }));
    expect(screen.getAllByRole('dialog')).toHaveLength(2);
    await user.keyboard('{Escape}');
    expect(screen.getAllByRole('dialog')).toHaveLength(1);
    expect(screen.getByRole('button', { name: '둘째 열기' })).toHaveFocus();
    expect(document.body.style.overflow).toBe('hidden');
  });
});

describe('와이어프레임 6.1절 확인 대화상자, NFR-50', () => {
  function renderConfirm(props: Partial<React.ComponentProps<typeof ConfirmDialog>> = {}) {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    render(
      <ConfirmDialog
        open
        title="'교육' 카테고리를 삭제할까요?"
        confirmLabel="카테고리 삭제"
        pendingLabel="삭제 중"
        onConfirm={onConfirm}
        onCancel={onCancel}
        {...props}
      >
        <ul>
          <li>일정 4건이 '기본' 카테고리로 옮겨집니다.</li>
          <li>이 작업은 되돌릴 수 없습니다.</li>
        </ul>
      </ConfirmDialog>,
    );
    return { onConfirm, onCancel };
  }

  it('제목과 영향 안내가 보이고 처음 포커스는 취소 버튼이다', () => {
    renderConfirm();
    expect(
      screen.getByRole('dialog', { name: "'교육' 카테고리를 삭제할까요?" }),
    ).toBeInTheDocument();
    expect(screen.getByText('이 작업은 되돌릴 수 없습니다.')).toBeVisible();
    expect(screen.getByRole('button', { name: '취소' })).toHaveFocus();
  });

  it('확정 버튼은 "확인"이 아니라 동작 이름이고 위험 스타일이며 취소 뒤(오른쪽·아래)에 온다', () => {
    renderConfirm();
    const confirm = screen.getByRole('button', { name: '카테고리 삭제' });
    expect(confirm.className).toContain('bg-error-solid');
    expect(screen.queryByRole('button', { name: '확인' })).toBeNull();
    const buttons = screen.getAllByRole('button').map((b) => b.textContent);
    expect(buttons.indexOf('취소')).toBeLessThan(buttons.indexOf('카테고리 삭제'));
  });

  it('취소, Esc, 닫기 <x>는 취소와 같고 확정은 호출되지 않는다', async () => {
    const user = userEvent.setup();
    const { onConfirm, onCancel } = renderConfirm();
    await user.click(screen.getByRole('button', { name: '취소' }));
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: '닫기' }));
    expect(onCancel).toHaveBeenCalledTimes(3);
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('확정을 누르면 onConfirm이 한 번 호출된다', async () => {
    const user = userEvent.setup();
    const { onConfirm } = renderConfirm();
    await user.click(screen.getByRole('button', { name: '카테고리 삭제' }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it('처리 중에는 "[- … 중 -]"으로 바뀌어 중복 제출을 막고 닫히지 않는다', async () => {
    const user = userEvent.setup();
    const { onConfirm, onCancel } = renderConfirm({ pending: true });
    const pending = screen.getByRole('button', { name: '삭제 중' });
    expect(pending).toHaveAttribute('aria-disabled', 'true');
    await user.click(pending);
    expect(onConfirm).not.toHaveBeenCalled();
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: '취소' }));
    expect(onCancel).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('실패하면 대화상자 안에 오류를 보인다', () => {
    renderConfirm({ error: '삭제하지 못했습니다.' });
    expect(screen.getByRole('dialog')).toContainElement(screen.getByRole('alert'));
    expect(screen.getByRole('alert')).toHaveTextContent('삭제하지 못했습니다.');
  });

  it('닫혀 있으면 아무것도 그리지 않는다', () => {
    renderConfirm({ open: false });
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

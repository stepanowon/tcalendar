// FE-04 사용자 메뉴(와이어프레임 4.1절 ④, FR-03, AC-06)
import { render, screen, cleanup } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { UserMenu } from './UserMenu';

afterEach(cleanup);

const button = () => screen.getByRole('button', { name: /사용자 메뉴, 김민호/ });

describe('FE-04 UserMenu (AC-06)', () => {
  it('처음에는 닫혀 있고 누르면 펼쳐진다', async () => {
    render(<UserMenu memberName="김민호" onLogout={vi.fn()} />);
    expect(button()).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('link', { name: '회원 정보' })).not.toBeInTheDocument();
    await userEvent.click(button());
    expect(button()).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('link', { name: '회원 정보' })).toHaveAttribute('href', '/account');
    expect(screen.getByRole('button', { name: '로그아웃' })).toBeInTheDocument();
  });

  it('로그아웃을 누르면 onLogout을 부르고 닫는다', async () => {
    const onLogout = vi.fn();
    render(<UserMenu memberName="김민호" onLogout={onLogout} />);
    await userEvent.click(button());
    await userEvent.click(screen.getByRole('button', { name: '로그아웃' }));
    expect(onLogout).toHaveBeenCalledTimes(1);
    expect(button()).toHaveAttribute('aria-expanded', 'false');
  });

  it('회원 정보 링크를 누르면 닫힌다', async () => {
    render(<UserMenu memberName="김민호" onLogout={vi.fn()} />);
    await userEvent.click(button());
    document.addEventListener('click', (e) => e.preventDefault(), { once: true }); // jsdom 이동 방지
    await userEvent.click(screen.getByRole('link', { name: '회원 정보' }));
    expect(button()).toHaveAttribute('aria-expanded', 'false');
  });

  it('NFR-31 Esc로 닫고 포커스가 메뉴 버튼으로 돌아간다', async () => {
    const user = userEvent.setup();
    render(<UserMenu memberName="김민호" onLogout={vi.fn()} />);
    await user.click(button());
    await user.tab();
    expect(screen.getByRole('link', { name: '회원 정보' })).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(button()).toHaveAttribute('aria-expanded', 'false');
    expect(button()).toHaveFocus();
  });

  it('바깥을 누르면 닫힌다', async () => {
    render(
      <div>
        <p>바깥</p>
        <UserMenu memberName="김민호" onLogout={vi.fn()} />
      </div>,
    );
    await userEvent.click(button());
    await userEvent.click(screen.getByText('바깥'));
    expect(button()).toHaveAttribute('aria-expanded', 'false');
  });

  it('포커스가 메뉴 밖으로 나가면 닫힌다', async () => {
    const user = userEvent.setup();
    render(
      <div>
        <UserMenu memberName="김민호" />
        <button type="button">다음</button>
      </div>,
    );
    await user.click(button());
    await user.tab(); // 회원 정보
    await user.tab(); // 다음
    expect(button()).toHaveAttribute('aria-expanded', 'false');
  });

  it('onLogout이 없으면 로그아웃 항목을 그리지 않는다', async () => {
    render(<UserMenu memberName="김민호" />);
    await userEvent.click(button());
    expect(screen.queryByRole('button', { name: '로그아웃' })).not.toBeInTheDocument();
  });

  it('닫힌 상태의 Esc는 아무 일도 하지 않는다', async () => {
    const user = userEvent.setup();
    render(<UserMenu memberName="김민호" />);
    button().focus();
    await user.keyboard('{Escape}');
    expect(button()).toHaveAttribute('aria-expanded', 'false');
  });
});

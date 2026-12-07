// FE-04 로그인 전 단순 틀(와이어프레임 4.1절): 서비스 이름만, 탐색·안내 띠 없음
import { render, screen, cleanup } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { LoadingScreen, PublicShell } from './PublicShell';

afterEach(cleanup);

describe('FE-04 PublicShell (와이어프레임 4.1절)', () => {
  it('상단에 TCalendar 이름과 본문만 두고 탐색은 없다', () => {
    render(
      <PublicShell>
        <p>로그인 폼</p>
      </PublicShell>,
    );
    expect(screen.getByText('TCalendar')).toBeInTheDocument();
    expect(screen.getByRole('main')).toHaveTextContent('로그인 폼');
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });
});

describe('FE-04 LoadingScreen (와이어프레임 6.8절)', () => {
  it('role=status로 불러오는 중을 알린다', () => {
    render(<LoadingScreen />);
    expect(screen.getByRole('status')).toHaveTextContent('불러오는 중');
  });
});

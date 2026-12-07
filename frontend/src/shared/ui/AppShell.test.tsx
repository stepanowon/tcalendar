// FE-04 완료조건 3·4: 탐색 전환 구조(Q-161, NFR-02)와 탭 순서·포커스(NFR-31, 와이어프레임 4.5절)
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { render, screen, within, cleanup } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MemberShell } from './AppShell';

afterEach(cleanup);

let pathname = '/calendar';
vi.mock('next/navigation', () => ({
  usePathname: () => pathname,
  useRouter: () => ({ replace: vi.fn(), push: vi.fn() }),
}));

const LABELS = ['캘린더', '목록', '카테고리', '공유', '계정'];
const HREFS = ['/calendar', '/schedules', '/categories', '/sharing', '/account'];

function renderShell(props: Partial<React.ComponentProps<typeof MemberShell>> = {}) {
  return render(
    <MemberShell memberName="김민호" {...props}>
      <button type="button">본문 버튼</button>
    </MemberShell>,
  );
}

function navs() {
  const all = screen.getAllByRole('navigation');
  expect(all).toHaveLength(2);
  const [top, tab] = all as [HTMLElement, HTMLElement];
  return { top, tab };
}

beforeEach(() => {
  pathname = '/calendar';
});

describe('FE-04 완료조건3 (Q-161, NFR-02) 상단 탐색과 하단 탭 바', () => {
  it('두 탐색이 같은 5개 라벨·순서·href를 가진다', () => {
    renderShell();
    const { top, tab } = navs();
    const read = (nav: HTMLElement) =>
      within(nav)
        .getAllByRole('link')
        .map((a) => [a.textContent, a.getAttribute('href')]);
    expect(read(top)).toEqual(LABELS.map((l, i) => [l, HREFS[i]]));
    expect(read(tab)).toEqual(read(top));
  });

  it('1024px 이상은 상단 탐색만, 미만은 탭 바만 보이도록 클래스로 전환한다', () => {
    renderShell();
    const { top, tab } = navs();
    expect(top.className).toMatch(/(^|\s)hidden(\s|$)/);
    expect(top.className).toContain('lg:block');
    expect(tab.className).toContain('lg:hidden');
    expect(tab.className).not.toMatch(/(^|\s)hidden(\s|$)/);
    // 탭 바는 화면 아래 고정, 5열 균등
    expect(tab.className).toContain('fixed');
    expect(within(tab).getByRole('list').className).toContain('grid-cols-5');
  });

  it('사용자 메뉴는 데스크톱에서만 보인다(모바일은 계정 탭)', () => {
    renderShell();
    const menuButton = screen.getByRole('button', { name: /사용자 메뉴/ });
    expect(menuButton.closest('.hidden.lg\\:block')).not.toBeNull();
  });

  it('[+ 일정]이 있고 누르면 onCreateSchedule을 부른다', async () => {
    const onCreate = vi.fn();
    renderShell({ onCreateSchedule: onCreate });
    await userEvent.click(screen.getByRole('button', { name: '일정 등록' }));
    expect(onCreate).toHaveBeenCalledTimes(1);
  });

  it('서비스 이름은 /calendar로 가는 링크다', () => {
    renderShell();
    expect(screen.getByRole('link', { name: 'TCalendar' })).toHaveAttribute('href', '/calendar');
  });

  it.each([
    ['/calendar', '캘린더'],
    ['/schedules', '목록'],
    ['/sharing/received', '공유'],
    ['/account/security', '계정'],
  ])('NFR-02 현재 경로 %s는 두 탐색 모두에서 %s에만 aria-current', (path, label) => {
    pathname = path;
    renderShell();
    const { top, tab } = navs();
    for (const nav of [top, tab]) {
      const current = within(nav)
        .getAllByRole('link')
        .filter((a) => a.getAttribute('aria-current') === 'page');
      expect(current.map((a) => a.textContent)).toEqual([label]);
    }
  });

  it('탐색에 없는 경로면 현재 표시가 없다', () => {
    pathname = '/nowhere';
    renderShell();
    expect(document.querySelector('[aria-current]')).toBeNull();
  });

  it('Q-151 받은 요청이 있으면 공유 항목에 숫자 배지와 화면 읽기 문구가 붙는다', () => {
    renderShell({ pendingShareCount: 3 });
    const { top, tab } = navs();
    for (const nav of [top, tab]) {
      const share = within(nav).getByRole('link', { name: /공유/ });
      expect(share).toHaveTextContent('3');
      expect(share).toHaveTextContent('받은 공유 요청 3건 대기 중');
      expect(within(nav).getByRole('link', { name: '캘린더' })).toBeInTheDocument();
    }
  });

  it('Q-151 0건이면 배지가 없고 99건 넘으면 99+로 줄인다', () => {
    const { unmount } = renderShell({ pendingShareCount: 0 });
    expect(screen.queryByText(/대기 중/)).not.toBeInTheDocument();
    unmount();
    renderShell({ pendingShareCount: 150 });
    expect(screen.getAllByText('99+')).toHaveLength(2);
  });

  it('NFR-33 터치 대상 최소 크기 토큰을 탐색과 [+ 일정]에 쓴다', () => {
    renderShell();
    const { tab } = navs();
    expect(within(tab).getAllByRole('link')[0]?.className).toContain('min-h-(--size-tabbar)');
    expect(screen.getByRole('button', { name: '일정 등록' }).className).toContain(
      'min-w-(--size-touch)',
    );
  });
});

describe('FE-04 토스트·안내 띠 자리(와이어프레임 4.1절 ⑤⑥⑨)', () => {
  it('토스트 영역은 내용이 없어도 role=status로 항상 있다', () => {
    renderShell();
    const status = screen.getByRole('status');
    expect(status).toBeEmptyDOMElement();
    expect(status).toHaveAttribute('aria-live', 'polite');
  });

  it('toasts와 banners를 각 자리에 그린다', () => {
    renderShell({
      toasts: <p>저장했습니다</p>,
      banners: <p>받은 공유 요청 1건이 기다립니다.</p>,
    });
    expect(within(screen.getByRole('status')).getByText('저장했습니다')).toBeInTheDocument();
    expect(screen.getByText('받은 공유 요청 1건이 기다립니다.')).toBeInTheDocument();
  });

  it('본문은 main 안에 있다', () => {
    renderShell();
    expect(within(screen.getByRole('main')).getByText('본문 버튼')).toBeInTheDocument();
  });
});

describe('FE-04 완료조건4 (NFR-31, 와이어프레임 4.5절) 탭 순서와 포커스', () => {
  it('DOM 순서가 상단 바 → 안내 띠 → 본문이다', () => {
    renderShell({ banners: <a href="/sharing/received">확인</a> });
    const header = screen.getByRole('banner');
    const banner = screen.getByRole('link', { name: '확인' });
    const main = screen.getByRole('main');
    const FOLLOWING = Node.DOCUMENT_POSITION_FOLLOWING;
    expect(header.compareDocumentPosition(banner) & FOLLOWING).toBeTruthy();
    expect(banner.compareDocumentPosition(main) & FOLLOWING).toBeTruthy();
    expect(header.contains(banner)).toBe(false);
    expect(main.contains(banner)).toBe(false);
  });

  it('Tab 키 이동이 상단 탐색 → [+ 일정] → 안내 띠 → 본문 순이다', async () => {
    renderShell({ banners: <a href="/sharing/received">확인</a> });
    const user = userEvent.setup();
    const seen: Element[] = [];
    for (let i = 0; i < 20; i++) {
      await user.tab();
      const el = document.activeElement;
      if (!el || seen.includes(el)) break;
      seen.push(el);
    }
    const indexOf = (el: Element) => seen.indexOf(el);
    const topLinks = within(navs().top).getAllByRole('link');
    const create = screen.getByRole('button', { name: '일정 등록' });
    const banner = screen.getByRole('link', { name: '확인' });
    const body = screen.getByRole('button', { name: '본문 버튼' });
    expect(indexOf(topLinks[0]!)).toBeGreaterThanOrEqual(0);
    expect(indexOf(topLinks[4]!)).toBeGreaterThan(indexOf(topLinks[0]!));
    expect(indexOf(create)).toBeGreaterThan(indexOf(topLinks[4]!));
    expect(indexOf(banner)).toBeGreaterThan(indexOf(create));
    expect(indexOf(body)).toBeGreaterThan(indexOf(banner));
    // 하단 탭 바는 본문 뒤
    const tabLinks = within(navs().tab).getAllByRole('link');
    expect(indexOf(tabLinks[0]!)).toBeGreaterThan(indexOf(body));
  });

  it('포커스 윤곽을 지우는 클래스가 없고 전역 :focus-visible 규칙이 윤곽을 그린다', () => {
    renderShell({ banners: <a href="/x">확인</a> });
    const focusables = document.querySelectorAll('a[href], button, input, [tabindex]');
    expect(focusables.length).toBeGreaterThan(10);
    for (const el of focusables) {
      expect(el.className).not.toMatch(/(^|\s)(focus:|focus-visible:)?outline-(none|0|hidden)/);
    }
    const css = readFileSync(join(process.cwd(), 'src', 'app', 'globals.css'), 'utf8');
    expect(css).toMatch(/:focus-visible\s*\{[^}]*outline:\s*2px solid var\(--color-focus-ring\)/);
  });
});

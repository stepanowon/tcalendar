import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { screen, waitFor, within, cleanup } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession, getSession } from '@/shared/api';
import { AccountScreen, isLoggingOut } from '.';
import { memberLabels } from './labels';
import {
  jsonResponse,
  loginAs,
  member,
  mockApi,
  problem,
  renderInFrame,
  type Call,
} from './testkit';

const replace = vi.fn();
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace }),
  usePathname: () => '/account',
}));

// 경로는 계약(contract/openapi/openapi.yaml)에서 가져온다. 직전 Task가 경로를 잘못 써 버그가 났었다.
const spec = readFileSync(resolve(process.cwd(), '../contract/openapi/openapi.yaml'), 'utf8');
function specHas(path: string, method: string): boolean {
  const lines = spec.split(/\r?\n/);
  const at = lines.findIndex((l) => l === `  ${path}:`);
  if (at < 0) return false;
  for (const l of lines.slice(at + 1)) {
    if (/^ {0,2}\S/.test(l)) return false; // 다음 경로나 상위 키
    if (l === `    ${method}:`) return true;
  }
  return false;
}
const EP03 = '/auth/sessions/current';
const EP20 = '/me';
const EP25 = '/time-zones';

const TIME_ZONES = ['America/New_York', 'Asia/Seoul', 'UTC'];

function browserIs(timeZone: string) {
  vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({
    timeZone,
  } as Intl.ResolvedDateTimeFormatOptions);
}

/** 상태를 가진 가짜 서버(EP-03, EP-20, EP-21, EP-25) */
function fakeServer(initial = member(), extra?: (c: Call) => Response | undefined) {
  let me = initial;
  return mockApi((c) => {
    const custom = extra?.(c);
    if (custom) return custom;
    if (c.method === 'GET' && c.path === EP20) return jsonResponse(200, me);
    if (c.method === 'GET' && c.path === EP25) return jsonResponse(200, { items: TIME_ZONES });
    if (c.method === 'PATCH' && c.path === EP20) {
      me = { ...me, ...(c.body as object) };
      return jsonResponse(200, me);
    }
    if (c.method === 'DELETE' && c.path === EP03) return jsonResponse(204);
    return problem(404, 'NOT_FOUND');
  });
}

beforeEach(() => {
  replace.mockClear();
  clearSession();
  browserIs('Asia/Seoul');
});
afterEach(() => {
  cleanup();
  clearSession();
  vi.unstubAllGlobals();
});

describe('계약 경로 확인', () => {
  it('EP-03, EP-20, EP-21, EP-25가 계약에 이 경로·메서드로 있다', () => {
    expect(specHas(EP03, 'delete')).toBe(true);
    expect(specHas(EP20, 'get')).toBe(true);
    expect(specHas(EP20, 'patch')).toBe(true);
    expect(specHas(EP25, 'get')).toBe(true);
    expect(specHas('/me/nothing', 'get')).toBe(false);
  });
});

describe('AC-07 SCR-16 회원 정보 표시', () => {
  it('식별자·이메일·표시 이름·시간대가 보이고 식별자는 수정 수단이 없다', async () => {
    loginAs(member());
    const calls = fakeServer(member({ timeZone: 'America/New_York' }));
    renderInFrame(<AccountScreen />);

    expect(await screen.findByText('jisu_lee')).toBeInTheDocument();
    expect(screen.getByText('jisu@example.com')).toBeInTheDocument();
    expect(screen.getByLabelText(/표시 이름/)).toHaveValue('이지수');
    expect(screen.getByLabelText(memberLabels.timeZone)).toHaveValue('America/New_York');
    expect(screen.getByText(memberLabels.loginIdLocked)).toBeInTheDocument();

    // 식별자·이메일은 입력 칸이 아니다
    const fields = screen.getAllByRole('textbox').map((f) => (f as HTMLInputElement).value);
    expect(fields).not.toContain('jisu_lee');
    expect(fields).not.toContain('jisu@example.com');
    expect(screen.queryByLabelText(memberLabels.loginId)).not.toBeInTheDocument();
    expect(calls.map((c) => `${c.method} ${c.path}`)).toEqual(
      expect.arrayContaining([`GET ${EP20}`, `GET ${EP25}`]),
    );
    expect(calls.some((c) => c.method === 'PATCH')).toBe(false);
  });

  it('AC-08 시간대 변경 안내가 항상 보이고 반복 일정·완료 표시 문장을 포함한다', async () => {
    loginAs(member());
    fakeServer();
    renderInFrame(<AccountScreen />);
    const notice = await screen.findByText(/시간대를 바꾸면 일정의 절대 시각은 그대로/);
    expect(notice).toHaveTextContent('종일 일정의 날짜는 바뀌지 않습니다.');
    expect(notice).toHaveTextContent('회차의 요일과 시각이 달라질 수 있습니다.');
    expect(notice).toHaveTextContent('진행 상태에 반영되지 않을 수 있습니다.');
  });

  it('불러오는 중에는 자리 표시, 실패하면 "불러오지 못했습니다" 와 다시 시도로 복구한다', async () => {
    loginAs(member());
    let fail = true;
    fakeServer(member(), (c) =>
      c.method === 'GET' && c.path === EP20 && fail ? problem(500, 'INTERNAL_ERROR') : undefined,
    );
    renderInFrame(<AccountScreen />);
    expect(screen.getAllByText('불러오는 중').length).toBeGreaterThan(0);
    expect(await screen.findByText('회원 정보를 불러오지 못했습니다.')).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText('jisu_lee')).toBeInTheDocument();
  });
});

describe('AC-36, Q-84 시간대 불일치 안내 띠 ⑥', () => {
  it('회원 서울, 브라우저 뉴욕이면 띠가 보이고 링크가 /account를 가리키며 PATCH가 없다', () => {
    browserIs('America/New_York');
    loginAs(member({ timeZone: 'Asia/Seoul' }));
    const calls = fakeServer();
    renderInFrame(<p>본문</p>);

    const banner = screen.getByText(
      /이 브라우저의 시간대\(America\/New_York\)가 회원 시간대와 다릅니다/,
    );
    expect(banner).toBeInTheDocument();
    const link = within(banner.closest('[data-kind]') as HTMLElement).getByRole('link', {
      name: '회원 정보',
    });
    expect(link).toHaveAttribute('href', '/account');
    expect(getSession()?.member.timeZone).toBe('Asia/Seoul');
    expect(calls.some((c) => c.method === 'PATCH')).toBe(false);
  });

  it('시간대 이름이 같으면 띠가 없다', () => {
    browserIs('Asia/Seoul');
    loginAs(member({ timeZone: 'Asia/Seoul' }));
    fakeServer();
    renderInFrame(<p>본문</p>);
    expect(screen.queryByText(/회원 시간대와 다릅니다/)).not.toBeInTheDocument();
  });

  it('브라우저 시간대를 알 수 없으면 띠가 없다', () => {
    browserIs('');
    loginAs(member());
    fakeServer();
    renderInFrame(<p>본문</p>);
    expect(screen.queryByText(/회원 시간대와 다릅니다/)).not.toBeInTheDocument();
  });

  it('닫으면 숨고, 로그아웃(세션 비움) 뒤 다음 로그인에는 다시 보인다', async () => {
    browserIs('America/New_York');
    loginAs(member());
    fakeServer();
    const { unmount } = renderInFrame(<p>본문</p>);
    await userEvent.click(screen.getByRole('button', { name: '닫기' }));
    expect(screen.queryByText(/회원 시간대와 다릅니다/)).not.toBeInTheDocument();
    unmount();

    // 같은 로그인 안에서 화면을 옮겨 다시 그려도 숨은 채
    renderInFrame(<p>다른 화면</p>);
    expect(screen.queryByText(/회원 시간대와 다릅니다/)).not.toBeInTheDocument();
    cleanup();

    clearSession();
    loginAs(member());
    renderInFrame(<p>다음 로그인</p>);
    expect(screen.getByText(/회원 시간대와 다릅니다/)).toBeInTheDocument();
  });

  it('회원 시간대를 브라우저와 같게 저장하면 띠가 사라진다(Q-84)', async () => {
    browserIs('America/New_York');
    loginAs(member({ timeZone: 'Asia/Seoul' }));
    fakeServer();
    renderInFrame(<AccountScreen />);
    expect(screen.getByText(/회원 시간대와 다릅니다/)).toBeInTheDocument();
    const user = userEvent.setup();
    await screen.findByText('jisu_lee');
    await user.click(screen.getByRole('button', { name: memberLabels.useDeviceTimeZone }));
    expect(screen.getByLabelText(memberLabels.timeZone)).toHaveValue('America/New_York');
    // 선택만으로는 저장되지 않는다
    expect(getSession()?.member.timeZone).toBe('Asia/Seoul');
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    await waitFor(() =>
      expect(screen.queryByText(/회원 시간대와 다릅니다/)).not.toBeInTheDocument(),
    );
    expect(getSession()?.member.timeZone).toBe('America/New_York');
  });
});

describe('AC-06 로그아웃', () => {
  async function expectLoggedOut(calls: Call[]) {
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/login'));
    expect(replace).toHaveBeenCalledTimes(1);
    expect(calls.filter((c) => c.method === 'DELETE').map((c) => c.path)).toEqual([EP03]);
    expect(getSession()).toBeNull();
    expect(isLoggingOut()).toBe(true);
  }

  it('SCR-16의 로그아웃은 EP-03 DELETE 뒤 세션을 비우고 /login으로 replace한다', async () => {
    loginAs(member());
    let sessionAtDelete: unknown = 'unset';
    const calls = fakeServer(member(), (c) => {
      if (c.method === 'DELETE') sessionAtDelete = getSession();
      return undefined;
    });
    renderInFrame(<AccountScreen />);
    await screen.findByText('jisu_lee');
    await userEvent.click(screen.getByRole('button', { name: memberLabels.logout }));
    await expectLoggedOut(calls);
    expect(sessionAtDelete).not.toBeNull(); // 호출 시점에는 아직 세션이 있었다
  });

  it('사용자 메뉴의 로그아웃도 같다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<p>본문</p>);
    await userEvent.click(screen.getByRole('button', { name: /사용자 메뉴/ }));
    await userEvent.click(screen.getByRole('button', { name: '로그아웃' }));
    await expectLoggedOut(calls);
  });

  it('EP-03이 서버 오류로 실패해도 세션을 비우고 /login으로 간다', async () => {
    loginAs(member());
    const calls = fakeServer(member(), (c) =>
      c.method === 'DELETE' ? problem(500, 'INTERNAL_ERROR') : undefined,
    );
    renderInFrame(<AccountScreen />);
    await screen.findByText('jisu_lee');
    await userEvent.click(screen.getByRole('button', { name: memberLabels.logout }));
    await expectLoggedOut(calls);
  });

  it('네트워크가 끊겨도 세션을 비우고 /login으로 간다', async () => {
    loginAs(member());
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init: RequestInit) => {
        if (init.method === 'DELETE') return Promise.reject(new TypeError('network'));
        return Promise.resolve(
          url.endsWith(EP20) ? jsonResponse(200, member()) : jsonResponse(200, { items: [] }),
        );
      }),
    );
    renderInFrame(<AccountScreen />);
    await screen.findByText('jisu_lee');
    await userEvent.click(screen.getByRole('button', { name: memberLabels.logout }));
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/login'));
    expect(getSession()).toBeNull();
  });

  it('연타해도 EP-03은 한 번만 호출한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<AccountScreen />);
    await screen.findByText('jisu_lee');
    const button = screen.getByRole('button', { name: memberLabels.logout });
    await userEvent.dblClick(button);
    await waitFor(() => expect(replace).toHaveBeenCalled());
    expect(calls.filter((c) => c.method === 'DELETE')).toHaveLength(1);
  });
});

describe('FR-04 표시 이름·시간대 수정', () => {
  it('표시 이름이 31자이면 입력 아래에 규칙을 안내하고 PATCH를 보내지 않으며 입력을 유지한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<AccountScreen />);
    const input = await screen.findByLabelText(/표시 이름/);
    const user = userEvent.setup();
    await user.clear(input);
    await user.type(input, '가'.repeat(31));
    expect(screen.getByText('31/30')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText(memberLabels.displayNameLength)).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input).toHaveValue('가'.repeat(31));
    expect(calls.some((c) => c.method === 'PATCH')).toBe(false);
  });

  it('표시 이름이 공백뿐이거나 시간대가 비면 안내한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<AccountScreen />);
    const user = userEvent.setup();
    const name = await screen.findByLabelText(/표시 이름/);
    await user.clear(name);
    await user.type(name, '   ');
    await user.clear(screen.getByLabelText(memberLabels.timeZone));
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText(memberLabels.displayNameLength)).toBeInTheDocument();
    expect(screen.getByText('입력해 주세요.')).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'PATCH')).toBe(false);
  });

  it('30자는 통과하고 앞뒤 공백을 제거해 이름만 PATCH한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<AccountScreen />);
    const user = userEvent.setup();
    const name = await screen.findByLabelText(/표시 이름/);
    await user.clear(name);
    await user.type(name, `  ${'나'.repeat(30)}  `);
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText(memberLabels.saved)).toBeInTheDocument();
    const patch = calls.filter((c) => c.method === 'PATCH');
    expect(patch).toHaveLength(1);
    expect(patch[0]).toMatchObject({ path: EP20, body: { displayName: '나'.repeat(30) } });
    expect(patch[0]?.body).not.toHaveProperty('timeZone');
    expect(getSession()?.member.displayName).toBe('나'.repeat(30));
  });

  it('시간대를 목록에서 골라 저장하면 시간대만 PATCH하고 토스트와 세션이 바뀐다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<AccountScreen />);
    const user = userEvent.setup();
    const zone = await screen.findByLabelText(memberLabels.timeZone);
    await waitFor(() =>
      expect(document.querySelectorAll('datalist option')).toHaveLength(TIME_ZONES.length),
    );
    await user.clear(zone);
    await user.type(zone, 'America/New_York');
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText(memberLabels.saved)).toBeInTheDocument();
    const patch = calls.filter((c) => c.method === 'PATCH');
    expect(patch).toHaveLength(1);
    expect(patch[0]?.body).toEqual({ timeZone: 'America/New_York' });
    expect(getSession()?.member.timeZone).toBe('America/New_York');
    expect(getSession()?.accessToken).toBe('tok');
  });

  it('지원하지 않는 시간대는 서버 오류를 시간대 입력 아래에 보이고 입력을 유지한다', async () => {
    loginAs(member());
    fakeServer(member(), (c) =>
      c.method === 'PATCH'
        ? problem(422, 'VALIDATION_FAILED', [{ field: 'timeZone', code: 'TIME_ZONE_UNSUPPORTED' }])
        : undefined,
    );
    renderInFrame(<AccountScreen />);
    const user = userEvent.setup();
    const zone = await screen.findByLabelText(memberLabels.timeZone);
    await user.clear(zone);
    await user.type(zone, 'Mars/Base');
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText('지원하지 않는 시간대입니다.')).toBeInTheDocument();
    expect(zone).toHaveValue('Mars/Base');
    expect(getSession()?.member.timeZone).toBe('Asia/Seoul');
  });

  it('필드와 무관한 저장 실패는 오류 토스트로 알리고 입력을 유지한다', async () => {
    loginAs(member());
    fakeServer(member(), (c) => (c.method === 'PATCH' ? problem(429, 'RATE_LIMITED') : undefined));
    renderInFrame(<AccountScreen />);
    const user = userEvent.setup();
    const name = await screen.findByLabelText(/표시 이름/);
    await user.clear(name);
    await user.type(name, '새 이름');
    await user.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText('잠시 뒤 다시 시도해 주세요.')).toBeInTheDocument();
    expect(name).toHaveValue('새 이름');
  });

  it('바꾼 것이 없으면 PATCH 없이 안내만 한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<AccountScreen />);
    await screen.findByLabelText(/표시 이름/);
    await userEvent.click(screen.getByRole('button', { name: memberLabels.save }));
    expect(await screen.findByText(memberLabels.nothingChanged)).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'PATCH')).toBe(false);
  });
});

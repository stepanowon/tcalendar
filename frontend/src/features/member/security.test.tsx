import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { cleanup, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession, getSession } from '@/shared/api';
import { messages } from '@/shared/messages';
import { AccountScreen, SecurityScreen, isLoggingOut } from '.';
import { securityLabels } from './labels';
import {
  changePasswordSchema,
  emailChangeSchema,
  schemaResolver,
  withdrawalSchema,
} from './model/securitySchema';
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
  usePathname: () => '/account/security',
}));

// 경로·메서드는 계약(contract/openapi/openapi.yaml)의 x-ep로 찾는다
const spec = readFileSync(resolve(process.cwd(), '../contract/openapi/openapi.yaml'), 'utf8');
function specPath(ep: string): { path: string; method: string } | null {
  const lines = spec.split(/\r?\n/);
  let path = '';
  let method = '';
  for (const l of lines) {
    const p = /^ {2}(\/\S*):$/.exec(l);
    if (p) path = p[1] ?? '';
    const m = /^ {4}(get|put|post|patch|delete):$/.exec(l);
    if (m) method = m[1] ?? '';
    if (l.trim() === `x-ep: ${ep}`) return { path, method: method.toUpperCase() };
  }
  return null;
}
const EP22 = specPath('EP-22');
const EP23 = specPath('EP-23');
const EP24 = specPath('EP-24');
const EP20 = '/me';

const CURRENT = 'oldpass123';
const NEXT = 'newpass456';

type Handlers = Partial<Record<'EP22' | 'EP23' | 'EP24', (c: Call) => Response>>;

function fakeServer(h: Handlers = {}, me = member()) {
  return mockApi((c) => {
    const is = (ep: { path: string; method: string } | null) =>
      ep !== null && c.method === ep.method && c.path === ep.path;
    if (is(EP22)) {
      return (
        h.EP22?.(c) ??
        jsonResponse(200, {
          accessToken: 'new-token',
          tokenType: 'Bearer',
          expiresIn: 900,
          member: me,
        })
      );
    }
    if (is(EP23)) return h.EP23?.(c) ?? jsonResponse(202);
    if (is(EP24)) return h.EP24?.(c) ?? jsonResponse(204);
    if (c.method === 'GET' && c.path === EP20) return jsonResponse(200, me);
    if (c.method === 'GET' && c.path === '/time-zones') return jsonResponse(200, { items: [] });
    return problem(404, 'NOT_FOUND');
  });
}

const locked = (seconds: number) =>
  new Response(
    JSON.stringify({ status: 429, code: 'CURRENT_PASSWORD_LOCKED', retryAfterSeconds: seconds }),
    { status: 429, headers: { 'Content-Type': 'application/problem+json' } },
  );

beforeEach(() => {
  replace.mockClear();
  clearSession();
});
afterEach(() => {
  cleanup();
  clearSession();
  vi.unstubAllGlobals();
});

async function fillPassword(
  user: ReturnType<typeof userEvent.setup>,
  current = CURRENT,
  next = NEXT,
) {
  await user.type(currentInput(), current);
  await user.type(newPasswordInput(), next);
}
/** 제목으로 섹션을 찾는다(섹션마다 "현재 비밀번호" 입력이 있고 제목과 버튼 이름이 같은 경우가 있다) */
const sectionOf = (title: string) =>
  within(
    screen
      .getAllByRole('region', { hidden: true })
      .find((r) => r.getAttribute('aria-label') === title)!,
  );
const headerButton = (title: string) =>
  within(screen.getByRole('heading', { level: 2, name: title })).getByRole('button');
const pwSection = () => sectionOf(securityLabels.passwordSection);
const emailSection = () => sectionOf(securityLabels.emailSection);
const currentInput = () =>
  pwSection().getByLabelText(new RegExp(`^${securityLabels.currentPassword}`));
const newPasswordInput = () =>
  pwSection().getByLabelText(new RegExp(`^${securityLabels.newPassword}`));
const submitPassword = (user: ReturnType<typeof userEvent.setup>) =>
  user.click(pwSection().getByRole('button', { name: securityLabels.changePassword }));

async function openSection(user: ReturnType<typeof userEvent.setup>, title: string) {
  await user.click(headerButton(title));
}

describe('계약 경로 확인', () => {
  it('EP-22 PUT /me/password, EP-23 POST /me/email-changes, EP-24 POST /me/withdrawal', () => {
    expect(EP22).toEqual({ path: '/me/password', method: 'PUT' });
    expect(EP23).toEqual({ path: '/me/email-changes', method: 'POST' });
    expect(EP24).toEqual({ path: '/me/withdrawal', method: 'POST' });
    expect(specPath('EP-99')).toBeNull();
  });
});

describe('SCR-17 배치(5.17절)', () => {
  it('탭·한 번에 한 섹션·모바일에서 전폭 버튼의 반응형 배치로 표시된다', async () => {
    loginAs(member());
    fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();

    const tabs = screen.getByRole('navigation', { name: '계정 하위 탭' });
    expect(within(tabs).getByRole('link', { name: '계정 보안' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(within(tabs).getByRole('link', { name: '회원 정보' })).toHaveAttribute(
      'href',
      '/account',
    );

    // 처음에는 비밀번호 변경만 펼쳐 있다
    const pw = headerButton(securityLabels.passwordSection);
    const em = headerButton(securityLabels.emailSection);
    const wd = headerButton(securityLabels.withdrawalSection);
    expect([pw, em, wd].map((b) => b.getAttribute('aria-expanded'))).toEqual([
      'true',
      'false',
      'false',
    ]);
    expect(screen.getByText(securityLabels.passwordImpact)).toBeInTheDocument();
    expect(screen.getByText(securityLabels.newPasswordHint)).toBeInTheDocument();

    await user.click(em);
    expect([pw, em, wd].map((b) => b.getAttribute('aria-expanded'))).toEqual([
      'false',
      'true',
      'false',
    ]);
    await user.click(em); // 다시 누르면 접힌다
    expect(em).toHaveAttribute('aria-expanded', 'false');
    await user.click(pw);
    expect(pw).toHaveAttribute('aria-expanded', 'true');

    // 좁은 화면: 주된 행동 버튼은 전폭, 넓은 화면(sm 이상)에서는 내용 폭
    const primary = pwSection().getByRole('button', {
      name: securityLabels.changePassword,
      hidden: true,
    });
    expect(primary.className).toContain('w-full');
    expect(primary.className).toContain('sm:w-auto');
    expect(primary.closest('div.mx-auto')?.className).toContain('max-w-2xl');
    expect(screen.getByRole('heading', { level: 1, name: '계정' })).toBeInTheDocument();
  });

  it('회원 정보 화면의 탭도 같은 구성이고 "회원 정보"가 현재 탭이다', async () => {
    loginAs(member());
    fakeServer();
    renderInFrame(<AccountScreen />);
    const tabs = screen.getByRole('navigation', { name: '계정 하위 탭' });
    expect(within(tabs).getByRole('link', { name: '회원 정보' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(within(tabs).getByRole('link', { name: '계정 보안' })).not.toHaveAttribute(
      'aria-current',
    );
    await screen.findByText('jisu_lee');
  });

  it('접으면 비밀번호 입력은 비워지고, 이메일 섹션의 새 주소는 유지된다(NFR-04)', async () => {
    loginAs(member());
    fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user);
    await openSection(user, securityLabels.emailSection);
    expect(currentInput()).toHaveValue('');

    const email = screen.getByLabelText(new RegExp(`^${securityLabels.newEmail}`));
    await user.type(email, 'new@example.com');
    const pwInEmail = emailSection().getByLabelText(
      new RegExp(`^${securityLabels.currentPassword}`),
    );
    await user.type(pwInEmail, CURRENT);
    await openSection(user, securityLabels.withdrawalSection);
    await openSection(user, securityLabels.emailSection);
    expect(email).toHaveValue('new@example.com');
    expect(pwInEmail).toHaveValue('');
  });
});

describe('AC-09 비밀번호 변경(EP-22)', () => {
  it('성공하면 새 Access Token으로 세션을 바꾸고 토스트·입력 비움, 로그아웃되지 않는다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user);
    await submitPassword(user);

    expect(await screen.findByText(securityLabels.passwordChanged)).toBeInTheDocument();
    const put = calls.filter((c) => c.method === 'PUT');
    expect(put).toEqual([
      {
        method: 'PUT',
        path: '/me/password',
        body: { currentPassword: CURRENT, newPassword: NEXT },
      },
    ]);
    expect(getSession()?.accessToken).toBe('new-token');
    expect(currentInput()).toHaveValue('');
    expect(replace).not.toHaveBeenCalled();
  });

  it('현재 비밀번호가 틀리면 입력 아래 안내와 입력 유지, 로그아웃되지 않는다', async () => {
    loginAs(member());
    fakeServer({ EP22: () => problem(403, 'CURRENT_PASSWORD_INCORRECT') });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user);
    await submitPassword(user);

    expect(await screen.findByText('현재 비밀번호가 올바르지 않습니다.')).toBeInTheDocument();
    expect(currentInput()).toHaveAttribute('aria-invalid', 'true');
    expect(currentInput()).toHaveValue(CURRENT);
    expect(newPasswordInput()).toHaveValue(NEXT);
    expect(getSession()?.accessToken).toBe('tok');
    expect(replace).not.toHaveBeenCalled();
  });

  it('Q-223 5회 틀린 뒤 6번째는 잠금 문구(분 올림)를 글자로 보이고 입력·세션을 유지하며 버튼은 잠그지 않는다', async () => {
    loginAs(member());
    let n = 0;
    const calls = fakeServer({
      EP22: () => {
        n += 1;
        return n <= 5 ? problem(403, 'CURRENT_PASSWORD_INCORRECT') : locked(14 * 60 + 1);
      },
    });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user);
    for (let i = 0; i < 5; i += 1) {
      await submitPassword(user);
      await waitFor(() => expect(calls.filter((c) => c.method === 'PUT')).toHaveLength(i + 1));
    }
    expect(await screen.findByText('현재 비밀번호가 올바르지 않습니다.')).toBeInTheDocument();
    await submitPassword(user);

    const lock = await screen.findByText(/현재 비밀번호를 5번 틀려 잠시 막았습니다\./);
    expect(lock).toHaveTextContent('15분 뒤에 다시 시도해 주세요.');
    expect(lock).toHaveTextContent('로그인 상태는 그대로 유지됩니다.');
    expect(lock).toHaveTextContent('재설정하면 이 제한도 풀립니다.');
    expect(currentInput()).toHaveValue(CURRENT);
    expect(getSession()?.accessToken).toBe('tok');
    expect(replace).not.toHaveBeenCalled();
    expect(pwSection().getByRole('button', { name: securityLabels.changePassword })).toBeEnabled();
  });

  it('새 비밀번호 규칙을 어기면 요청 없이 입력 아래 규칙을 안내한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user, CURRENT, 'short');
    await submitPassword(user);
    expect(await screen.findByText(securityLabels.passwordInvalid)).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'PUT')).toBe(false);
  });

  it('빈 값은 두 입력 모두 "입력해 주세요."로 안내한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<SecurityScreen />);
    await submitPassword(userEvent.setup());
    expect(await screen.findAllByText(messages.required)).toHaveLength(2);
    expect(calls).toHaveLength(0);
  });

  it('서버 422 정책 위반은 새 비밀번호 입력 아래에 필드 문구로 보인다', async () => {
    loginAs(member());
    fakeServer({
      EP22: () =>
        problem(422, 'VALIDATION_FAILED', [
          { field: 'newPassword', code: 'PASSWORD_SAME_AS_LOGIN_ID' },
        ]),
    });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user, CURRENT, 'jisu_lee1');
    await submitPassword(user);
    expect(
      await screen.findByText('비밀번호는 로그인 식별자와 같을 수 없습니다.'),
    ).toBeInTheDocument();
    const next = newPasswordInput();
    expect(next).toHaveAttribute('aria-invalid', 'true');
    expect(next).toHaveValue('jisu_lee1');
  });

  it('알 수 없는 서버 오류는 섹션 오류 자리에 글자로 보이고 입력을 유지한다', async () => {
    loginAs(member());
    fakeServer({ EP22: () => problem(500, 'INTERNAL_ERROR') });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user);
    await submitPassword(user);
    expect(await screen.findByText(messages.genericError)).toBeInTheDocument();
    expect(currentInput()).toHaveValue(CURRENT);
  });
});

describe('섹션 접기', () => {
  it('접으면 비밀번호 변경의 오류 안내도 비워진다', async () => {
    loginAs(member());
    fakeServer({ EP22: () => problem(500, 'INTERNAL_ERROR') });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await fillPassword(user);
    await submitPassword(user);
    expect(await screen.findByText(messages.genericError)).toBeInTheDocument();
    await openSection(user, securityLabels.emailSection);
    await openSection(user, securityLabels.passwordSection);
    expect(screen.queryByText(messages.genericError)).not.toBeInTheDocument();
  });
});

describe('AC-71, AC-83 이메일 변경 요청(EP-23)', () => {
  async function requestEmail(user: ReturnType<typeof userEvent.setup>, address: string) {
    await openSection(user, securityLabels.emailSection);
    await user.type(screen.getByLabelText(new RegExp(`^${securityLabels.newEmail}`)), address);
    await user.type(
      emailSection().getByLabelText(new RegExp(`^${securityLabels.currentPassword}`)),
      CURRENT,
    );
    await user.click(screen.getByRole('button', { name: securityLabels.sendVerification }));
  }

  it('요청 뒤 항상 같은 안내를 보이고 새 주소는 어디에도 없으며 회원 정보에는 기존 이메일만 보인다', async () => {
    loginAs(member());
    const calls = fakeServer();
    const { unmount } = renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await requestEmail(user, 'taken@example.com');

    expect(await screen.findByText(messages.emailChangeRequested)).toBeInTheDocument();
    expect(calls.filter((c) => c.method === 'POST')).toEqual([
      {
        method: 'POST',
        path: '/me/email-changes',
        body: { newEmail: 'taken@example.com', currentPassword: CURRENT },
      },
    ]);
    expect(document.body).not.toHaveTextContent('taken@example.com');
    expect(screen.getByLabelText(new RegExp(`^${securityLabels.newEmail}`))).toHaveValue('');
    unmount();

    renderInFrame(<AccountScreen />);
    expect(await screen.findByText('jisu@example.com')).toBeInTheDocument();
    expect(document.body).not.toHaveTextContent('taken@example.com');
    expect(getSession()?.member.email).toBe('jisu@example.com');
  });

  it('429 EMAIL_REQUEST_LIMITED는 "잠시 뒤 다시 시도해 주세요."를 보이고 성공 안내는 없다', async () => {
    loginAs(member());
    fakeServer({ EP23: () => problem(429, 'EMAIL_REQUEST_LIMITED') });
    renderInFrame(<SecurityScreen />);
    await requestEmail(userEvent.setup(), 'new@example.com');
    expect(await screen.findByText(messages.emailRequestLimited)).toBeInTheDocument();
    expect(screen.queryByText(messages.emailChangeRequested)).not.toBeInTheDocument();
    expect(screen.getByLabelText(new RegExp(`^${securityLabels.newEmail}`))).toHaveValue(
      'new@example.com',
    );
  });

  it('현재 비밀번호가 틀리면 그 입력 아래 안내하고, 잠기면 섹션에 잠금 문구를 보인다', async () => {
    loginAs(member());
    let lockedNow = false;
    fakeServer({
      EP23: () => (lockedNow ? locked(60) : problem(403, 'CURRENT_PASSWORD_INCORRECT')),
    });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await requestEmail(user, 'new@example.com');
    expect(await screen.findByText('현재 비밀번호가 올바르지 않습니다.')).toBeInTheDocument();

    lockedNow = true;
    await user.click(screen.getByRole('button', { name: securityLabels.sendVerification }));
    expect(await screen.findByText(/1분 뒤에 다시 시도해 주세요\./)).toBeInTheDocument();
    expect(getSession()?.accessToken).toBe('tok');
  });

  it('형식이 틀리면 요청 없이 안내하고 서버 422 형식 오류는 새 주소 입력 아래에 보인다', async () => {
    loginAs(member());
    let reach = false;
    const calls = fakeServer({
      EP23: () => {
        reach = true;
        return problem(422, 'VALIDATION_FAILED', [{ field: 'newEmail', code: 'FORMAT_INVALID' }]);
      },
    });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await requestEmail(user, 'not-an-email');
    expect(await screen.findByText(securityLabels.emailInvalid)).toBeInTheDocument();
    expect(reach).toBe(false);
    expect(calls).toHaveLength(0);

    const email = screen.getByLabelText(new RegExp(`^${securityLabels.newEmail}`));
    await user.clear(email);
    await user.type(email, 'a@b.co');
    await user.click(screen.getByRole('button', { name: securityLabels.sendVerification }));
    expect(await screen.findByText('형식을 확인해 주세요.')).toBeInTheDocument();
    expect(email).toHaveAttribute('aria-invalid', 'true');
  });
});

describe('NFR-50, AC-10 회원 탈퇴(EP-24)', () => {
  async function openDialog(user: ReturnType<typeof userEvent.setup>) {
    if (headerButton(securityLabels.withdrawalSection).getAttribute('aria-expanded') === 'false') {
      await openSection(user, securityLabels.withdrawalSection);
    }
    await user.click(
      sectionOf(securityLabels.withdrawalSection).getByRole('button', {
        name: securityLabels.withdrawalStart,
      }),
    );
    return screen.findByRole('dialog', { name: securityLabels.withdrawalDialogTitle });
  }

  it('영향 안내와 [회원 탈퇴]만 있고 확인 대화상자 없이는 EP-24가 호출되지 않는다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    await openSection(user, securityLabels.withdrawalSection);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    for (const line of securityLabels.withdrawalImpacts) {
      expect(screen.getAllByText(line).length).toBeGreaterThan(0);
    }
    expect(calls.some((c) => c.path === '/me/withdrawal')).toBe(false);

    await user.click(
      sectionOf(securityLabels.withdrawalSection).getByRole('button', {
        name: securityLabels.withdrawalStart,
      }),
    );
    const dialog = await screen.findByRole('dialog', {
      name: securityLabels.withdrawalDialogTitle,
    });
    expect(within(dialog).getByText('보낸 요청의 메시지가 지워집니다.')).toBeInTheDocument();
    expect(calls.some((c) => c.path === '/me/withdrawal')).toBe(false);

    // 취소·Esc는 아무것도 바꾸지 않는다
    await user.click(within(dialog).getByRole('button', { name: '취소' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await user.click(
      sectionOf(securityLabels.withdrawalSection).getByRole('button', {
        name: securityLabels.withdrawalStart,
      }),
    );
    await screen.findByRole('dialog');
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(calls.some((c) => c.path === '/me/withdrawal')).toBe(false);
    expect(getSession()).not.toBeNull();
  });

  it('비밀번호 없이는 탈퇴하지 않는다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    const dialog = await openDialog(user);
    await user.click(
      within(dialog).getByRole('button', { name: securityLabels.withdrawalConfirm }),
    );
    expect(await within(dialog).findByText(messages.required)).toBeInTheDocument();
    expect(calls.some((c) => c.path === '/me/withdrawal')).toBe(false);
  });

  it('성공하면 세션·캐시를 비우고 /login(탈퇴 완료 안내)으로 replace한다', async () => {
    loginAs(member());
    const calls = fakeServer();
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    const dialog = await openDialog(user);
    await user.type(within(dialog).getByLabelText(/비밀번호 확인/), CURRENT);
    await user.click(
      within(dialog).getByRole('button', { name: securityLabels.withdrawalConfirm }),
    );

    await waitFor(() => expect(replace).toHaveBeenCalledWith('/login?done=withdrawn'));
    expect(replace).toHaveBeenCalledTimes(1);
    expect(calls.filter((c) => c.path === '/me/withdrawal')).toEqual([
      { method: 'POST', path: '/me/withdrawal', body: { password: CURRENT } },
    ]);
    expect(getSession()).toBeNull();
    expect(isLoggingOut()).toBe(true);
  });

  it('비밀번호가 틀리면 대화상자 안에 안내하고 닫지 않으며 탈퇴되지 않는다', async () => {
    loginAs(member());
    fakeServer({ EP24: () => problem(403, 'CURRENT_PASSWORD_INCORRECT') });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    const dialog = await openDialog(user);
    const input = within(dialog).getByLabelText(/비밀번호 확인/);
    await user.type(input, 'wrong1234');
    await user.click(
      within(dialog).getByRole('button', { name: securityLabels.withdrawalConfirm }),
    );
    expect(
      await within(dialog).findByText('현재 비밀번호가 올바르지 않습니다.'),
    ).toBeInTheDocument();
    expect(input).toHaveValue('wrong1234');
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
    expect(getSession()).not.toBeNull();
  });

  it('잠기면 대화상자 안에 잠금 문구를 보이고 로그인은 유지되며 대화상자는 닫지 않는다', async () => {
    loginAs(member());
    fakeServer({ EP24: () => locked(900) });
    renderInFrame(<SecurityScreen />);
    const user = userEvent.setup();
    const dialog = await openDialog(user);
    await user.type(within(dialog).getByLabelText(/비밀번호 확인/), CURRENT);
    await user.click(
      within(dialog).getByRole('button', { name: securityLabels.withdrawalConfirm }),
    );
    expect(
      await within(dialog).findByText(/현재 비밀번호를 5번 틀려 잠시 막았습니다\./),
    ).toHaveTextContent('15분 뒤에 다시 시도해 주세요.');
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(getSession()?.accessToken).toBe('tok');
    expect(replace).not.toHaveBeenCalled();

    // 닫았다 다시 열면 입력과 안내가 비워져 있다
    await user.click(within(dialog).getByRole('button', { name: '취소' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    const again = await openDialog(user);
    expect(within(again).getByLabelText(/비밀번호 확인/)).toHaveValue('');
    expect(within(again).queryByText(/잠시 막았습니다/)).not.toBeInTheDocument();
  });
});

describe('입력 검증 스키마', () => {
  it('비밀번호 규칙 경계(8자, 64자, 영문+숫자)', () => {
    const ok = (newPassword: string) =>
      changePasswordSchema.safeParse({ currentPassword: 'x', newPassword }).success;
    expect(ok('abcdefg1')).toBe(true);
    expect(ok('abcdefg')).toBe(false);
    expect(ok('a1'.repeat(32))).toBe(true);
    expect(ok(`${'a1'.repeat(32)}a`)).toBe(false);
    expect(ok('12345678')).toBe(false);
    expect(ok('abcdefgh')).toBe(false);
  });

  it('이메일은 254자 이하, 형식 확인', () => {
    const ok = (newEmail: string) =>
      emailChangeSchema.safeParse({ newEmail, currentPassword: 'x' }).success;
    expect(ok('a@b.co')).toBe(true);
    expect(ok(' a@b.co ')).toBe(true);
    expect(ok('a@b')).toBe(false);
    expect(ok(`${'a'.repeat(250)}@b.co`)).toBe(false);
    expect(withdrawalSchema.safeParse({ password: '' }).success).toBe(false);
  });

  it('해석기는 필드마다 첫 오류만 둔다', async () => {
    const resolver = schemaResolver(changePasswordSchema);
    const res = await resolver({ currentPassword: '', newPassword: '' }, undefined, {
      fields: {},
      shouldUseNativeValidation: false,
    });
    expect(Object.keys(res.errors).sort()).toEqual(['currentPassword', 'newPassword']);
  });
});

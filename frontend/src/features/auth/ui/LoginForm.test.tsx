// FE-07 완료 조건: FR-02, AC-04, AC-70, AC-84, NFR-22, Q-115 (SCR-01)
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession, getSession } from '@/shared/api';
import { messages } from '@/shared/messages';
import { clearPendingVerification, getPendingVerification } from '../model/pendingVerification';
import { LoginForm } from './LoginForm';
import { LoginScreen } from './LoginScreen';

const router = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }));
let search = '';
vi.mock('next/navigation', () => ({
  useRouter: () => router,
  useSearchParams: () => new URLSearchParams(search),
}));

const member = { id: 'm1', loginId: 'jisu_lee', displayName: '지수' };
const fetchMock = vi.fn<typeof fetch>();

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return new Response(
    JSON.stringify({ type: `urn:tcalendar:error:${code}`, status, code, ...extra }),
    {
      status,
      headers: { 'Content-Type': 'application/problem+json' },
    },
  );
}
const ok = () =>
  new Response(JSON.stringify({ accessToken: 'tok', expiresIn: 900, member }), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
  });

beforeEach(() => {
  search = '';
  router.replace.mockReset();
  router.push.mockReset();
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  clearSession();
  clearPendingVerification();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

async function fill(user: ReturnType<typeof userEvent.setup>, id = 'jisu_lee', pw = 'Passw0rd1') {
  if (id) await user.type(screen.getByLabelText('로그인 식별자'), id);
  if (pw) await user.type(screen.getByLabelText('비밀번호'), pw);
}

describe('FR-02 로그인 성공', () => {
  it('EP-01 호출 뒤 세션을 저장하고 /calendar로 replace한다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(ok()));
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user, ' jisu_lee ');
    await user.click(screen.getByRole('button', { name: '로그인' }));
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/calendar'));
    expect(getSession()?.accessToken).toBe('tok');
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/v1/auth/sessions');
    expect(JSON.parse(init!.body as string)).toEqual({
      loginId: 'jisu_lee',
      password: 'Passw0rd1',
    });
  });

  it('next가 내부 경로이면 그 화면으로 간다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(ok()));
    const user = userEvent.setup();
    render(<LoginForm next="/schedules?x=1" />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/schedules?x=1'));
  });

  it.each(['https://evil.example/', '//evil.example', '/\\evil.example'])(
    'next가 외부 주소 %s이면 무시하고 /calendar로 간다',
    async (next) => {
      fetchMock.mockImplementation(() => Promise.resolve(ok()));
      const user = userEvent.setup();
      render(<LoginForm next={next} />);
      await fill(user);
      await user.click(screen.getByRole('button', { name: '로그인' }));
      await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/calendar'));
    },
  );

  it('LoginScreen은 쿼리의 next를 읽어 이동에 쓰고 외부 next는 버린다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(ok()));
    search = 'next=%2Fcategories';
    const user = userEvent.setup();
    const { unmount } = render(<LoginScreen />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/categories'));
    unmount();

    router.replace.mockReset();
    search = 'next=https%3A%2F%2Fevil.example';
    render(<LoginScreen />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/calendar'));
  });
});

describe('SCR-01 ⑧ 결과 안내(Q-107, Q-114)', () => {
  it.each([
    ['verified', messages.signupVerified],
    ['reset', messages.passwordResetDone],
    ['withdrawn', messages.withdrawalDone],
    ['required', messages.loginRequired],
  ])('?done=%s이면 안내 한 줄을 보인다', (done, text) => {
    search = `done=${done}`;
    render(<LoginScreen />);
    expect(screen.getByRole('status')).toHaveTextContent(text);
    expect(screen.getByRole('heading', { name: '로그인' })).toBeVisible();
  });

  it('쿼리가 없으면 안내가 없다', () => {
    render(<LoginScreen />);
    expect(screen.queryByRole('status')).toBeNull();
  });
});

describe('AC-70, AC-84, Q-115 인증 대기 가입', () => {
  it('403 EMAIL_VERIFICATION_REQUIRED는 세션 없이 SCR-03으로 가고 입력 이메일을 넘긴다', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        problem(403, 'EMAIL_VERIFICATION_REQUIRED', {
          loginId: 'doyun_h',
          email: 'Doyun@Example.com',
        }),
      ),
    );
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user, 'doyun_h');
    await user.click(screen.getByRole('button', { name: '로그인' }));
    await waitFor(() => expect(router.push).toHaveBeenCalledWith('/resend-verification'));
    expect(getPendingVerification()).toEqual({ loginId: 'doyun_h', email: 'Doyun@Example.com' });
    expect(getSession()).toBeNull();
    expect(router.replace).not.toHaveBeenCalled();
  });

  it('확장 필드가 없어도 입력 식별자로 이동하고 오류 문구를 보이지 않는다', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(problem(403, 'EMAIL_VERIFICATION_REQUIRED')),
    );
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user, 'doyun_h');
    await user.click(screen.getByRole('button', { name: '로그인' }));
    await waitFor(() => expect(router.push).toHaveBeenCalled());
    expect(getPendingVerification()).toEqual({ loginId: 'doyun_h', email: '' });
    expect(screen.queryByRole('alert')).toBeNull();
  });
});

describe('AC-04, NFR-22 로그인 실패', () => {
  it('INVALID_CREDENTIALS는 고정 문구를 보이고 비밀번호만 비우며 오류 안내로 포커스를 옮긴다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(401, 'INVALID_CREDENTIALS')));
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(messages.loginFailed);
    expect(screen.getByLabelText('로그인 식별자')).toHaveValue('jisu_lee');
    expect(screen.getByLabelText('비밀번호')).toHaveValue('');
    await waitFor(() => expect(alert.parentElement).toHaveFocus());
    // 실패 뒤 버튼은 다시 활성
    expect(screen.getByRole('button', { name: '로그인' })).not.toHaveAttribute('aria-disabled');
    expect(router.replace).not.toHaveBeenCalled();
  });

  it('식별자 존재 여부와 무관하게(같은 응답이면) 같은 문구와 같은 화면이다', async () => {
    const texts: string[] = [];
    const htmls: string[] = [];
    for (const id of ['exists_user', 'no_such_user']) {
      fetchMock.mockResolvedValueOnce(problem(401, 'INVALID_CREDENTIALS'));
      const user = userEvent.setup();
      const { container, unmount } = render(<LoginForm />);
      await fill(user, '', 'x');
      await user.type(screen.getByLabelText('로그인 식별자'), id);
      await user.click(screen.getByRole('button', { name: '로그인' }));
      texts.push((await screen.findByRole('alert')).textContent ?? '');
      htmls.push(container.innerHTML.replaceAll(id, 'ID'));
      unmount();
    }
    expect(texts[0]).toBe(texts[1]);
    expect(texts[0]).toContain(messages.loginFailed);
    expect(htmls[0]).toBe(htmls[1]);
  });

  it('LOGIN_LOCKED는 잠금 문구를 같은 자리에 보이고 로그인 버튼은 활성으로 둔다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(429, 'LOGIN_LOCKED')));
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(messages.loginLocked);
    expect(screen.getByLabelText('비밀번호')).toHaveValue('');
    expect(screen.getByLabelText('로그인 식별자')).toHaveValue('jisu_lee');
    expect(screen.getByRole('button', { name: '로그인' })).toBeEnabled();
  });

  it('네트워크 실패는 연결 안내를 보이고 입력 식별자를 유지한다', async () => {
    fetchMock.mockRejectedValue(new TypeError('x'));
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(messages.networkError);
    expect(screen.getByLabelText('로그인 식별자')).toHaveValue('jisu_lee');
  });
});

describe('NFR-51 필수 오류와 제출 중 상태', () => {
  it('둘 다 비우면 오류 요약과 필드 오류가 보이고 호출하지 않는다(형식 검사는 없다)', async () => {
    const user = userEvent.setup();
    render(<LoginForm />);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    expect(await screen.findByText(/입력 내용을 확인해 주세요/)).toBeVisible();
    expect(screen.getByLabelText('로그인 식별자')).toHaveAccessibleDescription(
      messages.loginIdRequired,
    );
    expect(screen.getByLabelText('비밀번호')).toHaveAccessibleDescription(messages.required);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('하나만 비우면 요약 없이 그 필드 아래에만 오류가 있다', async () => {
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user, 'ab', '');
    await user.click(screen.getByRole('button', { name: '로그인' }));
    expect(await screen.findByText(messages.required)).toBeVisible();
    expect(screen.queryByText(/입력 내용을 확인해 주세요/)).toBeNull();
    expect(screen.getByLabelText('로그인 식별자')).not.toHaveAttribute('aria-invalid');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('제출 중에는 버튼이 "로그인 중"으로 바뀌고 입력이 잠기며 중복 제출되지 않는다', async () => {
    let resolve!: (r: Response) => void;
    fetchMock.mockReturnValue(new Promise<Response>((r) => (resolve = r)));
    const user = userEvent.setup();
    render(<LoginForm />);
    await fill(user);
    await user.click(screen.getByRole('button', { name: '로그인' }));
    const button = await screen.findByRole('button', { name: '로그인 중' });
    expect(button).toHaveAttribute('aria-disabled', 'true');
    expect(screen.getByLabelText('로그인 식별자')).toHaveAttribute('readonly');
    await user.click(button);
    await user.type(screen.getByLabelText('비밀번호'), '{Enter}');
    expect(fetchMock).toHaveBeenCalledTimes(1);
    resolve(ok());
    await waitFor(() => expect(router.replace).toHaveBeenCalled());
  });
});

describe('NFR-32 비밀번호 보기/숨기기, 링크', () => {
  it('보기를 누르면 글자가 "숨기기"로 바뀌고 입력이 보인다', async () => {
    const user = userEvent.setup();
    render(<LoginForm />);
    const pw = screen.getByLabelText('비밀번호');
    expect(pw).toHaveAttribute('type', 'password');
    await user.click(screen.getByRole('button', { name: '보기' }));
    expect(pw).toHaveAttribute('type', 'text');
    await user.click(screen.getByRole('button', { name: '숨기기' }));
    expect(pw).toHaveAttribute('type', 'password');
  });

  it('비밀번호 재설정과 회원 가입 링크가 있다', () => {
    render(<LoginForm />);
    expect(screen.getByRole('link', { name: '비밀번호를 잊으셨나요?' })).toHaveAttribute(
      'href',
      '/forgot-password',
    );
    expect(screen.getByRole('link', { name: '회원 가입' })).toHaveAttribute('href', '/signup');
  });
});

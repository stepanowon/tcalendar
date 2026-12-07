// FE-08 완료 조건: AC-01, Q-69, AC-02, AC-03, NFR-51, AC-66, BR-54 (SCR-02)
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { messages } from '@/shared/messages';
import { clearPendingVerification, getPendingVerification } from '../model/pendingVerification';
import { SignupScreen } from './SignupScreen';
import { VerificationScreen } from './VerificationScreen';

const router = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }));
vi.mock('next/navigation', () => ({ useRouter: () => router }));

const fetchMock = vi.fn<typeof fetch>();

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return new Response(
    JSON.stringify({ type: `urn:tcalendar:error:${code}`, status, code, ...extra }),
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}
const accepted = (body: Record<string, unknown>) =>
  new Response(JSON.stringify(body), {
    status: 202,
    headers: { 'Content-Type': 'application/json' },
  });

beforeEach(() => {
  router.push.mockReset();
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  clearPendingVerification();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

type Values = Partial<Record<'loginId' | 'email' | 'password' | 'displayName', string>>;
const valid: Required<Values> = {
  loginId: 'doyun_h',
  email: 'Doyun@Example.com',
  password: 'Passw0rd1',
  displayName: '도윤',
};

async function fill(user: ReturnType<typeof userEvent.setup>, v: Values = {}) {
  const all = { ...valid, ...v };
  await user.type(screen.getByLabelText(/^로그인 식별자/), all.loginId);
  await user.type(screen.getByLabelText(/^이메일/), all.email);
  await user.type(screen.getByLabelText(/^비밀번호/), all.password);
  await user.type(screen.getByLabelText(/^표시 이름/), all.displayName);
}
const submit = (user: ReturnType<typeof userEvent.setup>) =>
  user.click(screen.getByRole('button', { name: '가입하기' }));

describe('AC-01, Q-69 가입 화면에는 시간대 입력이 없고 브라우저 시간대를 보낸다', () => {
  it('시간대 입력 칸이 없고 안내 글만 있다', async () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({
      timeZone: 'Asia/Seoul',
    } as Intl.ResolvedDateTimeFormatOptions);
    render(<SignupScreen />);
    expect(screen.queryByLabelText(/시간대/)).toBeNull();
    expect(screen.getAllByRole('textbox')).toHaveLength(3); // 식별자, 이메일, 표시 이름
    expect(
      await screen.findByText(/이 기기의 시간대\(Asia\/Seoul\)로 정해지며/),
    ).toBeInTheDocument();
  });

  it('요청 본문 timeZone이 브라우저 값이고 EP-10 경로로 보낸다', async () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({
      timeZone: 'America/New_York',
    } as Intl.ResolvedDateTimeFormatOptions);
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        accepted({ loginId: 'doyun_h', email: 'Doyun@Example.com', timeZone: 'America/New_York' }),
      ),
    );
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user, { loginId: ' doyun_h', email: ' Doyun@Example.com ', displayName: ' 도윤 ' });
    await submit(user);
    await waitFor(() => expect(router.push).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/v1/signups');
    expect(init!.method).toBe('POST');
    expect(JSON.parse(init!.body as string)).toEqual({
      loginId: 'doyun_h',
      email: 'Doyun@Example.com',
      password: 'Passw0rd1',
      displayName: '도윤',
      timeZone: 'America/New_York',
    });
  });

  it('시간대를 얻지 못하면 UTC 안내로 바뀌고 timeZone을 보내지 않는다', async () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockImplementation(() => {
      throw new Error('unsupported');
    });
    fetchMock.mockImplementation(() =>
      Promise.resolve(accepted({ loginId: 'doyun_h', email: 'a@b.co', timeZone: 'UTC' })),
    );
    const user = userEvent.setup();
    render(<SignupScreen />);
    expect(await screen.findByText(/시간대를 확인하지 못해 UTC로 정합니다/)).toBeInTheDocument();
    await fill(user);
    await submit(user);
    await waitFor(() => expect(router.push).toHaveBeenCalled());
    expect(JSON.parse(fetchMock.mock.calls[0]![1]!.body as string)).not.toHaveProperty('timeZone');
  });
});

describe('AC-66, BR-54 202면 이메일 사용 여부와 관계없이 같은 SCR-03으로 간다', () => {
  it.each([
    ['새 이메일', 'Doyun@Example.com'],
    ['이미 쓰는 이메일(서버 응답은 같은 모양)', 'Doyun@Example.com'],
  ])('%s: /resend-verification으로 가고 입력 이메일 그대로 보인다', async (_n, email) => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(accepted({ loginId: 'doyun_h', email, timeZone: 'Asia/Seoul' })),
    );
    const user = userEvent.setup();
    const { unmount } = render(<SignupScreen />);
    await fill(user, { email });
    await submit(user);
    await waitFor(() => expect(router.push).toHaveBeenCalledWith('/resend-verification'));
    expect(getPendingVerification()).toEqual({ loginId: 'doyun_h', email, source: 'signup' });
    unmount();

    render(<VerificationScreen />);
    expect(screen.getByRole('heading', { level: 1, name: '인증 메일을 보냈습니다' })).toBeVisible();
    expect(screen.getByText(email)).toBeInTheDocument();
    expect(screen.getByText(/다른 로그인 식별자로 다시 가입해 주세요/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '회원 가입' })).toHaveAttribute('href', '/signup');
    expect(screen.queryByText(/이미 사용 중/)).toBeNull();
  });

  it('응답에 loginId가 없으면 입력한 식별자를 쓴다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(accepted({ email: 'a@b.co' })));
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user);
    await submit(user);
    await waitFor(() => expect(router.push).toHaveBeenCalled());
    expect(getPendingVerification()?.loginId).toBe('doyun_h');
  });
});

describe('AC-03, NFR-51 입력 오류는 해당 입력 아래에 나오고 입력은 유지된다', () => {
  it('표시 이름 31자, 비밀번호 7자: 서버를 부르지 않고 각 입력 아래에 안내한다', async () => {
    const user = userEvent.setup();
    render(<SignupScreen />);
    const name = '가'.repeat(31);
    await fill(user, { displayName: name, password: 'Pass0rd' });
    await submit(user);

    const nameInput = screen.getByLabelText(/^표시 이름/);
    const pwInput = screen.getByLabelText(/^비밀번호/);
    expect(nameInput).toHaveAttribute('aria-invalid', 'true');
    expect(pwInput).toHaveAttribute('aria-invalid', 'true');
    expect(nameInput.parentElement).toHaveTextContent('표시 이름은 1~30자로 입력해 주세요.');
    expect(pwInput.parentElement).toHaveTextContent('비밀번호는 8~64자');
    expect(screen.getByRole('alert')).toHaveTextContent('입력 내용을 확인해 주세요');
    expect(nameInput).toHaveValue(name);
    expect(pwInput).toHaveValue('Pass0rd');
    expect(screen.getByLabelText(/^로그인 식별자/)).toHaveValue('doyun_h');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('30자 이름과 8자 비밀번호는 통과한다', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(accepted({ loginId: 'doyun_h', email: 'a@b.co', timeZone: 'UTC' })),
    );
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user, { displayName: '가'.repeat(30), password: 'Passw0rd' });
    expect(screen.getByText(/\(30\/30\)/)).toBeInTheDocument();
    await submit(user);
    await waitFor(() => expect(router.push).toHaveBeenCalled());
  });

  it.each([
    ['식별자 형식', { loginId: 'Ab' }, /^로그인 식별자/, '4~20자, 영문 소문자, 숫자, 밑줄(_)만'],
    ['이메일 점 없는 도메인', { email: 'a@b' }, /^이메일/, '이메일 형식을 확인해 주세요.'],
    ['이메일 254자 초과', { email: `${'a'.repeat(250)}@b.co` }, /^이메일/, '254자 이하'],
    ['숫자 없는 비밀번호', { password: 'Password' }, /^비밀번호/, '영문자와 숫자를 각각 1자 이상'],
    [
      '식별자와 같은 비밀번호',
      { loginId: 'abcd1234', password: 'abcd1234' },
      /^비밀번호/,
      '로그인 식별자와 같을 수 없습니다',
    ],
  ] as const)('%s', async (_n, v, label, text) => {
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user, v);
    await submit(user);
    expect(screen.getByLabelText(label).parentElement).toHaveTextContent(text);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('빈 폼은 필수 안내를 보이고 보내지 않는다', async () => {
    const user = userEvent.setup();
    render(<SignupScreen />);
    await submit(user);
    expect(screen.getByLabelText(/^로그인 식별자/).parentElement).toHaveTextContent(
      '로그인 식별자를 입력해 주세요.',
    );
    expect(screen.getByLabelText(/^이메일/).parentElement).toHaveTextContent(messages.required);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('서버 422 errors[]도 필드 아래에 보이고 입력은 유지된다', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        problem(422, 'VALIDATION_FAILED', {
          errors: [
            { field: 'displayName', code: 'LENGTH_OUT_OF_RANGE', params: { min: 1, max: 30 } },
            { field: 'password', code: 'PASSWORD_SAME_AS_LOGIN_ID' },
            { field: 'displayName', code: 'REQUIRED' },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user);
    await submit(user);
    expect(await screen.findByText('1~30자로 입력해 주세요.')).toBeInTheDocument();
    expect(screen.getByLabelText(/^비밀번호/).parentElement).toHaveTextContent(
      '비밀번호는 로그인 식별자와 같을 수 없습니다.',
    );
    expect(screen.getByLabelText(/^비밀번호/)).toHaveValue('Passw0rd1');
    expect(screen.getByLabelText(/^비밀번호/)).toHaveFocus(); // 화면 순서상 첫 오류
  });

  it('필드를 모르는 422는 폼 위 오류 안내로 보인다', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        problem(422, 'VALIDATION_FAILED', { errors: [{ field: 'x', code: 'REQUIRED' }] }),
      ),
    );
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user);
    await submit(user);
    expect(await screen.findByText(messages.validationSummary)).toBeInTheDocument();
  });
});

describe('AC-02 식별자 거부와 오류 상태', () => {
  it('409 LOGIN_ID_UNAVAILABLE이 식별자 입력 아래에 나오고 입력이 유지된다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(409, 'LOGIN_ID_UNAVAILABLE')));
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user);
    await submit(user);
    const id = screen.getByLabelText(/^로그인 식별자/);
    await waitFor(() => expect(id).toHaveAttribute('aria-invalid', 'true'));
    expect(id.parentElement).toHaveTextContent('사용할 수 없는 로그인 식별자입니다.');
    expect(id).toHaveValue('doyun_h');
    expect(id).toHaveFocus();
    expect(screen.getByLabelText(/^비밀번호/)).toHaveValue('Passw0rd1');
    expect(router.push).not.toHaveBeenCalled();
    expect(getPendingVerification()).toBeNull();
  });

  it('네트워크 오류는 폼 위에 안내하고 입력을 유지한다', async () => {
    fetchMock.mockRejectedValue(new TypeError('failed'));
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user);
    await submit(user);
    expect(await screen.findByText(messages.signupNetworkError)).toBeInTheDocument();
    expect(screen.getByLabelText(/^표시 이름/)).toHaveValue('도윤');
    expect(screen.getByRole('button', { name: '가입하기' })).toBeEnabled();
  });

  it('그 밖의 오류(429)는 고정 문구로 안내한다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(429, 'RATE_LIMITED')));
    const user = userEvent.setup();
    render(<SignupScreen />);
    await fill(user);
    await submit(user);
    expect(await screen.findByText(messages.rateLimited)).toBeInTheDocument();
  });

  it('로그인 링크와 비밀번호 보기 전환', async () => {
    const user = userEvent.setup();
    render(<SignupScreen />);
    expect(screen.getByRole('link', { name: '로그인' })).toHaveAttribute('href', '/login');
    const pw = screen.getByLabelText(/^비밀번호/);
    expect(pw).toHaveAttribute('type', 'password');
    await user.click(screen.getByRole('button', { name: '보기' }));
    expect(pw).toHaveAttribute('type', 'text');
  });
});

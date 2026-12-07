// FE-08 SCR-03: AC-66, AC-68, AC-70, AC-84, AC-85, Q-115, Q-162
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { messages } from '@/shared/messages';
import {
  clearPendingVerification,
  getPendingVerification,
  setPendingVerification,
} from '../model/pendingVerification';
import { VerificationScreen } from './VerificationScreen';

const fetchMock = vi.fn<typeof fetch>();

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return new Response(
    JSON.stringify({ type: `urn:tcalendar:error:${code}`, status, code, ...extra }),
    { status, headers: { 'Content-Type': 'application/problem+json', 'Retry-After': '1800' } },
  );
}
const accepted = (email: string) =>
  new Response(JSON.stringify({ email }), {
    status: 202,
    headers: { 'Content-Type': 'application/json' },
  });

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  clearPendingVerification();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const resendButton = () => screen.getByRole('button', { name: '인증 메일 다시 보내기' });
const typePassword = (user: ReturnType<typeof userEvent.setup>, pw = 'Passw0rd1') =>
  user.type(screen.getByLabelText('비밀번호'), pw);

describe('AC-70, AC-84, Q-115 FE-07이 넘긴 입력 이메일이 그대로 보인다', () => {
  it('로그인 시도에서 온 경우: 제목 "이메일 인증이 필요합니다", 대소문자 그대로, 식별자는 채워지고 수정 불가', () => {
    setPendingVerification({ loginId: 'doyun_h', email: 'Doyun@Example.com' });
    render(<VerificationScreen />);
    expect(
      screen.getByRole('heading', { level: 1, name: '이메일 인증이 필요합니다' }),
    ).toBeVisible();
    expect(screen.getByText('Doyun@Example.com')).toBeInTheDocument();
    expect(screen.getByText(/24시간 안에/)).toBeInTheDocument();
    expect(screen.getByText(/가입 후 7일이 지나면 다시 쓸 수 있습니다/)).toBeInTheDocument();
    const id = screen.getByLabelText('로그인 식별자');
    expect(id).toHaveValue('doyun_h');
    expect(id).toHaveAttribute('readonly');
    expect(screen.getByRole('link', { name: '로그인으로 돌아가기' })).toHaveAttribute(
      'href',
      '/login',
    );
  });

  it('상태가 없으면(새로고침) 이메일과 안내 줄 없이 식별자 입력부터 보인다', () => {
    render(<VerificationScreen />);
    expect(
      screen.getByRole('heading', { level: 1, name: '이메일 인증이 필요합니다' }),
    ).toBeVisible();
    expect(screen.queryByText(/입력하신 이메일/)).toBeNull();
    expect(screen.queryByRole('link', { name: '회원 가입' })).toBeNull();
    const id = screen.getByLabelText('로그인 식별자');
    expect(id).not.toHaveAttribute('readonly');
    expect(id).toHaveValue('');
  });
});

describe('AC-68, AC-85 인증 메일 다시 보내기(EP-11)', () => {
  it('성공: 명세 경로로 식별자·비밀번호만 보내고 결과 안내를 보이며 이메일이 나타난다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(accepted('Doyun@Example.com')));
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await user.type(screen.getByLabelText('로그인 식별자'), 'doyun_h');
    await typePassword(user);
    await user.click(resendButton());

    expect(await screen.findByText(messages.verificationMailResent)).toBeInTheDocument();
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/v1/signups/verification-emails');
    expect(init!.method).toBe('POST');
    expect(JSON.parse(init!.body as string)).toEqual({ loginId: 'doyun_h', password: 'Passw0rd1' });
    // SCR-04에서 온 경우: 성공하면 ②에 입력한 이메일이 나타난다
    expect(screen.getByText('Doyun@Example.com')).toBeInTheDocument();
    expect(getPendingVerification()?.email).toBe('Doyun@Example.com');
  });

  it('가입 직후 화면에서 다시 보내도 제목과 source를 유지한다', async () => {
    setPendingVerification({ loginId: 'doyun_h', email: 'old@x.co', source: 'signup' });
    fetchMock.mockImplementation(() => Promise.resolve(accepted('old@x.co')));
    const user = userEvent.setup();
    render(<VerificationScreen />);
    expect(screen.getByRole('heading', { level: 1, name: '인증 메일을 보냈습니다' })).toBeVisible();
    await typePassword(user);
    await user.click(resendButton());
    await screen.findByText(messages.verificationMailResent);
    expect(getPendingVerification()?.source).toBe('signup');
  });

  it('식별자·비밀번호가 비면 보내지 않고 필수 안내를 보인다', async () => {
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await user.click(resendButton());
    expect(screen.getByLabelText('로그인 식별자').parentElement).toHaveTextContent(
      '로그인 식별자를 입력해 주세요.',
    );
    expect(screen.getByLabelText('비밀번호').parentElement).toHaveTextContent(messages.required);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('401 INVALID_CREDENTIALS: 로그인 실패 문구를 비밀번호 아래에 보이고 입력을 유지한다', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(401, 'INVALID_CREDENTIALS')));
    setPendingVerification({ loginId: 'doyun_h', email: 'a@b.co' });
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await typePassword(user, 'wrong-pw1');
    await user.click(resendButton());
    const pw = screen.getByLabelText('비밀번호');
    await waitFor(() => expect(pw).toHaveAttribute('aria-invalid', 'true'));
    expect(pw.parentElement).toHaveTextContent(messages.loginFailed);
    expect(pw).toHaveValue('wrong-pw1');
    expect(screen.getByLabelText('로그인 식별자')).toHaveValue('doyun_h');
    expect(screen.queryByText(messages.verificationMailResent)).toBeNull();
  });

  it('409 ALREADY_VERIFIED: "이미 인증된 계정입니다. 로그인해 주세요."와 로그인 링크', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(409, 'ALREADY_VERIFIED')));
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await user.type(screen.getByLabelText('로그인 식별자'), 'doyun_h');
    await typePassword(user);
    await user.click(resendButton());
    expect(await screen.findByText('이미 인증된 계정입니다. 로그인해 주세요.')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: '로그인' })[0]).toHaveAttribute('href', '/login');
  });

  it('429 EMAIL_REQUEST_LIMITED: "잠시 뒤 다시 시도해 주세요."(남은 시간은 보이지 않는다)', async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(problem(429, 'EMAIL_REQUEST_LIMITED', { retryAfterSeconds: 1800 })),
    );
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await user.type(screen.getByLabelText('로그인 식별자'), 'doyun_h');
    await typePassword(user);
    await user.click(resendButton());
    const alert = await screen.findByText('잠시 뒤 다시 시도해 주세요.');
    expect(alert).toBeInTheDocument();
    expect(screen.queryByText(/30분|1800/)).toBeNull();
    expect(screen.queryByText(messages.verificationMailResent)).toBeNull();
  });

  it('429 LOGIN_LOCKED: 로그인 잠금 문구', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(problem(429, 'LOGIN_LOCKED')));
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await user.type(screen.getByLabelText('로그인 식별자'), 'doyun_h');
    await typePassword(user);
    await user.click(resendButton());
    expect(await screen.findByText(messages.loginLocked)).toBeInTheDocument();
  });

  it('네트워크 오류는 일반 안내', async () => {
    fetchMock.mockRejectedValue(new TypeError('failed'));
    const user = userEvent.setup();
    render(<VerificationScreen />);
    await user.type(screen.getByLabelText('로그인 식별자'), 'doyun_h');
    await typePassword(user);
    await user.click(resendButton());
    expect(await screen.findByText(messages.networkError)).toBeInTheDocument();
    expect(resendButton()).toBeEnabled();
  });
});

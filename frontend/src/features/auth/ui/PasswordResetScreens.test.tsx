// FE-10 완료 조건: AC-74, BR-52 (SCR-05) · AC-75, BR-53 (SCR-06 상태 B) · AC-77, Q-107 · Q-207, NFR-28 · 계약 경로 EP-14~EP-16
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { messages } from '@/shared/messages';
import { ForgotPasswordScreen, PASSWORD_RESET_RETRY_HINT } from './ForgotPasswordScreen';
import { RESET_LINK_NOTE, ResetPasswordScreen } from './ResetPasswordScreen';
import { takeLinkTokenFromHash } from '../model/resetLinkToken';
import { newPasswordSchema, passwordResetRequestSchema } from '../model/passwordResetSchema';

const router = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }));
vi.mock('next/navigation', () => ({ useRouter: () => router }));

// 경로는 계약 파일에서 읽는다(x-ep로 EP를 찾는다)
const contract = readFileSync(
  resolve(__dirname, '../../../../../contract/openapi/openapi.yaml'),
  'utf8',
);
function contractPath(ep: string): string {
  const lines = contract.split(/\r?\n/);
  const at = lines.findIndex((l) => l.trim() === `x-ep: ${ep}`);
  for (let i = at; i >= 0; i--) {
    const m = /^ {2}(\/\S+):\s*$/.exec(lines[i] ?? '');
    if (m?.[1]) return m[1];
  }
  throw new Error(`계약에 ${ep}가 없다`);
}
const EP14 = `/api/v1${contractPath('EP-14')}`;
const EP15 = `/api/v1${contractPath('EP-15')}`;
const EP16 = `/api/v1${contractPath('EP-16')}`;

const fetchMock = vi.fn<typeof fetch>();
const problem = (status: number, code: string, extra: Record<string, unknown> = {}) =>
  new Response(JSON.stringify({ type: `urn:tcalendar:error:${code}`, status, code, ...extra }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  });
const noContent = () => new Response(null, { status: 204 });
const accepted = () => new Response(null, { status: 202 });

const callsTo = (url: string) => fetchMock.mock.calls.filter(([u]) => u === url);
const bodyOf = (call: Parameters<typeof fetch>) =>
  JSON.parse((call[1] as { body: string }).body) as Record<string, unknown>;

beforeEach(() => {
  router.replace.mockReset();
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  window.history.replaceState(null, '', '/');
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('계약 경로 (EP-14, EP-15, EP-16)', () => {
  it('계약 파일이 정한 경로다', () => {
    expect(EP14).toBe('/api/v1/password-resets');
    expect(EP15).toBe('/api/v1/password-resets/token-checks');
    expect(EP16).toBe('/api/v1/password-resets/completions');
  });
});

describe('SCR-05 AC-74, BR-52 어떤 입력이든 같은 안내', () => {
  const notice = `${messages.passwordResetRequested} ${PASSWORD_RESET_RETRY_HINT}`;
  const send = async (user: ReturnType<typeof userEvent.setup>, value: string) => {
    await user.type(screen.getByLabelText(/^로그인 식별자 또는 이메일/), value);
    await user.click(screen.getByRole('button', { name: '재설정 링크 보내기' }));
  };

  it.each([
    ['존재하는 식별자', 'doyun_h', () => accepted()],
    ['대소문자 섞인 이메일', 'Doyun@Example.com', () => accepted()],
    ['없는 계정', 'nobody_x', () => accepted()],
    ['요청 제한 429', 'doyun_h', () => problem(429, 'RATE_LIMITED')],
    ['메일 요청 제한 429', 'doyun_h', () => problem(429, 'EMAIL_REQUEST_LIMITED')],
    ['검증 422', 'a@b', () => problem(422, 'VALIDATION_FAILED', { errors: [] })],
    ['서버 오류 500', 'doyun_h', () => problem(500, 'INTERNAL_ERROR')],
  ])('%s: 같은 문구와 모양, 입력은 비워지고 되풀이하지 않는다', async (_n, value, respond) => {
    fetchMock.mockResolvedValue(respond());
    const user = userEvent.setup();
    render(<ForgotPasswordScreen />);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    await send(user, value);
    const box = await screen.findByRole('status');
    expect(box).toHaveTextContent(notice);
    expect(box).toHaveAttribute('data-kind', 'info');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(box).not.toHaveTextContent(value);
    expect(screen.getByLabelText(/^로그인 식별자 또는 이메일/)).toHaveValue('');
    expect(callsTo(EP14)).toHaveLength(1);
    expect(bodyOf(callsTo(EP14)[0]!)).toEqual({ loginIdOrEmail: value });
  });

  it('빈 값만 "입력해 주세요."이고 요청하지 않는다', async () => {
    const user = userEvent.setup();
    render(<ForgotPasswordScreen />);
    await user.click(screen.getByRole('button', { name: '재설정 링크 보내기' }));
    expect(await screen.findByText(messages.required)).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('네트워크 실패만 다른 안내이고 입력은 유지된다', async () => {
    fetchMock.mockRejectedValue(new TypeError('failed'));
    const user = userEvent.setup();
    render(<ForgotPasswordScreen />);
    await send(user, 'doyun_h');
    expect(await screen.findByRole('alert')).toHaveTextContent(messages.passwordResetNetworkError);
    expect(screen.getByLabelText(/^로그인 식별자 또는 이메일/)).toHaveValue('doyun_h');
  });

  it('보내는 중에는 버튼이 눌러도 다시 요청하지 않고, 로그인으로 돌아가는 링크가 있다', async () => {
    let resolveFetch: (r: Response) => void = () => {};
    fetchMock.mockReturnValue(new Promise((r) => (resolveFetch = r)));
    const user = userEvent.setup();
    render(<ForgotPasswordScreen />);
    await send(user, 'doyun_h');
    await user.click(screen.getByRole('button', { name: /보내는 중/ }));
    expect(callsTo(EP14)).toHaveLength(1);
    resolveFetch(accepted());
    await screen.findByRole('status');
    expect(screen.getByRole('link', { name: '로그인으로 돌아가기' })).toHaveAttribute(
      'href',
      '/login',
    );
  });
});

describe('SCR-06 링크 읽기와 확인 (Q-207, NFR-28, AC-75)', () => {
  it('해시의 값을 읽어 주소에서 지우고 EP-15로 확인한다(저장소에 남기지 않는다)', async () => {
    window.history.replaceState(null, '', '/reset-password?x=1#tok%2Fabc');
    fetchMock.mockResolvedValue(noContent());
    render(<ResetPasswordScreen />);
    await screen.findByLabelText(/^새 비밀번호/);
    expect(window.location.hash).toBe('');
    expect(window.location.pathname + window.location.search).toBe('/reset-password?x=1');
    expect(bodyOf(callsTo(EP15)[0]!)).toEqual({ token: 'tok/abc' });
  });

  it('잘못된 퍼센트 인코딩은 원문 그대로 쓴다', () => {
    window.history.replaceState(null, '', '/reset-password#a%E0%A4%A');
    expect(takeLinkTokenFromHash()).toBe('a%E0%A4%A');
    expect(window.location.hash).toBe('');
    expect(takeLinkTokenFromHash()).toBe('');
  });

  it('확인 중에는 불러오는 중이다', () => {
    window.history.replaceState(null, '', '/reset-password#tok');
    fetchMock.mockReturnValue(new Promise(() => {}));
    render(<ResetPasswordScreen />);
    expect(screen.getByRole('status')).toHaveAttribute('aria-busy', 'true');
  });

  it.each([
    ['LINK_INVALID 400', '#tok'],
    ['링크 값 없음(요청하지 않는다)', ''],
  ])('%s: 상태 B와 다시 요청 수단을 보인다', async (_n, hash) => {
    window.history.replaceState(null, '', `/reset-password${hash}`);
    fetchMock.mockResolvedValue(problem(400, 'LINK_INVALID'));
    render(<ResetPasswordScreen />);
    const box = await screen.findByRole('alert');
    expect(box).toHaveTextContent(messages.linkInvalid);
    expect(box).toHaveTextContent(RESET_LINK_NOTE);
    expect(screen.getByRole('link', { name: '재설정 다시 요청' })).toHaveAttribute(
      'href',
      '/forgot-password',
    );
    expect(screen.queryByLabelText(/^새 비밀번호/)).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(hash ? 1 : 0);
  });

  it('링크 문제가 아닌 확인 실패(429)는 상태 B가 아니라 다시 시도 수단을 보인다', async () => {
    window.history.replaceState(null, '', '/reset-password#tok');
    fetchMock
      .mockResolvedValueOnce(problem(429, 'RATE_LIMITED'))
      .mockResolvedValueOnce(noContent());
    const user = userEvent.setup();
    render(<ResetPasswordScreen />);
    expect(await screen.findByRole('alert')).toHaveTextContent(messages.rateLimited);
    expect(screen.queryByRole('link', { name: '재설정 다시 요청' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: messages.retry }));
    expect(await screen.findByLabelText(/^새 비밀번호/)).toBeInTheDocument();
    expect(bodyOf(callsTo(EP15)[1]!)).toEqual({ token: 'tok' });
  });
});

describe('SCR-06 제출 (AC-77, Q-107, BR-53)', () => {
  async function open() {
    window.history.replaceState(null, '', '/reset-password#tok');
    fetchMock.mockResolvedValueOnce(noContent());
    const user = userEvent.setup();
    render(<ResetPasswordScreen />);
    const input = await screen.findByLabelText(/^새 비밀번호/);
    return { user, input };
  }
  const change = (user: ReturnType<typeof userEvent.setup>) =>
    user.click(screen.getByRole('button', { name: '비밀번호 변경' }));

  it('성공하면 EP-16으로 보내고 /login?done=reset으로 이동한다(자동 로그인 없음)', async () => {
    const { user, input } = await open();
    fetchMock.mockResolvedValueOnce(noContent());
    await user.type(input, 'NewPassw0rd');
    await change(user);
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/login?done=reset'));
    expect(bodyOf(callsTo(EP16)[0]!)).toEqual({ token: 'tok', newPassword: 'NewPassw0rd' });
  });

  it('정책 위반 서버 422는 입력 아래에 안내하고 입력을 유지하며 상태 A에 머문다', async () => {
    const { user, input } = await open();
    fetchMock.mockResolvedValueOnce(
      problem(422, 'VALIDATION_FAILED', {
        errors: [{ field: 'newPassword', code: 'PASSWORD_SAME_AS_LOGIN_ID' }],
      }),
    );
    await user.type(input, 'doyun_h1');
    await change(user);
    const alerts = await screen.findAllByText('비밀번호는 로그인 식별자와 같을 수 없습니다.');
    expect(alerts.length).toBeGreaterThan(0);
    expect(input).toHaveValue('doyun_h1');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(router.replace).not.toHaveBeenCalled();
    expect(screen.queryByRole('link', { name: '재설정 다시 요청' })).not.toBeInTheDocument();
    // 링크는 계속 쓸 수 있다: 고쳐서 다시 제출하면 같은 링크 값을 쓴다
    fetchMock.mockResolvedValueOnce(noContent());
    await user.clear(input);
    await user.type(input, 'NewPassw0rd');
    await change(user);
    await waitFor(() => expect(router.replace).toHaveBeenCalled());
    expect(bodyOf(callsTo(EP16)[1]!).token).toBe('tok');
  });

  it('필드 목록이 비어 있는 422는 폼 오류로 보인다', async () => {
    const { user, input } = await open();
    fetchMock.mockResolvedValueOnce(problem(422, 'VALIDATION_FAILED', { errors: [] }));
    await user.type(input, 'NewPassw0rd');
    await change(user);
    expect(await screen.findByRole('alert')).toHaveTextContent(messages.validationSummary);
    expect(input).toHaveValue('NewPassw0rd');
  });

  it('제출 시점에 링크가 쓸 수 없으면 상태 B로 바뀐다(제출 시점 판정이 최종)', async () => {
    const { user, input } = await open();
    fetchMock.mockResolvedValueOnce(problem(400, 'LINK_INVALID'));
    await user.type(input, 'NewPassw0rd');
    await change(user);
    expect(await screen.findByRole('link', { name: '재설정 다시 요청' })).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent(messages.linkInvalid);
  });

  it('429는 폼 오류 "잠시 뒤 다시 시도해 주세요."이고 입력과 상태 A를 유지한다', async () => {
    const { user, input } = await open();
    fetchMock.mockResolvedValueOnce(problem(429, 'RATE_LIMITED'));
    await user.type(input, 'NewPassw0rd');
    await change(user);
    expect(await screen.findByRole('alert')).toHaveTextContent(messages.rateLimited);
    expect(input).toHaveValue('NewPassw0rd');
    expect(router.replace).not.toHaveBeenCalled();
  });

  it('형식 위반(짧음)은 요청 없이 입력 아래에 규칙을 안내한다', async () => {
    const { user, input } = await open();
    await user.type(input, 'short1');
    await change(user);
    expect(await screen.findAllByText(/8~64자, 영문자와 숫자를 각각 1자 이상/)).not.toHaveLength(0);
    expect(callsTo(EP16)).toHaveLength(0);
    expect(input).toHaveValue('short1');
  });

  it('보기/숨기기가 입력 형식을 바꾼다', async () => {
    const { user, input } = await open();
    expect(input).toHaveAttribute('type', 'password');
    await user.click(screen.getByRole('button', { name: '보기' }));
    expect(input).toHaveAttribute('type', 'text');
    await user.click(screen.getByRole('button', { name: '숨기기' }));
    expect(input).toHaveAttribute('type', 'password');
  });
});

describe('입력 규칙', () => {
  it('재설정 요청은 빈 값만 거른다', () => {
    expect(passwordResetRequestSchema.safeParse({ loginIdOrEmail: '  ' }).success).toBe(false);
    expect(passwordResetRequestSchema.safeParse({ loginIdOrEmail: 'x@@' }).success).toBe(true);
  });
  it.each([
    ['Passw0rd', true],
    ['short1A', false],
    ['onlyletters', false],
    ['12345678', false],
    [`${'a1'.repeat(32)}`, true],
    [`${'a1'.repeat(32)}x`, false],
  ])('새 비밀번호 %s → %s', (v, ok) => {
    expect(newPasswordSchema.safeParse({ newPassword: v }).success).toBe(ok);
  });
});

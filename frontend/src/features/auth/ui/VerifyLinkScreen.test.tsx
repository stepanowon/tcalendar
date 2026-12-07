// FE-09 완료 조건: Q-207, NFR-28 (주소에서 # 값 제거) · AC-67, Q-163 (만료 링크) · SCR-04 · Q-114 · AC-71 · 계약 경로 EP-12, EP-13
import { act, cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { StrictMode } from 'react';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SessionProvider, clearSession, setSession } from '@/shared/api';
import { messages } from '@/shared/messages';
import {
  EMAIL_CHANGED_MESSAGE,
  VERIFY_CHECKING_LABEL,
  VERIFY_LINK_NOTE,
  VerifyLinkScreen,
} from './VerifyLinkScreen';
import { loginNotice } from '../model/loginNotice';

const router = vi.hoisted(() => ({ replace: vi.fn(), push: vi.fn() }));
vi.mock('next/navigation', () => ({ useRouter: () => router }));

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
const EP12 = `/api/v1${contractPath('EP-12')}`;
const EP13 = `/api/v1${contractPath('EP-13')}`;

const fetchMock = vi.fn<typeof fetch>();
const problem = (status: number, code: string) =>
  new Response(JSON.stringify({ type: `urn:tcalendar:error:${code}`, status, code }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  });
const noContent = () => new Response(null, { status: 204 });
const bodyOf = (call: Parameters<typeof fetch>) =>
  JSON.parse((call[1] as { body: string }).body) as Record<string, unknown>;

const renderScreen = (kind: 'signup' | 'email-change', strict = false) => {
  const tree = (
    <SessionProvider>
      <VerifyLinkScreen kind={kind} />
    </SessionProvider>
  );
  return render(strict ? <StrictMode>{tree}</StrictMode> : tree);
};

beforeEach(() => {
  router.replace.mockReset();
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  window.history.replaceState(null, '', '/');
});
afterEach(() => {
  cleanup();
  clearSession();
  vi.unstubAllGlobals();
});

describe('계약 경로 (EP-12, EP-13)', () => {
  it('계약 파일이 정한 경로다', () => {
    expect(EP12).toBe('/api/v1/signups/verifications');
    expect(EP13).toBe('/api/v1/email-changes/verifications');
  });
});

describe('Q-207, NFR-28 링크 값은 주소에서 지워지고 본문으로만 간다', () => {
  it('가입 인증: # 뒤 값이 주소에서 사라지고 EP-12 본문 {token}으로 한 번만 간다(StrictMode)', async () => {
    window.history.replaceState(null, '', '/verify-email?x=1#abc%2Bdef');
    fetchMock.mockImplementation(() => Promise.resolve(noContent()));
    renderScreen('signup', true);
    await waitFor(() => expect(router.replace).toHaveBeenCalled());
    expect(window.location.hash).toBe('');
    expect(window.location.pathname + window.location.search).toBe('/verify-email?x=1');
    const calls = fetchMock.mock.calls.filter(([u]) => u === EP12);
    expect(calls).toHaveLength(1);
    expect(bodyOf(calls[0]!)).toEqual({ token: 'abc+def' });
    expect(calls[0]![1]?.method).toBe('POST');
  });

  it('이메일 변경: EP-13으로 가고 결과가 보인다', async () => {
    window.history.replaceState(null, '', '/verify-email-change#tok123');
    fetchMock.mockImplementation(() => Promise.resolve(noContent()));
    renderScreen('email-change', true);
    expect(await screen.findByText(EMAIL_CHANGED_MESSAGE)).toBeVisible();
    expect(window.location.hash).toBe('');
    const calls = fetchMock.mock.calls.filter(([u]) => u === EP13);
    expect(calls).toHaveLength(1);
    expect(bodyOf(calls[0]!)).toEqual({ token: 'tok123' });
    expect(fetchMock.mock.calls.some(([u]) => u === EP12)).toBe(false);
  });

  it('링크 값은 화면 어디에도 나오지 않는다', async () => {
    window.history.replaceState(null, '', '/verify-email#secret-value');
    fetchMock.mockImplementation(() => Promise.resolve(problem(400, 'LINK_INVALID')));
    const { container } = renderScreen('signup');
    await screen.findByText(new RegExp(messages.linkInvalid));
    expect(container.textContent).not.toContain('secret-value');
    expect(window.location.href).not.toContain('secret-value');
  });
});

describe('Q-114 가입 인증 성공', () => {
  it('확인 중에는 상태 C 문구, 성공하면 로그인 화면으로 완료 안내와 함께 보낸다', async () => {
    window.history.replaceState(null, '', '/verify-email#tok');
    let resolveFetch: (r: Response) => void = () => {};
    fetchMock.mockReturnValue(new Promise((r) => (resolveFetch = r)));
    renderScreen('signup');
    expect(screen.getByText(VERIFY_CHECKING_LABEL)).toBeInTheDocument();
    act(() => {
      resolveFetch(noContent());
    });
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/login?done=verified'));
    expect(loginNotice('verified')).toBe(messages.signupVerified);
  });
});

describe('AC-67, Q-163 만료 링크는 상태 B', () => {
  it('가입 인증 LINK_INVALID: "유효하지 않은 링크"와 인증 메일 다시 받기 수단', async () => {
    window.history.replaceState(null, '', '/verify-email#expired');
    fetchMock.mockImplementation(() => Promise.resolve(problem(400, 'LINK_INVALID')));
    renderScreen('signup');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(messages.linkInvalid);
    expect(alert).toHaveTextContent(VERIFY_LINK_NOTE);
    expect(screen.getByRole('link', { name: '인증 메일 다시 받기' })).toHaveAttribute(
      'href',
      '/resend-verification',
    );
    expect(router.replace).not.toHaveBeenCalled();
    expect(window.location.hash).toBe('');
  });

  it('링크 값이 없으면 서버를 부르지 않고 상태 B', async () => {
    renderScreen('signup');
    expect(await screen.findByText(new RegExp(messages.linkInvalid))).toBeVisible();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.getByRole('link', { name: '인증 메일 다시 받기' })).toBeVisible();
  });

  it('이메일 변경 실패(AC-71 포함): 로그인 전이면 로그인으로, 로그인 상태면 SCR-17로 다시 요청', async () => {
    window.history.replaceState(null, '', '/verify-email-change#x');
    fetchMock.mockImplementation(() => Promise.resolve(problem(400, 'LINK_INVALID')));
    renderScreen('email-change');
    const link = await screen.findByRole('link', { name: '회원 정보에서 다시 요청' });
    expect(link).toHaveAttribute('href', '/login');
    cleanup();

    setSession({
      accessToken: 't',
      member: {
        id: 'm',
        loginId: 'doyun_h',
        email: 'a@example.com',
        displayName: 'd',
        timeZone: 'Asia/Seoul',
      },
    });
    window.history.replaceState(null, '', '/verify-email-change#y');
    renderScreen('email-change');
    expect(await screen.findByRole('link', { name: '회원 정보에서 다시 요청' })).toHaveAttribute(
      'href',
      '/account/security',
    );
  });
});

describe("이메일 변경 성공 상태 A'", () => {
  it('로그인 전이면 로그인 링크', async () => {
    window.history.replaceState(null, '', '/verify-email-change#x');
    fetchMock.mockImplementation(() => Promise.resolve(noContent()));
    renderScreen('email-change');
    expect(await screen.findByRole('link', { name: '로그인' })).toHaveAttribute('href', '/login');
  });

  it('로그인 상태이면 회원 정보(SCR-16)로', async () => {
    setSession({
      accessToken: 't',
      member: {
        id: 'm',
        loginId: 'doyun_h',
        email: 'a@example.com',
        displayName: 'd',
        timeZone: 'Asia/Seoul',
      },
    });
    window.history.replaceState(null, '', '/verify-email-change#x');
    fetchMock.mockImplementation(() => Promise.resolve(noContent()));
    renderScreen('email-change');
    expect(await screen.findByRole('link', { name: '회원 정보로' })).toHaveAttribute(
      'href',
      '/account',
    );
  });
});

describe('링크 문제가 아닌 실패', () => {
  it('요청 제한 같은 오류는 오류 안내와 다시 시도로 같은 링크를 다시 확인한다', async () => {
    window.history.replaceState(null, '', '/verify-email-change#keep');
    fetchMock.mockResolvedValueOnce(problem(429, 'RATE_LIMITED'));
    renderScreen('email-change');
    const retry = await screen.findByRole('button', { name: messages.retry });
    expect(screen.queryByText(new RegExp(messages.linkInvalid))).toBeNull();
    fetchMock.mockResolvedValueOnce(noContent());
    await userEvent.setup().click(retry);
    expect(await screen.findByText(EMAIL_CHANGED_MESSAGE)).toBeVisible();
    const calls = fetchMock.mock.calls.filter(([u]) => u === EP13);
    expect(calls).toHaveLength(2);
    expect(bodyOf(calls[1]!)).toEqual({ token: 'keep' });
  });
});

describe('SCR-04 반응형 배치', () => {
  it('제목(h1)과 본문이 한 열로 쌓이고 행동 링크가 하나다', async () => {
    window.history.replaceState(null, '', '/verify-email#x');
    fetchMock.mockImplementation(() => Promise.resolve(problem(400, 'LINK_INVALID')));
    const { container } = renderScreen('signup');
    await screen.findByRole('alert');
    expect(screen.getByRole('heading', { level: 1, name: '이메일 인증' })).toBeVisible();
    expect(container.firstElementChild).toHaveClass('flex-col');
    expect(screen.getAllByRole('link')).toHaveLength(1);
  });
});

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { vi } from 'vitest';
import { SessionProvider, setSession, type Session } from '@/shared/api';
import type { Member } from './api/memberApi';
import { MemberFrame } from './ui/MemberFrame';

export const member = (over: Partial<Member> = {}): Member => ({
  id: '0190f3a0-0000-7000-8000-000000000001',
  loginId: 'jisu_lee',
  email: 'jisu@example.com',
  displayName: '이지수',
  timeZone: 'Asia/Seoul',
  ...over,
});

export const jsonResponse = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

export const problem = (status: number, code: string, errors?: unknown[]) =>
  new Response(JSON.stringify({ status, code, ...(errors ? { errors } : {}) }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  });

export type Call = { method: string; path: string; body: unknown };

/** fetch를 가로채 요청 기록을 남기고 핸들러가 준 응답을 돌려준다. 경로는 `/api/v1` 뒤부터다 */
export function mockApi(handler: (call: Call) => Response | Promise<Response>) {
  const calls: Call[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init: RequestInit) => {
      const call: Call = {
        method: init.method ?? 'GET',
        path: url.replace('/api/v1', ''),
        body: typeof init.body === 'string' ? (JSON.parse(init.body) as unknown) : undefined,
      };
      calls.push(call);
      return handler(call);
    }),
  );
  return calls;
}

export function loginAs(m: Member): Session {
  const s: Session = { accessToken: 'tok', member: m };
  setSession(s);
  return s;
}

/** 로그인 후 틀(토스트·안내 띠·사용자 메뉴)과 Provider를 갖춰 그린다 */
export function renderInFrame(ui: ReactElement, name = '이지수') {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <SessionProvider>
        <MemberFrame memberName={name}>{ui}</MemberFrame>
      </SessionProvider>
    </QueryClientProvider>,
  );
}

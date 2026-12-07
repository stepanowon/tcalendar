import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { vi } from 'vitest';
import { ToastList, ToastProvider } from '@/shared/ui';
import type { ReceivedShareRequest, SentShareRequest } from './api/sharingApi';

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

/** fetch를 가로채 요청 기록을 남기고, 핸들러가 준 응답을 돌려준다. 경로는 `/api/v1` 뒤부터다 */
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

export function sentRequest(over: Partial<SentShareRequest> = {}): SentShareRequest {
  return {
    id: 'r1',
    sharer: { displayName: '한도윤', loginId: null, withdrawn: false },
    message: '디자인 마감 일정을 맞추려고 합니다',
    status: 'PENDING',
    requestedAt: '2027-03-10T09:00:00-05:00',
    expiresAt: '2027-03-17T10:00:00-04:00',
    ...over,
  };
}

export function sentPage(items: SentShareRequest[], nextCursor: string | null = null) {
  return {
    items,
    nextCursor,
    meta: { timeZone: 'America/New_York', asOf: '2027-03-10T09:00:00-05:00' },
  };
}

export const catRef = (name: string) => ({ id: `c-${name}`, name, initial: name.slice(0, 1) });

export function receivedRequest(over: Partial<ReceivedShareRequest> = {}): ReceivedShareRequest {
  return {
    id: 'q1',
    requester: { displayName: '이지수', loginId: 'jisu_lee', withdrawn: false },
    message: '1월 출장 일정에 맞춰 화상 회의를 잡으려고 합니다',
    requestedAt: '2027-01-06T10:15:00+09:00',
    expiresAt: '2027-01-13T10:15:00+09:00',
    expiresSoon: false,
    currentScope: [],
    ...over,
  };
}

export function receivedPage(items: ReceivedShareRequest[], nextCursor: string | null = null) {
  return {
    items,
    nextCursor,
    meta: { timeZone: 'Asia/Seoul', asOf: '2027-01-06T10:20:00+09:00' },
  };
}

/** 내 카테고리 응답 항목(EP-30). 첫 이름이 '기본'이다 */
export function categoryList(...names: string[]) {
  return {
    items: names.map((name, i) => ({
      id: `c-${name}`,
      name,
      initial: name.slice(0, 1),
      isDefault: i === 0,
      scheduleCount: 0,
    })),
  };
}

/** 실제 앱에서는 (member) 레이아웃이 ToastProvider와 토스트 슬롯을 제공한다 */
export function renderWithQuery(ui: ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        {ui}
        <ToastList />
      </ToastProvider>
    </QueryClientProvider>,
  );
}

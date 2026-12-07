import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { vi } from 'vitest';
import { ToastList, ToastProvider } from '@/shared/ui';
import type { Category } from './api/categoryApi';

export const cat = (id: string, name: string, scheduleCount = 0, isDefault = false): Category => ({
  id,
  name,
  initial: Array.from(name)[0] ?? '',
  isDefault,
  scheduleCount,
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

/** fetch를 가로채 요청 기록을 남기고, 핸들러가 준 응답을 돌려준다. */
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

export function renderWithQuery(ui: ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  // 실제 앱에서는 (member) 레이아웃이 ToastProvider와 토스트 슬롯을 제공한다
  return render(
    <QueryClientProvider client={client}>
      <ToastProvider>
        {ui}
        <ToastList />
      </ToastProvider>
    </QueryClientProvider>,
  );
}

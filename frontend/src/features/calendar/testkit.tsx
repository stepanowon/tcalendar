// 시험 도구: 가짜 서버, 회차 만들기, 렌더 도우미
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import type { ReactNode } from 'react';
import { vi } from 'vitest';
import { SessionProvider, setSession } from '@/shared/api';
import { ToastList, ToastProvider } from '@/shared/ui';
import type { OccurrenceItem } from './model/occurrence';

export { PATHNAME, navMock, push, replace, setSearch } from './navMock';

export const loginAs = (timeZone = 'America/New_York') =>
  setSession({
    accessToken: 'tok',
    member: {
      id: '0190f3a0-0000-7000-8000-000000000001',
      loginId: 'jisu_lee',
      email: 'jisu@example.com',
      displayName: '이지수',
      timeZone,
    },
  });

export const jsonResponse = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

/** Problem Details 오류 응답(API 설계 2.10절) */
export const problem = (status: number, code: string, errors?: unknown[]) =>
  new Response(
    JSON.stringify({
      type: 'about:blank',
      title: code,
      status,
      code,
      ...(errors ? { errors } : {}),
    }),
    {
      status,
      headers: { 'Content-Type': 'application/problem+json' },
    },
  );

export type Call = { method: string; path: string; search: string; body: string };

/** fetch를 가로채 요청 기록을 남긴다. 경로는 `/api/v1` 뒤부터, 쿼리는 `search`다 */
export function mockApi(handler: (call: Call) => Response | undefined) {
  const calls: Call[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init: RequestInit) => {
      const [path = '', search = ''] = url.replace('/api/v1', '').split('?');
      const call: Call = {
        method: init.method ?? 'GET',
        path,
        search,
        body: typeof init.body === 'string' ? init.body : '',
      };
      calls.push(call);
      const custom = handler(call);
      if (custom) return Promise.resolve(custom);
      if (path === '/schedule-filters') return Promise.resolve(jsonResponse(200, FILTERS));
      return Promise.resolve(jsonResponse(404, { status: 404, code: 'NOT_FOUND' }));
    }),
  );
  return calls;
}

export const MINHO = '0190f3a0-0000-7000-8000-0000000000b1';
export const FILTERS = {
  sharers: [
    { value: 'me', displayName: null },
    { value: MINHO, displayName: '김민호' },
  ],
  categories: [{ id: '0190f3a0-1000-7000-8000-000000000000', name: '기본', owner: null }],
};

export const SCHEDULE_ID = '0190f3a0-2000-7000-8000-000000000001';

/** 회차 한 건. 기본은 지수(뉴욕)의 내 단일 일정 2027-01-13 10:00~10:30 */
export function occurrence(over: Partial<OccurrenceItem> = {}): OccurrenceItem {
  return {
    scheduleId: SCHEDULE_ID,
    occurrenceStartDate: null,
    recurring: false,
    title: '주간 1:1',
    access: 'OWNER',
    owner: null,
    category: { id: '0190f3a0-1000-7000-8000-000000000000', name: '기본', initial: '기' },
    period: {
      allDay: false,
      start: '2027-01-13T10:00:00-05:00',
      end: '2027-01-13T10:30:00-05:00',
      startDate: null,
      endDate: null,
    },
    completed: false,
    progressStatus: 'NOT_STARTED',
    ...over,
  };
}

/** 민호가 공유한 일정(서울 15:00 회의가 뉴욕 01:00) */
export function sharedOccurrence(over: Partial<OccurrenceItem> = {}): OccurrenceItem {
  return occurrence({
    scheduleId: '0190f3a0-2000-7000-8000-0000000000a2',
    title: '고객사 화상 회의',
    access: 'SHARED_READ_ONLY',
    owner: { displayName: '김민호', initial: '김' },
    category: { id: '0190f3a0-1000-7000-8000-0000000000c1', name: '출장', initial: null },
    period: {
      allDay: false,
      start: '2027-01-13T01:00:00-05:00',
      end: '2027-01-13T02:00:00-05:00',
      startDate: null,
      endDate: null,
    },
    ...over,
  });
}

export const allDayOccurrence = (over: Partial<OccurrenceItem> = {}): OccurrenceItem =>
  sharedOccurrence({
    scheduleId: '0190f3a0-2000-7000-8000-0000000000a3',
    title: '부산 출장',
    period: {
      allDay: true,
      start: null,
      end: null,
      startDate: '2027-01-12',
      endDate: '2027-01-14',
    },
    ...over,
  });

export function listBody(
  items: OccurrenceItem[],
  meta: Partial<{
    from: string;
    to: string;
    ignoredFilters: { sharer: string[]; category: string[] };
  }> = {},
) {
  return {
    items,
    meta: {
      timeZone: 'America/New_York',
      asOf: '2027-01-11T08:00:00-05:00',
      from: '2026-12-27',
      to: '2027-02-06',
      ignoredFilters: { sharer: [], category: [] },
      ...meta,
    },
  };
}

export function newClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
}

export function renderWithProviders(ui: ReactNode, client = newClient()) {
  const view = render(
    <QueryClientProvider client={client}>
      <SessionProvider>
        <ToastProvider>
          {ui}
          <ToastList />
        </ToastProvider>
      </SessionProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
}

// 시험 도구: 가짜 서버, 렌더 도우미(next/navigation 대역은 navMock.ts)
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { vi } from 'vitest';
import { SessionProvider, setSession } from '@/shared/api';
import { MemberShell, ToastList, ToastProvider } from '@/shared/ui';
import { ScheduleDetailOverlay } from './components/ScheduleDetailOverlay';
import { ScheduleFormOverlay } from './components/ScheduleFormOverlay';
import type { ScheduleDetail } from './api/scheduleApi';

export { PATHNAME, navMock, push, replace, setSearch } from './navMock';

export const SEOUL_ID = '0190f3a0-0000-7000-8000-000000000001';
export const loginAs = (timeZone = 'Asia/Seoul') =>
  setSession({
    accessToken: 'tok',
    member: {
      id: SEOUL_ID,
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

/** 오류 응답. `extra`는 409의 `clearedCompletionCount` 같은 확장 필드다 */
export const problem = (
  status: number,
  code: string,
  errors?: unknown[],
  extra: Record<string, unknown> = {},
) =>
  new Response(JSON.stringify({ status, code, ...(errors ? { errors } : {}), ...extra }), {
    status,
    headers: { 'Content-Type': 'application/problem+json' },
  });

export type Call = { method: string; path: string; body: unknown };

/** fetch를 가로채 요청 기록을 남기고 핸들러가 준 응답을 돌려준다. 경로는 `/api/v1` 뒤부터다 */
export function mockApi(handler: (call: Call) => Response | Promise<Response> | undefined) {
  const calls: Call[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init: RequestInit) => {
      const call: Call = {
        method: init.method ?? 'GET',
        path: url.replace('/api/v1', ''),
        body: typeof init.body === 'string' ? (JSON.parse(init.body) as unknown) : undefined,
      };
      calls.push(call);
      const custom = handler(call);
      if (custom) return Promise.resolve(custom);
      if (call.method === 'GET' && call.path === '/categories') {
        return Promise.resolve(jsonResponse(200, { items: CATEGORIES }));
      }
      return Promise.resolve(problem(404, 'NOT_FOUND'));
    }),
  );
  return calls;
}

export const DEFAULT_CATEGORY_ID = '0190f3a0-1000-7000-8000-000000000000';
export const TRIP_CATEGORY_ID = '0190f3a0-1000-7000-8000-000000000001';
export const CATEGORIES = [
  { id: DEFAULT_CATEGORY_ID, name: '기본', initial: '기', isDefault: true, scheduleCount: 0 },
  { id: TRIP_CATEGORY_ID, name: '출장', initial: '출', isDefault: false, scheduleCount: 2 },
];

export const SCHEDULE_ID = '0190f3a0-2000-7000-8000-000000000001';

export function detail(over: Partial<ScheduleDetail> = {}): ScheduleDetail {
  return {
    id: SCHEDULE_ID,
    title: '헬스 PT',
    access: 'OWNER',
    owner: null,
    category: { id: TRIP_CATEGORY_ID, name: '출장', initial: '출' },
    period: {
      allDay: false,
      start: '2027-03-01T07:00:00+09:00',
      end: '2027-03-01T08:00:00+09:00',
      startDate: null,
      endDate: null,
    },
    recurrence: null,
    progressStatus: 'NOT_STARTED',
    memo: '스쿼트',
    occurrence: null,
    completed: false,
    ...over,
  };
}

export function newClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
}

/** (member) 레이아웃과 같은 구성: 상단 바 `[+ 일정]`, 토스트 슬롯, 오버레이 호스트(상세·등록·수정) */
export function renderOverlay(client = newClient()) {
  const view = render(
    <QueryClientProvider client={client}>
      <SessionProvider>
        <ToastProvider>
          <MemberShell memberName="이지수" toasts={<ToastList />}>
            <p>본문</p>
            <ScheduleDetailOverlay />
            <ScheduleFormOverlay />
          </MemberShell>
        </ToastProvider>
      </SessionProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
}

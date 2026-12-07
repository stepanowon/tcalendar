// FE-19: 브라우저 시간대가 달라도 회원 시간대 기준 시각으로 배치된다(AC-36, NFR-41).
// 실행 환경(브라우저) 시간대를 `process.env.TZ`로 바꿔 가며 같은 화면을 그린다. Windows에서도 프로세스 안에서 바꾸면 적용된다.
import { screen, waitFor } from '@testing-library/react';
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import {
  jsonResponse,
  listBody,
  loginAs,
  mockApi,
  occurrence,
  renderWithProviders,
  setSearch,
  sharedOccurrence,
} from '../testkit';
import { CalendarScreen } from './CalendarScreen';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

const originalTz = process.env.TZ;
afterAll(() => {
  if (originalTz === undefined) delete process.env.TZ;
  else process.env.TZ = originalTz;
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// 브라우저 시간대(겨울 2027-01) UTC 오프셋 분(getTimezoneOffset 부호): 뉴욕 300, 서울 -540, 로스앤젤레스 480, 오클랜드 -780
const BROWSER_ZONES: [string, number][] = [
  ['America/New_York', 300],
  ['Asia/Seoul', -540],
  ['America/Los_Angeles', 480],
  ['Pacific/Auckland', -780],
];

describe.each(BROWSER_ZONES)('브라우저 시간대 %s', (zone, offset) => {
  beforeEach(() => {
    process.env.TZ = zone;
    vi.useFakeTimers({ toFake: ['Date'] });
    // 회원(뉴욕)의 2027-01-11(월) 08:00
    vi.setSystemTime(new Date('2027-01-11T13:00:00Z'));
    loginAs('America/New_York');
    setSearch('view=week&date=2027-01-13');
  });

  it('AC36_NFR41_받은 현지 시각 그대로 배치되고 오늘·현재 시각은 회원 시간대다', async () => {
    // 시험이 실제로 시간대를 바꿨는지 확인한다
    expect(new Date(2027, 0, 1).getTimezoneOffset()).toBe(offset);
    mockApi((c) =>
      c.path === '/calendar/occurrences'
        ? jsonResponse(200, listBody([sharedOccurrence(), occurrence()]))
        : undefined,
    );
    const { container } = renderWithProviders(<CalendarScreen />);
    await screen.findByRole('table', {}, { timeout: 5000 });

    const list = () =>
      Array.from(
        container.querySelectorAll<HTMLElement>(
          '[role=cell][data-date="2027-01-13"] [role=listitem]',
        ),
      );
    await waitFor(() => expect(list()).toHaveLength(2));
    const top = (title: string) =>
      parseFloat(list().find((el) => el.textContent?.includes(title))!.style.top);
    // 01:00 줄과 10:00 줄: 브라우저 시간대가 달라도 시각 비율이 같다(01:00 × 10 = 10:00)
    expect(top('고객사')).toBeGreaterThan(0);
    expect(top('주간 1:1')).toBe(top('고객사') * 10);

    // 오늘 열과 현재 시각 선도 회원 시간대 기준(뉴욕 2027-01-11 08:00)
    const header = screen
      .getAllByRole('columnheader')
      .find((h) => h.getAttribute('aria-current') === 'date');
    expect(header).toHaveAttribute('data-date', '2027-01-11');
    await waitFor(() => expect(screen.getByText('현재 시각 08:00')).toBeInTheDocument());
  });
});

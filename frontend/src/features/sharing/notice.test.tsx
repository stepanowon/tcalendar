import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession, setSession } from '@/shared/api';
import { messages } from '@/shared/messages';
import { MemberShell } from '@/shared/ui';
import { ReceivedRequestsBanner, SharingEntry, useShareBadgeCount } from '.';
import { jsonResponse, mockApi, problem, renderWithQuery } from './testkit';
import { receivedBannerMessage } from './labels';
import { dismissReceivedNotice, observeReceivedCount } from './model/receivedNotice';

const replace = vi.fn();
let pathname = '/calendar';
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace, push: vi.fn() }),
  usePathname: () => pathname,
}));

const COUNT = '/share-requests/received/count';

/** 탐색 배지와 안내 띠를 레이아웃과 같은 방식으로 연결한 틀 */
function Frame() {
  const [, setTick] = useState(0);
  const go = (to: string) => () => {
    pathname = to;
    setTick((n) => n + 1);
  };
  const count = useShareBadgeCount();
  return (
    <>
      <button onClick={go('/schedules')}>to-schedules</button>
      <button onClick={go('/calendar')}>to-calendar</button>
      <MemberShell
        memberName="김민호"
        pendingShareCount={count}
        banners={<ReceivedRequestsBanner count={count} />}
      >
        본문
      </MemberShell>
    </>
  );
}

/** 건수를 순서대로 돌려주는 가짜 서버(마지막 값을 반복). 숫자 대신 Response를 줄 수 있다 */
function countServer(...counts: (number | Response)[]) {
  let i = 0;
  return mockApi((c) => {
    if (c.path !== COUNT) return problem(404, 'NOT_FOUND');
    const next = counts[Math.min(i, counts.length - 1)];
    i += 1;
    return typeof next === 'number' ? jsonResponse(200, { pendingCount: next }) : next!;
  });
}

const session = { accessToken: 't', member: {} } as unknown as Parameters<typeof setSession>[0];

beforeEach(() => {
  replace.mockClear();
  pathname = '/calendar';
  // 닫기 기억은 세션이 비워질 때 잊는다
  setSession(session);
  clearSession();
});
afterEach(() => vi.unstubAllGlobals());

describe('FE-24 받은 요청 배지와 안내 띠 (Q-151, Q-116)', () => {
  it('대기 요청 1건이면 탐색 배지 [1]과 안내 띠가 보이고 "확인"이 SCR-13으로 간다', async () => {
    countServer(1);
    renderWithQuery(<Frame />);

    expect(await screen.findByText(receivedBannerMessage(1))).toBeInTheDocument();
    // 배지는 위·아래 두 탐색 모두에 있고 스크린 리더 문구가 붙는다
    const badges = screen.getAllByText('받은 공유 요청 1건 대기 중');
    expect(badges).toHaveLength(2);
    expect(screen.getAllByText('1', { selector: '[aria-hidden="true"]' }).length).toBeGreaterThan(
      0,
    );
    const confirm = screen.getByRole('link', { name: '확인' });
    expect(confirm).toHaveAttribute('href', '/sharing/received');
  });

  it('0건이면 배지도 띠도 없다', async () => {
    const calls = countServer(0);
    renderWithQuery(<Frame />);
    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    await waitFor(() => expect(screen.queryByText(/건 대기 중/)).not.toBeInTheDocument());
    expect(screen.queryByRole('link', { name: '확인' })).not.toBeInTheDocument();
    expect(screen.queryByText(/기다립니다/)).not.toBeInTheDocument();
  });

  it('건수 조회가 실패하면 조용히 숨긴다', async () => {
    const calls = countServer(problem(500, 'INTERNAL'));
    renderWithQuery(<Frame />);
    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    expect(screen.queryByText(/기다립니다/)).not.toBeInTheDocument();
    expect(screen.queryByText(/건 대기 중/)).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('캘린더·목록이 아닌 화면에는 띠가 없지만 배지는 있다', async () => {
    pathname = '/categories';
    countServer(2);
    renderWithQuery(<Frame />);
    expect(await screen.findAllByText('받은 공유 요청 2건 대기 중')).toHaveLength(2);
    expect(screen.queryByText(receivedBannerMessage(2))).not.toBeInTheDocument();
  });

  it('목록 화면에도 띠가 보인다', async () => {
    pathname = '/schedules/';
    countServer(1);
    renderWithQuery(<Frame />);
    expect(await screen.findByText(receivedBannerMessage(1))).toBeInTheDocument();
  });

  it('닫으면 세션 동안 숨기고, 건수가 늘면 다시 보인다', async () => {
    const user = userEvent.setup();
    countServer(1, 1, 2);
    renderWithQuery(<Frame />);
    expect(await screen.findByText(receivedBannerMessage(1))).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: messages.closeAction }));
    expect(screen.queryByText(receivedBannerMessage(1))).not.toBeInTheDocument();
    // 배지는 그대로 남는다
    expect(screen.getAllByText('받은 공유 요청 1건 대기 중')).toHaveLength(2);

    // 같은 건수로 다시 읽어도(화면 전환) 숨김 유지
    await user.click(screen.getByText('to-schedules'));
    await waitFor(() => expect(screen.getAllByText(/받은 공유 요청 \d건 대기 중/)).toHaveLength(2));
    expect(screen.queryByText(/기다립니다/)).not.toBeInTheDocument();

    // 새 요청으로 2건이 되면 다시 보인다
    await user.click(screen.getByText('to-calendar'));
    expect(await screen.findByText(receivedBannerMessage(2))).toBeInTheDocument();
  });

  it('요청을 처리해 건수가 줄었다가 새 요청이 오면 닫았어도 다시 보인다', async () => {
    dismissReceivedNotice(1);
    observeReceivedCount(0);
    countServer(1);
    renderWithQuery(<Frame />);
    expect(await screen.findByText(receivedBannerMessage(1))).toBeInTheDocument();
  });

  it('세션이 비워지면(로그아웃) 닫기 기억을 잊는다', async () => {
    setSession(session);
    dismissReceivedNotice(1);
    countServer(1);
    renderWithQuery(<Frame />);
    await waitFor(() => expect(screen.getAllByText('받은 공유 요청 1건 대기 중')).toHaveLength(2));
    expect(screen.queryByText(receivedBannerMessage(1))).not.toBeInTheDocument();

    clearSession();
    expect(await screen.findByText(receivedBannerMessage(1))).toBeInTheDocument();
  });
});

describe('FE-24 공유 기본 탭 (Q-168)', () => {
  it('대기 요청이 있으면 받은 요청 탭으로 replace한다', async () => {
    countServer(3);
    renderWithQuery(<SharingEntry />);
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/sharing/received'));
    expect(replace).toHaveBeenCalledTimes(1);
  });

  it('대기 요청이 없으면 공유 관계 탭으로 replace한다', async () => {
    countServer(0);
    renderWithQuery(<SharingEntry />);
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/sharing/shares'));
  });

  it('건수를 읽지 못하면 공유 관계 탭으로 간다', async () => {
    countServer(problem(500, 'INTERNAL'));
    renderWithQuery(<SharingEntry />);
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/sharing/shares'));
  });

  it('읽는 동안에는 이동하지 않는다', async () => {
    mockApi(() => new Promise<Response>(() => {}));
    renderWithQuery(<SharingEntry />);
    await new Promise((r) => setTimeout(r, 30));
    expect(replace).not.toHaveBeenCalled();
  });
});

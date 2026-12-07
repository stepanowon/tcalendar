import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SharesScreen } from '.';
import { jsonResponse, mockApi, problem, renderWithQuery, type Call } from './testkit';

afterEach(() => vi.unstubAllGlobals());

const member = (displayName: string | null, loginId: string | null = null, withdrawn = false) => ({
  displayName,
  loginId,
  withdrawn,
});
const cat = (name: string) => ({ id: `c-${name}`, name, initial: null });

const overview = {
  receiving: [{ shareId: 's1', sharer: member('한도윤'), scope: [cat('디자인'), cat('출장')] }],
  giving: [{ shareId: 's2', requester: member('이지수', 'jisu_lee'), scope: [cat('디자인')] }],
  revoked: [
    {
      shareId: 's3',
      sharer: member('김민호'),
      revokedAt: '2027-03-01T20:00:00-05:00',
      revokeReason: 'SHARER_CANCELED',
    },
    {
      shareId: 's4',
      sharer: member(null, null, true),
      revokedAt: '2027-02-12T09:30:00-05:00',
      revokeReason: 'MEMBER_WITHDRAWN',
    },
    {
      shareId: 's5',
      sharer: member('박수진'),
      revokedAt: '2027-02-10T09:30:00-05:00',
      revokeReason: 'SCOPE_EMPTIED',
    },
    {
      shareId: 's6',
      sharer: member('최요청'),
      revokedAt: '2027-02-09T09:30:00-05:00',
      revokeReason: 'REQUESTER_RELEASED',
    },
  ],
};
const empty = { receiving: [], giving: [], revoked: [] };

function server(data: object | (() => object), post?: (c: Call) => Response) {
  return mockApi((c) => {
    if (c.method === 'GET' && c.path === '/shares')
      return jsonResponse(200, typeof data === 'function' ? data() : data);
    if (c.method === 'POST' && post) return post(c);
    return jsonResponse(204);
  });
}

describe('AC-63 철회 기록, Q-174', () => {
  it('"철회됨", 철회 시각, 종료 사유가 글자로 보이고 탈퇴한 상대는 \'탈퇴한 회원\'이다', async () => {
    server(overview);
    renderWithQuery(<SharesScreen />);

    const region = await screen.findByRole('region', { name: /철회된 관계 기록/ });
    const rows = within(region).getAllByRole('listitem');
    expect(rows).toHaveLength(4);
    expect(within(region).getByRole('heading', { name: '철회된 관계 기록 (4)' })).toBeVisible();
    expect(rows[0]).toHaveTextContent('김민호');
    expect(rows[0]).toHaveTextContent('철회됨');
    expect(rows[0]).toHaveTextContent('종료 사유: 공유자 취소');
    expect(within(rows[0] as HTMLElement).getByText('2027-03-01 20:00')).toBeVisible();
    expect(rows[1]).toHaveTextContent('탈퇴한 회원');
    expect(rows[1]).toHaveTextContent('종료 사유: 회원 탈퇴');
    expect(rows[2]).toHaveTextContent('종료 사유: 범위 소멸');
    expect(rows[3]).toHaveTextContent('종료 사유: 요청자 해제');
    // 읽기 전용: 조작 버튼이 없다
    expect(within(region).queryByRole('button')).toBeNull();
  });
});

describe('SCR-15 배치', () => {
  it('세 영역과 탭이 보이고 공유받는 관계·공유 중 관계가 이름·범위·로그인 식별자와 함께 나온다', async () => {
    server(overview);
    renderWithQuery(<SharesScreen />);

    const receiving = await screen.findByRole('region', { name: /공유받는 중/ });
    expect(within(receiving).getByText('한도윤')).toBeVisible();
    expect(within(receiving).getByText('범위: 디자인, 출장')).toBeVisible();
    const giving = screen.getByRole('region', { name: /내가 공유 중/ });
    expect(within(giving).getByText(/이지수/)).toHaveTextContent('이지수 (jisu_lee)');
    expect(within(giving).getByText('범위를 바꾸려면 상대의 새 요청을 승인하세요.')).toBeVisible();
    expect(screen.getByRole('link', { name: /공유 관계/ })).toHaveAttribute('aria-current', 'page');
  });

  it('데스크톱은 가로 배치, 모바일은 세로로 쌓는 반응형 클래스를 쓴다', async () => {
    server(overview);
    renderWithQuery(<SharesScreen />);

    const receiving = await screen.findByRole('region', { name: /공유받는 중/ });
    const row = within(receiving).getAllByRole('listitem')[0] as HTMLElement;
    expect(row.className).toContain('flex-col');
    expect(row.className).toContain('sm:flex-row');
    const revoked = within(screen.getByRole('region', { name: /철회된 관계 기록/ })).getAllByRole(
      'listitem',
    )[0] as HTMLElement;
    expect(revoked.className).toContain('flex-col');
    expect(revoked.className).toContain('sm:flex-row');
    // 모바일에서만 "철회 시각" 글자가 붙는다
    expect(within(revoked).getByText(/^철회 시각/).className).toContain('sm:hidden');
    expect(screen.getByRole('heading', { level: 1, name: '공유' })).toBeVisible();
  });
});

describe('AC-65, NFR-50 공유 해제(요청자)', () => {
  it('확인 대화상자를 거쳐 해제하고 목록을 다시 불러온다. 취소하면 아무것도 호출하지 않는다', async () => {
    const user = userEvent.setup();
    let released = false;
    const calls = server(
      () => (released ? { ...overview, receiving: [] } : overview),
      () => {
        released = true;
        return jsonResponse(204);
      },
    );
    renderWithQuery(<SharesScreen />);

    await user.click(await screen.findByRole('button', { name: '한도윤 공유 해제' }));
    const dialog = screen.getByRole('dialog', { name: '한도윤 님의 공유받기를 그만둘까요?' });
    expect(within(dialog).getByText('이 작업은 되돌릴 수 없습니다.')).toBeVisible();
    await user.click(within(dialog).getByRole('button', { name: '취소' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: '한도윤 공유 해제' }));
    await user.click(screen.getByRole('button', { name: '공유 해제', hidden: false }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual([
      '/shares/s1/release',
    ]);
    expect(await screen.findByText('공유를 해제했습니다.')).toBeVisible();
    await waitFor(() => expect(screen.getByText('공유받는 관계가 없습니다.')).toBeVisible());
    expect(calls.filter((c) => c.method === 'GET')).toHaveLength(2);
  });
});

describe('AC-64, NFR-50 공유 취소(공유자)', () => {
  it('확인 대화상자를 거쳐 취소하고 목록을 다시 불러온다', async () => {
    const user = userEvent.setup();
    const calls = server(overview);
    renderWithQuery(<SharesScreen />);

    await user.click(await screen.findByRole('button', { name: '이지수 공유 취소' }));
    const dialog = screen.getByRole('dialog', { name: '이지수 님과의 공유를 취소할까요?' });
    expect(dialog).toHaveTextContent('동의는 필요하지 않습니다');
    await user.click(within(dialog).getByRole('button', { name: '공유 취소' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual([
      '/shares/s2/cancellation',
    ]);
    expect(await screen.findByText('공유를 취소했습니다.')).toBeVisible();
    expect(calls.filter((c) => c.method === 'GET')).toHaveLength(2);
  });
});

describe('409 SHARE_ALREADY_REVOKED, 404, 그 밖의 실패', () => {
  it('이미 철회된 공유면 안내하고 대화상자를 닫고 목록을 갱신한다', async () => {
    const user = userEvent.setup();
    const calls = server(overview, () => problem(409, 'SHARE_ALREADY_REVOKED'));
    renderWithQuery(<SharesScreen />);

    await user.click(await screen.findByRole('button', { name: '한도윤 공유 해제' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: '공유 해제' }));
    expect(await screen.findByText('이미 철회된 공유입니다.')).toBeVisible();
    expect(screen.queryByRole('dialog')).toBeNull();
    await waitFor(() => expect(calls.filter((c) => c.method === 'GET')).toHaveLength(2));
  });

  it('404도 같은 방식이다', async () => {
    const user = userEvent.setup();
    server(overview, () => problem(404, 'SHARE_NOT_FOUND'));
    renderWithQuery(<SharesScreen />);

    await user.click(await screen.findByRole('button', { name: '이지수 공유 취소' }));
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: '공유 취소' }));
    expect(await screen.findByText('공유 관계를 찾을 수 없습니다.')).toBeVisible();
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('그 밖의 실패는 대화상자를 닫지 않고 안에 오류를 보인다', async () => {
    const user = userEvent.setup();
    server(overview, () => problem(500, 'INTERNAL_ERROR'));
    renderWithQuery(<SharesScreen />);

    await user.click(await screen.findByRole('button', { name: '한도윤 공유 해제' }));
    const dialog = screen.getByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: '공유 해제' }));
    expect(await within(dialog).findByRole('alert')).toBeVisible();
    expect(screen.getByRole('dialog')).toBeVisible();
  });
});

describe('빈 상태와 불러오기 실패', () => {
  it('세 영역이 모두 비면 안내와 [공유 요청 보내기]를 보인다', async () => {
    server(empty);
    renderWithQuery(<SharesScreen />);

    expect(await screen.findByText('공유 관계가 없습니다.')).toBeVisible();
    expect(screen.getByRole('link', { name: '공유 요청 보내기' })).toHaveAttribute(
      'href',
      '/sharing/new',
    );
    expect(screen.getByText('공유받는 관계가 없습니다.')).toBeVisible();
    expect(screen.getByText('공유 중인 관계가 없습니다.')).toBeVisible();
    expect(screen.getByText('철회된 관계가 없습니다.')).toBeVisible();
  });

  it('일부만 비면 그 영역만 빈 문구이고 전체 안내는 없다', async () => {
    server({ ...empty, giving: overview.giving });
    renderWithQuery(<SharesScreen />);

    expect(await screen.findByText('공유받는 관계가 없습니다.')).toBeVisible();
    expect(screen.queryByText('공유 관계가 없습니다.')).toBeNull();
    expect(screen.queryByRole('link', { name: '공유 요청 보내기' })).toBeNull();
  });

  it('불러오기에 실패하면 안내와 [다시 시도]를 보이고 다시 시도하면 불러온다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi(() => (fail ? problem(500, 'INTERNAL_ERROR') : jsonResponse(200, overview)));
    renderWithQuery(<SharesScreen />);

    expect(await screen.findByText('공유 관계를 불러오지 못했습니다.')).toBeVisible();
    fail = false;
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText('한도윤')).toBeVisible();
  });

  it('불러오는 중에는 자리 표시를 보인다', () => {
    mockApi(() => new Promise<Response>(() => {}));
    renderWithQuery(<SharesScreen />);
    expect(screen.queryByRole('region')).toBeNull();
  });

  it("탈퇴한 요청자는 로그인 식별자 없이 '탈퇴한 회원'으로 쓴다", async () => {
    server({
      ...empty,
      giving: [{ shareId: 's9', requester: member(null, null, true), scope: [cat('디자인')] }],
    });
    renderWithQuery(<SharesScreen />);

    const giving = await screen.findByRole('region', { name: /내가 공유 중/ });
    expect(within(giving).getByText('탈퇴한 회원')).toBeVisible();
    expect(screen.getByRole('button', { name: '탈퇴한 회원 공유 취소' })).toBeVisible();
  });
});

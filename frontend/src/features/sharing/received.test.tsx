import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ReceivedRequestsScreen } from '.';
import {
  catRef,
  categoryList,
  jsonResponse,
  mockApi,
  problem,
  receivedPage,
  receivedRequest,
  renderWithQuery,
  type Call,
} from './testkit';
import type { ReceivedShareRequest } from './api/sharingApi';

afterEach(() => vi.unstubAllGlobals());

type Opts = {
  /** 호출마다 돌려줄 받은 요청 목록(마지막 값을 반복한다) */
  lists?: ReceivedShareRequest[][];
  categories?: () => unknown;
  approval?: (c: Call) => Response;
  rejection?: (c: Call) => Response;
  count?: () => Response;
};

/** 받은 요청·건수·카테고리·승인·거절을 흉내 내는 가짜 서버 */
function server(opts: Opts = {}) {
  const lists = opts.lists ?? [[receivedRequest()]];
  let listCalls = 0;
  return mockApi((raw) => {
    const c = { ...raw, path: raw.path.split('?')[0] ?? raw.path };
    if (c.method === 'GET' && c.path === '/share-requests/received') {
      const items = lists[Math.min(listCalls, lists.length - 1)] ?? [];
      listCalls += 1;
      return jsonResponse(200, receivedPage(items));
    }
    if (c.method === 'GET' && c.path === '/share-requests/received/count') {
      return opts.count
        ? opts.count()
        : jsonResponse(200, { pendingCount: (lists[listCalls - 1] ?? lists[0] ?? []).length });
    }
    if (c.method === 'GET' && c.path === '/categories') {
      return jsonResponse(
        200,
        opts.categories ? opts.categories() : categoryList('기본', '출장', '교육', '개인'),
      );
    }
    if (c.method === 'POST' && c.path.endsWith('/approval')) {
      return opts.approval
        ? opts.approval(c)
        : jsonResponse(200, { shareId: 's1', outcome: 'CREATED', scope: [catRef('출장')] });
    }
    if (c.method === 'POST' && c.path.endsWith('/rejection')) {
      return opts.rejection ? opts.rejection(c) : jsonResponse(204);
    }
    return problem(404, 'NOT_FOUND');
  });
}

const count = (calls: Call[], method: string, path: string) =>
  calls.filter((c) => c.method === method && c.path === path).length;

const cards = () =>
  within(screen.getByRole('list', { name: '받은 요청' })).getAllByRole('listitem');

async function openApprove(user: ReturnType<typeof userEvent.setup>, name = '이지수') {
  await user.click(await screen.findByRole('button', { name: `${name} 승인` }));
  return screen.findByRole('dialog');
}

describe('SCR-13 목록, AC-55', () => {
  it('요청자 표시 이름·로그인 식별자·메시지·요청 시각·만료 시각·현재 범위가 글자로 보이고 이메일은 없다', async () => {
    server({
      lists: [
        [
          receivedRequest({
            expiresSoon: true,
            message: '첫 줄\n둘째 줄',
            currentScope: [catRef('출장'), catRef('교육')],
          }),
          receivedRequest({
            id: 'q2',
            requester: { displayName: '박수진', loginId: 'su', withdrawn: false },
          }),
        ],
      ],
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const list = await screen.findByRole('list', { name: '받은 요청' });
    const rows = within(list).getAllByRole('listitem');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('이지수 (jisu_lee)');
    expect(rows[0]).toHaveTextContent(/"첫 줄\s둘째 줄"/);
    expect(within(rows[0] as HTMLElement).getByText(/첫 줄/)).toHaveClass('whitespace-pre-line');
    expect(rows[0]).toHaveTextContent('요청 시각 2027-01-06 10:15');
    expect(rows[0]).toHaveTextContent('만료 2027-01-13 10:15');
    expect(rows[0]).toHaveTextContent('곧 만료');
    expect(rows[0]).toHaveTextContent('현재 공유 범위: 출장, 교육');
    expect(rows[1]).not.toHaveTextContent('곧 만료');
    expect(rows[1]).toHaveTextContent('현재 공유 범위: 없음');
    expect(rows[1]).toHaveTextContent('박수진 (su)');
    expect(screen.getByRole('link', { name: /받은 요청/ })).toHaveAttribute('aria-current', 'page');
  });

  it('① 헤더는 불러온 건수가 아니라 전체 대기 건수(EP-64)다. 건수 조회가 실패하면 불러온 건수로 대신한다', async () => {
    server({ count: () => jsonResponse(200, { pendingCount: 130 }) });
    const first = renderWithQuery(<ReceivedRequestsScreen />);
    expect(await screen.findByText('받은 요청 130건이 응답을 기다립니다')).toBeInTheDocument();
    first.unmount();

    server({ count: () => problem(500, 'INTERNAL_ERROR') });
    renderWithQuery(<ReceivedRequestsScreen />);
    expect(await screen.findByText('받은 요청 1건이 응답을 기다립니다')).toBeInTheDocument();
  });

  it('SCR-13은 모바일에서 세로, 넓은 화면에서 가로로 배치되고 공유 탭 머리가 있다', async () => {
    server();
    renderWithQuery(<ReceivedRequestsScreen />);

    await screen.findByRole('list', { name: '받은 요청' });
    const item = cards()[0] as HTMLElement;
    expect(item.firstElementChild).toHaveClass('flex-col', 'sm:flex-row');
    const buttons = screen.getByRole('button', { name: '이지수 거절' }).parentElement;
    expect(buttons).toHaveClass('flex-col', 'sm:flex-row', 'sm:justify-end');
    const nav = screen.getByRole('navigation', { name: '공유 하위 탭' });
    expect(nav).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: '공유' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '받은 요청' })).toBeInTheDocument();
    expect(screen.getByText('받은', { selector: 'span[aria-hidden="true"]' })).toHaveClass(
      'sm:hidden',
    );
  });

  it('SCR-13 승인 영역은 모바일 시트, 넓은 화면 대화상자로 열리고 버튼 줄이 세로에서 가로로 바뀐다', async () => {
    server();
    const user = userEvent.setup();
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    expect(dialog.parentElement).toHaveClass('items-end', 'lg:items-center');
    expect(dialog).toHaveClass('lg:rounded-lg');
    const footer = within(dialog).getByRole('button', { name: '취소' }).parentElement;
    expect(footer).toHaveClass('flex-col', 'lg:flex-row');
  });

  it("요청자가 탈퇴한 카드는 '탈퇴한 회원'과 (삭제된 메시지)를 쓰고 승인·거절을 숨긴다(Q-231)", async () => {
    server({
      lists: [
        [
          receivedRequest({
            requester: { displayName: null, loginId: null, withdrawn: true },
            message: '',
          }),
        ],
      ],
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    await screen.findByRole('list', { name: '받은 요청' });
    const row = cards()[0] as HTMLElement;
    expect(row).toHaveTextContent('탈퇴한 회원');
    expect(row).toHaveTextContent('(삭제된 메시지)');
    expect(row).not.toHaveTextContent('"');
    expect(within(row).queryByRole('button')).toBeNull();
  });
});

describe('SCR-13 상태', () => {
  it('받은 요청이 없으면 빈 상태 문구를 보인다', async () => {
    server({ lists: [[]] });
    renderWithQuery(<ReceivedRequestsScreen />);

    expect(
      await screen.findByText(
        /기다리는 받은 요청이 없습니다\. 새 요청은 이 화면과 탐색의 공유 배지로/,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: '받은 요청' })).toBeNull();
  });

  it('불러오는 중에는 자리 표시를 보인다', () => {
    mockApi(() => new Promise<Response>(() => undefined));
    renderWithQuery(<ReceivedRequestsScreen />);
    expect(screen.getByRole('status')).toHaveTextContent('불러오는 중');
  });

  it('불러오지 못하면 안내와 다시 시도를 보이고 다시 시도하면 목록이 나온다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi((c) => {
      if (c.path === '/share-requests/received') {
        return fail
          ? problem(500, 'INTERNAL_ERROR')
          : jsonResponse(200, receivedPage([receivedRequest()]));
      }
      return jsonResponse(200, { pendingCount: 1 });
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    expect(await screen.findByText('요청을 불러오지 못했습니다.')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText(/이지수/)).toBeInTheDocument();
  });

  it('더 보기는 다음 쪽을 이어 붙이고 더 없으면 사라진다. 이미 보이는 카드는 그대로다', async () => {
    const user = userEvent.setup();
    const calls = mockApi((c) => {
      if (c.path === '/share-requests/received') {
        return jsonResponse(200, receivedPage([receivedRequest()], 'next1'));
      }
      if (c.path === '/share-requests/received?cursor=next1') {
        return jsonResponse(200, receivedPage([receivedRequest({ id: 'q2' })], null));
      }
      return jsonResponse(200, { pendingCount: 2 });
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    await user.click(await screen.findByRole('button', { name: '더 보기' }));
    await waitFor(() => expect(cards()).toHaveLength(2));
    expect(screen.queryByRole('button', { name: '더 보기' })).toBeNull();
    expect(calls.some((c) => c.path === '/share-requests/received?cursor=next1')).toBe(true);
    expect(screen.getByText('받은 요청 2건이 응답을 기다립니다')).toBeInTheDocument();
  });

  it('더 불러오지 못하면 글자로 알리고 버튼이 다시 시도로 바뀌며, 누르면 이어 붙는다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi((c) => {
      if (c.path === '/share-requests/received') {
        return jsonResponse(200, receivedPage([receivedRequest()], 'next1'));
      }
      if (c.path === '/share-requests/received?cursor=next1') {
        return fail
          ? problem(500, 'INTERNAL_ERROR')
          : jsonResponse(200, receivedPage([receivedRequest({ id: 'q2' })], null));
      }
      return jsonResponse(200, { pendingCount: 2 });
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    await user.click(await screen.findByRole('button', { name: '더 보기' }));
    expect(await screen.findByText('요청을 더 불러오지 못했습니다.')).toBeInTheDocument();
    expect(cards()).toHaveLength(1);
    fail = false;
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    await waitFor(() => expect(cards()).toHaveLength(2));
    expect(screen.queryByText('요청을 더 불러오지 못했습니다.')).toBeNull();
  });

  it('목록을 다시 불러오다 실패하면 보이던 카드는 두고 다시 시도로 다시 불러온다', async () => {
    const user = userEvent.setup();
    let n = 0;
    mockApi((c) => {
      if (c.path === '/share-requests/received') {
        n += 1;
        return n === 2
          ? problem(500, 'INTERNAL_ERROR')
          : jsonResponse(200, receivedPage([receivedRequest()]));
      }
      return jsonResponse(200, { pendingCount: 1 });
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    await user.click(await screen.findByRole('button', { name: '이지수 거절' }));
    expect(await screen.findByText('요청을 더 불러오지 못했습니다.')).toBeInTheDocument();
    expect(cards()).toHaveLength(1);
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    await waitFor(() => expect(screen.queryByText('요청을 더 불러오지 못했습니다.')).toBeNull());
  });
});

describe('FR-55 거절, AC-61', () => {
  it('사유 없이 확인 대화상자 없이 즉시 거절하고 토스트로 알리며 목록과 건수를 다시 불러온다', async () => {
    const user = userEvent.setup();
    const calls = server({ lists: [[receivedRequest()], []] });
    renderWithQuery(<ReceivedRequestsScreen />);

    await user.click(await screen.findByRole('button', { name: '이지수 거절' }));

    expect(screen.queryByRole('dialog')).toBeNull();
    expect(await screen.findByText('이지수 님의 요청을 거절했습니다.')).toBeInTheDocument();
    const post = calls.find((c) => c.method === 'POST');
    expect(post).toMatchObject({ path: '/share-requests/q1/rejection', body: undefined });
    await waitFor(() => expect(screen.queryByRole('list', { name: '받은 요청' })).toBeNull());
    expect(screen.getByText(/기다리는 받은 요청이 없습니다/)).toBeInTheDocument();
    expect(count(calls, 'GET', '/share-requests/received/count')).toBeGreaterThanOrEqual(2);
  });

  it.each([
    ['SHARE_REQUEST_NOT_PENDING', '이미 처리된 요청입니다.'],
    ['SHARE_REQUEST_EXPIRED', '만료된 요청입니다.'],
  ])('AC-62 거절 중 %s이면 안내하고 목록을 갱신한다', async (code, text) => {
    const user = userEvent.setup();
    const calls = server({
      lists: [[receivedRequest()], []],
      rejection: () => problem(409, code),
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    await user.click(await screen.findByRole('button', { name: '이지수 거절' }));

    expect(await screen.findByText(text)).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole('list', { name: '받은 요청' })).toBeNull());
    expect(count(calls, 'GET', '/share-requests/received')).toBe(2);
  });
});

describe('FR-54 승인, AC-57 AC-58', () => {
  it('AC-57 카테고리를 하나도 고르지 않으면 승인할 수 없다', async () => {
    const user = userEvent.setup();
    const calls = server();
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    const confirm = await within(dialog).findByRole('button', { name: '승인하기' });
    expect(within(dialog).getAllByRole('checkbox')).toHaveLength(4);
    within(dialog)
      .getAllByRole('checkbox')
      .forEach((box) => expect(box).not.toBeChecked());
    expect(confirm).toBeDisabled();
    expect(within(dialog).getByText('카테고리를 1개 이상 선택하세요.')).toBeInTheDocument();
    await user.click(confirm);
    expect(calls.some((c) => c.method === 'POST')).toBe(false);

    await user.click(within(dialog).getByRole('checkbox', { name: '출장' }));
    expect(confirm).toBeEnabled();
    expect(within(dialog).queryByText('카테고리를 1개 이상 선택하세요.')).toBeNull();
    await user.click(within(dialog).getByRole('checkbox', { name: '출장' }));
    expect(confirm).toBeDisabled();
  });

  it('AC-58 ACTIVE 관계가 있는 요청자는 현재 범위가 미리 선택되고 교체 안내가 보인다', async () => {
    const user = userEvent.setup();
    server({ lists: [[receivedRequest({ currentScope: [catRef('출장'), catRef('교육')] })]] });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await within(dialog).findByRole('checkbox', { name: '출장' });
    expect(within(dialog).getByRole('checkbox', { name: '출장' })).toBeChecked();
    expect(within(dialog).getByRole('checkbox', { name: '교육' })).toBeChecked();
    expect(within(dialog).getByRole('checkbox', { name: '기본' })).not.toBeChecked();
    expect(within(dialog).getByRole('checkbox', { name: '개인' })).not.toBeChecked();
    expect(within(dialog).getByRole('button', { name: '승인하기' })).toBeEnabled();
    expect(
      within(dialog).getByText(
        "현재 범위는 '출장', '교육'입니다. 승인하면 선택한 카테고리로 교체됩니다(합쳐지지 않습니다).",
      ),
    ).toBeInTheDocument();
  });

  it('범위가 없으면 모두 해제된 채 읽기 전용 안내와 제목이 보이고 취소하면 목록으로 돌아간다', async () => {
    const user = userEvent.setup();
    server();
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    expect(
      await within(dialog).findByText('공유할 카테고리 (이지수 님에게 읽기 전용으로 공유됩니다)'),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        '승인하면 선택한 카테고리의 일정을 이지수 님이 읽기 전용으로 봅니다.',
      ),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '취소' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByRole('button', { name: '이지수 승인' })).toHaveFocus();
  });

  it('승인하면 선택한 카테고리를 보내고 토스트와 함께 목록·건수·공유 관계를 다시 불러온다', async () => {
    const user = userEvent.setup();
    const calls = server({
      lists: [[receivedRequest()], []],
      approval: () =>
        jsonResponse(200, {
          shareId: 's1',
          outcome: 'CREATED',
          scope: [catRef('출장'), catRef('교육')],
        }),
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await user.click(await within(dialog).findByRole('checkbox', { name: '출장' }));
    await user.click(within(dialog).getByRole('checkbox', { name: '교육' }));
    await user.click(within(dialog).getByRole('button', { name: '승인하기' }));

    expect(
      await screen.findByText("이지수 님에게 '출장', '교육' 카테고리를 공유합니다."),
    ).toBeInTheDocument();
    const post = calls.find((c) => c.method === 'POST');
    expect(post).toMatchObject({
      path: '/share-requests/q1/approval',
      body: { categoryIds: ['c-출장', 'c-교육'] },
    });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    await waitFor(() => expect(screen.queryByRole('list', { name: '받은 요청' })).toBeNull());
    expect(count(calls, 'GET', '/share-requests/received/count')).toBeGreaterThanOrEqual(2);
  });

  it('AC-60 승인 직전 삭제된 카테고리가 있으면 안내하고 선택지를 다시 불러와 없는 카테고리를 선택 해제한다', async () => {
    const user = userEvent.setup();
    let deleted = false;
    const calls = server({
      lists: [[receivedRequest({ currentScope: [catRef('출장'), catRef('교육')] })]],
      categories: () =>
        deleted
          ? categoryList('기본', '출장', '개인')
          : categoryList('기본', '출장', '교육', '개인'),
      approval: (c) => {
        const body = c.body as { categoryIds: string[] };
        if (body.categoryIds.includes('c-교육')) {
          deleted = true;
          return new Response(
            JSON.stringify({
              status: 409,
              code: 'SHARE_CATEGORY_UNAVAILABLE',
              unavailableCategoryIds: ['c-교육'],
            }),
            { status: 409, headers: { 'Content-Type': 'application/problem+json' } },
          );
        }
        return jsonResponse(200, {
          shareId: 's1',
          outcome: 'SCOPE_REPLACED',
          scope: [catRef('출장')],
        });
      },
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await within(dialog).findByRole('checkbox', { name: '교육' });
    await user.click(within(dialog).getByRole('button', { name: '승인하기' }));

    expect(
      await within(dialog).findByText('선택한 카테고리가 삭제되었습니다. 다시 선택해 주세요.'),
    ).toBeInTheDocument();
    await waitFor(() =>
      expect(within(dialog).queryByRole('checkbox', { name: '교육' })).toBeNull(),
    );
    expect(count(calls, 'GET', '/categories')).toBe(2);
    expect(within(dialog).getByRole('checkbox', { name: '출장' })).toBeChecked();
    // 안내 뒤에도 다시 고를 수 있다
    expect(screen.getByRole('dialog')).toBe(dialog);
    await user.click(within(dialog).getByRole('checkbox', { name: '개인' }));
    expect(within(dialog).queryByText(/삭제되었습니다/)).toBeNull();
    await user.click(within(dialog).getByRole('button', { name: '승인하기' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    const posts = calls.filter((c) => c.method === 'POST');
    expect(posts[1]?.body).toEqual({ categoryIds: ['c-출장', 'c-개인'] });
    expect(
      await screen.findByText("이지수 님에게 '출장' 카테고리를 공유합니다."),
    ).toBeInTheDocument();
  });

  it('AC-60 본문에 삭제된 id가 없어도 다시 불러온 목록에 없는 카테고리는 선택에서 빠지고 전부 빠지면 승인할 수 없다', async () => {
    const user = userEvent.setup();
    let deleted = false;
    server({
      lists: [[receivedRequest({ currentScope: [catRef('교육')] })]],
      categories: () =>
        deleted ? categoryList('기본', '출장') : categoryList('기본', '출장', '교육'),
      approval: () => {
        deleted = true;
        return problem(409, 'SHARE_CATEGORY_UNAVAILABLE');
      },
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await user.click(await within(dialog).findByRole('button', { name: '승인하기' }));

    await waitFor(() =>
      expect(within(dialog).queryByRole('checkbox', { name: '교육' })).toBeNull(),
    );
    expect(within(dialog).getByRole('button', { name: '승인하기' })).toBeDisabled();
    expect(within(dialog).getByText('카테고리를 1개 이상 선택하세요.')).toBeInTheDocument();
  });

  it.each([
    ['SHARE_REQUEST_NOT_PENDING', '이미 처리된 요청입니다.'],
    ['SHARE_REQUEST_EXPIRED', '만료된 요청입니다.'],
  ])('AC-62 승인 중 %s이면 ⑧ 아래에 안내하고 승인을 거두며 목록을 갱신한다', async (code, text) => {
    const user = userEvent.setup();
    const calls = server({
      lists: [[receivedRequest({ currentScope: [catRef('출장')] })], []],
      approval: () => problem(409, code),
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await user.click(await within(dialog).findByRole('button', { name: '승인하기' }));

    expect(await within(dialog).findByText(text)).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: '승인하기' })).toBeNull();
    await waitFor(() => expect(screen.queryByRole('list', { name: '받은 요청' })).toBeNull());
    expect(count(calls, 'GET', '/share-requests/received')).toBe(2);
    // 안내는 목록 갱신 뒤에도 남고 취소로 닫는다
    expect(within(dialog).getByText(text)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: '취소' }));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('서버가 범위 비어 있음(422)을 돌려주면 같은 안내를 보인다', async () => {
    const user = userEvent.setup();
    server({
      lists: [[receivedRequest({ currentScope: [catRef('출장')] })]],
      approval: () =>
        problem(422, 'VALIDATION_FAILED', [{ field: 'categoryIds', code: 'SHARE_SCOPE_EMPTY' }]),
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await user.click(await within(dialog).findByRole('button', { name: '승인하기' }));
    expect(
      await within(dialog).findAllByText(
        /카테고리를 1개 이상 선택하세요|입력 내용을 확인해 주세요/,
      ),
    ).not.toHaveLength(0);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('그 밖의 오류는 일반 문구로 안내하고 시트를 닫지 않는다', async () => {
    const user = userEvent.setup();
    server({
      lists: [[receivedRequest({ currentScope: [catRef('출장')] })]],
      approval: () => problem(500, 'INTERNAL_ERROR'),
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    await user.click(await within(dialog).findByRole('button', { name: '승인하기' }));
    expect(await within(dialog).findByText(/요청을 처리하지 못했습니다/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: '승인하기' })).toBeEnabled();
  });

  it('카테고리를 불러오지 못하면 안내와 다시 시도를 보이고 승인할 수 없다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi((raw) => {
      const path = raw.path.split('?')[0];
      if (path === '/categories') {
        return fail
          ? problem(500, 'INTERNAL_ERROR')
          : jsonResponse(200, categoryList('기본', '출장'));
      }
      if (path === '/share-requests/received') {
        return jsonResponse(200, receivedPage([receivedRequest()]));
      }
      return jsonResponse(200, { pendingCount: 1 });
    });
    renderWithQuery(<ReceivedRequestsScreen />);

    const dialog = await openApprove(user);
    expect(await within(dialog).findByText('카테고리를 불러오지 못했습니다.')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: '승인하기' })).toBeDisabled();
    fail = false;
    await user.click(within(dialog).getByRole('button', { name: '다시 시도' }));
    expect(await within(dialog).findByRole('checkbox', { name: '출장' })).toBeInTheDocument();
  });
});

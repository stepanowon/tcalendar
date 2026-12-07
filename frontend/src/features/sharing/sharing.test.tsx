import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SendRequestScreen, SentRequestsScreen, SharingTabs } from '.';
import { checkMessage } from './model/requestMessage';
import { formatDateTime } from './model/time';
import {
  jsonResponse,
  mockApi,
  problem,
  renderWithQuery,
  sentPage,
  sentRequest,
  type Call,
} from './testkit';

const push = vi.fn();
vi.mock('next/navigation', () => ({ useRouter: () => ({ push }) }));

afterEach(() => {
  vi.unstubAllGlobals();
  push.mockClear();
});

const NOT_FOUND = '찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요.';

/** 가짜 서버: kim01만 있고 kim·lee02(탈퇴)·choi04(인증 대기)·그 밖은 같은 404다 */
function targetServer(extra?: (c: Call) => Response | undefined) {
  return mockApi((c) => {
    const custom = extra?.(c);
    if (custom) return custom;
    if (c.method === 'GET' && c.path === '/share-targets/kim01') {
      return jsonResponse(200, { displayName: '김민호' });
    }
    if (c.method === 'GET' && c.path.startsWith('/share-targets/')) {
      return problem(404, 'SHARE_TARGET_NOT_FOUND');
    }
    if (c.method === 'POST' && c.path === '/share-requests') {
      return jsonResponse(201, sentRequest());
    }
    return problem(404, 'NOT_FOUND');
  });
}

async function find(user: ReturnType<typeof userEvent.setup>, loginId: string) {
  const input = screen.getByLabelText(/상대의 로그인 식별자/);
  await user.clear(input);
  await user.type(input, loginId);
  await user.click(screen.getByRole('button', { name: '찾기' }));
}

describe('AC-51 공유 대상 찾기', () => {
  it("'kim'·탈퇴·인증 대기 식별자가 같은 안내로 보이고 입력이 유지된다", async () => {
    const user = userEvent.setup();
    const calls = targetServer();
    renderWithQuery(<SendRequestScreen />);

    for (const id of ['kim', 'lee02', 'choi04']) {
      await find(user, id);
      expect(await screen.findByText(NOT_FOUND)).toBeInTheDocument();
      expect(screen.getByLabelText(/상대의 로그인 식별자/)).toHaveValue(id);
      expect(screen.queryByText(/찾은 사용자/)).not.toBeInTheDocument();
    }
    expect(calls.map((c) => c.path)).toEqual([
      '/share-targets/kim',
      '/share-targets/lee02',
      '/share-targets/choi04',
    ]);
  });

  it("'kim01'은 표시 이름만 보이고 입력을 바꾸면 다시 숨긴다. Enter로도 찾는다", async () => {
    const user = userEvent.setup();
    targetServer();
    renderWithQuery(<SendRequestScreen />);

    await user.type(screen.getByLabelText(/상대의 로그인 식별자/), '  kim01  {Enter}');
    expect(await screen.findByText('김민호')).toBeInTheDocument();
    expect(screen.getByText(/찾은 사용자:/)).toBeInTheDocument();
    expect(screen.getByLabelText(/요청 메시지/)).toBeInTheDocument();

    await user.type(screen.getByLabelText(/상대의 로그인 식별자/), 'x');
    expect(screen.queryByText('김민호')).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/요청 메시지/)).not.toBeInTheDocument();
  });

  it('식별자를 비우고 찾으면 서버를 부르지 않고 입력을 안내한다', async () => {
    const user = userEvent.setup();
    const calls = targetServer();
    renderWithQuery(<SendRequestScreen />);
    await user.click(screen.getByRole('button', { name: '찾기' }));
    expect(screen.getByText('로그인 식별자를 입력해 주세요.')).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it('자기 식별자(422)는 자기 자신 안내를 보인다', async () => {
    const user = userEvent.setup();
    targetServer((c) =>
      c.path === '/share-targets/me01' ? problem(422, 'SELF_SHARE_REQUEST') : undefined,
    );
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'me01');
    expect(await screen.findByText('자기 자신에게는 요청할 수 없습니다.')).toBeInTheDocument();
    expect(screen.getByLabelText(/상대의 로그인 식별자/)).toHaveValue('me01');
  });

  it('429 요청 제한은 대상 존재와 무관한 같은 문구를 입력 아래에 보이고 다시 시도하지 않는다', async () => {
    const user = userEvent.setup();
    const calls = targetServer(() => problem(429, 'RATE_LIMITED'));
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'kim01');
    expect(await screen.findByText('잠시 뒤 다시 시도해 주세요.')).toBeInTheDocument();
    expect(screen.getByLabelText(/상대의 로그인 식별자/)).toHaveValue('kim01');
    expect(calls).toHaveLength(1);
  });
});

describe('AC-52 요청 메시지', () => {
  async function foundScreen() {
    const user = userEvent.setup();
    const calls = targetServer();
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'kim01');
    await screen.findByText('김민호');
    return { user, calls };
  }

  it('0자·공백만이면 보내기가 잠기고 안내가 보인다', async () => {
    const { user, calls } = await foundScreen();
    const send = screen.getByRole('button', { name: '요청 보내기' });
    expect(send).toBeDisabled();
    expect(screen.getByText('0/200')).toBeInTheDocument();

    await user.type(screen.getByLabelText(/요청 메시지/), '   ');
    await user.tab();
    expect(screen.getByText('요청 메시지를 입력해 주세요.')).toBeInTheDocument();
    expect(send).toBeDisabled();
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(0);
  });

  it('200자는 보내고 201자는 막는다. 글자 수는 앞뒤 공백을 뺀 값이다', async () => {
    const { user, calls } = await foundScreen();
    const box = screen.getByLabelText(/요청 메시지/);
    await user.click(box);
    await user.paste('가'.repeat(201));
    expect(screen.getByText('201/200')).toBeInTheDocument();
    expect(screen.getByText('요청 메시지는 1~200자로 입력해 주세요.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '요청 보내기' })).toBeDisabled();

    await user.clear(box);
    await user.paste(` ${'가'.repeat(200)} `);
    expect(screen.getByText('200/200')).toBeInTheDocument();
    const send = screen.getByRole('button', { name: '요청 보내기' });
    expect(send).toBeEnabled();
    await user.click(send);
    await waitFor(() => expect(push).toHaveBeenCalledWith('/sharing/sent'));
    const post = calls.find((c) => c.method === 'POST');
    expect(post?.body).toEqual({ sharerLoginId: 'kim01', message: '가'.repeat(200) });
  });

  it('checkMessage는 코드 포인트로 센다', () => {
    expect(checkMessage('😀'.repeat(200)).error).toBeUndefined();
    expect(checkMessage('😀'.repeat(201)).error).toBeDefined();
    expect(checkMessage('  a  ')).toEqual({ value: 'a', length: 1, error: undefined });
  });
});

describe('요청 제출', () => {
  it('성공하면 만료 시각 토스트를 띄우고 SCR-14로 이동한다', async () => {
    const user = userEvent.setup();
    targetServer();
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'kim01');
    await screen.findByText('김민호');
    await user.type(screen.getByLabelText(/요청 메시지/), '함께 보고 싶습니다');
    await user.click(screen.getByRole('button', { name: '요청 보내기' }));

    expect(
      await screen.findByText('공유 요청을 보냈습니다. 만료 시각 2027-03-17 10:00'),
    ).toBeInTheDocument();
    expect(push).toHaveBeenCalledWith('/sharing/sent');
  });

  it('AC-53 대기 중 요청이 있으면(409) 안내를 보이고 입력과 메시지를 유지한다', async () => {
    const user = userEvent.setup();
    targetServer((c) =>
      c.method === 'POST' ? problem(409, 'SHARE_REQUEST_ALREADY_PENDING') : undefined,
    );
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'kim01');
    await screen.findByText('김민호');
    await user.type(screen.getByLabelText(/요청 메시지/), '다시 요청');
    await user.click(screen.getByRole('button', { name: '요청 보내기' }));

    expect(
      await screen.findByText(
        '이 사용자에게 보낸 요청이 아직 응답을 기다리고 있습니다. 응답이 오거나 만료된 뒤 다시 요청할 수 있습니다.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/요청 메시지/)).toHaveValue('다시 요청');
    expect(screen.getByLabelText(/상대의 로그인 식별자/)).toHaveValue('kim01');
    expect(push).not.toHaveBeenCalled();
  });

  it('서버 message 필드 오류는 메시지 입력 아래에 보인다', async () => {
    const user = userEvent.setup();
    targetServer((c) =>
      c.method === 'POST'
        ? problem(422, 'VALIDATION_FAILED', [
            { field: 'message', code: 'LENGTH_OUT_OF_RANGE', params: { min: 1, max: 200 } },
          ])
        : undefined,
    );
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'kim01');
    await screen.findByText('김민호');
    await user.type(screen.getByLabelText(/요청 메시지/), '안녕');
    await user.click(screen.getByRole('button', { name: '요청 보내기' }));
    expect(await screen.findByText('1~200자로 입력해 주세요.')).toBeInTheDocument();
  });

  it('제출 중 429는 입력 아래(③)에 같은 문구를 보인다', async () => {
    const user = userEvent.setup();
    targetServer((c) => (c.method === 'POST' ? problem(429, 'RATE_LIMITED') : undefined));
    renderWithQuery(<SendRequestScreen />);
    await find(user, 'kim01');
    await screen.findByText('김민호');
    await user.type(screen.getByLabelText(/요청 메시지/), '안녕');
    await user.click(screen.getByRole('button', { name: '요청 보내기' }));
    expect(await screen.findByText('잠시 뒤 다시 시도해 주세요.')).toBeInTheDocument();
    expect(screen.getByLabelText(/요청 메시지/)).toHaveValue('안녕');
  });

  it('SCR-12는 모바일에서 세로, 넓은 화면에서 가로로 배치된다', () => {
    targetServer();
    const { container } = renderWithQuery(<SendRequestScreen />);
    const row = container.querySelector('form > div');
    expect(row).toHaveClass('flex-col', 'sm:flex-row');
    expect(screen.getByRole('heading', { name: '공유 요청 보내기' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '취소' })).toHaveAttribute('href', '/sharing/sent');
  });
});

const sentList = (pages: Record<string, ReturnType<typeof sentPage>>, extra?: Call[]) =>
  mockApi((c) => {
    extra?.push(c);
    if (c.method === 'GET' && c.path.startsWith('/share-requests/sent')) {
      const cursor = c.path.includes('cursor=') ? (c.path.split('cursor=')[1] ?? '') : '';
      return jsonResponse(200, pages[cursor]);
    }
    return problem(404, 'NOT_FOUND');
  });

describe('AC-55 보낸 요청 목록', () => {
  it('상대 표시 이름, 메시지, 상태, 만료 시각, 요청 시각이 글자로 보인다', async () => {
    sentList({
      '': sentPage([
        sentRequest(),
        sentRequest({
          id: 'r2',
          sharer: { displayName: '김민호', loginId: null, withdrawn: false },
          message: '2월 교육 일정도 함께 보고 싶습니다',
          status: 'APPROVED',
          requestedAt: '2027-02-01T19:00:00-05:00',
          expiresAt: '2027-02-08T19:00:00-05:00',
        }),
      ]),
    });
    renderWithQuery(<SentRequestsScreen />);

    const list = await screen.findByRole('list', { name: '보낸 요청' });
    const [pending, approved] = within(list).getAllByRole('listitem') as [HTMLElement, HTMLElement];
    expect(pending).toHaveTextContent('한도윤');
    expect(pending).toHaveTextContent('"디자인 마감 일정을 맞추려고 합니다"');
    expect(pending).toHaveTextContent('대기 중');
    // 서버가 준 오프셋의 현지 값을 그대로 표시한다
    expect(pending).toHaveTextContent('만료 2027-03-17 10:00');
    expect(pending).toHaveTextContent('요청 시각 2027-03-10 09:00');
    expect(within(pending).getByRole('button', { name: '한도윤 요청 취소' })).toBeInTheDocument();
    expect(approved).toHaveTextContent('김민호');
    expect(approved).toHaveTextContent('승인됨');
    expect(approved).not.toHaveTextContent('만료 2027');
    expect(within(approved).queryByRole('button')).not.toBeInTheDocument();
  });

  it('상태 다섯 가지를 글자로 쓰고 로그인 식별자는 보이지 않는다', async () => {
    sentList({
      '': sentPage(
        (['REJECTED', 'CANCELED', 'EXPIRED'] as const).map((status, i) =>
          sentRequest({ id: `s${i}`, status }),
        ),
      ),
    });
    renderWithQuery(<SentRequestsScreen />);
    await screen.findByText('거절됨');
    expect(screen.getByText('취소됨')).toBeInTheDocument();
    expect(screen.getByText('만료됨')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /요청 취소/ })).not.toBeInTheDocument();
  });

  it("탈퇴한 상대는 '탈퇴한 회원'으로, 지워진 메시지는 (삭제된 메시지)로 쓴다", async () => {
    sentList({
      '': sentPage([
        sentRequest({
          sharer: { displayName: null, loginId: null, withdrawn: true },
          status: 'CANCELED',
        }),
        sentRequest({ id: 'r9', message: '', status: 'REJECTED' }),
      ]),
    });
    renderWithQuery(<SentRequestsScreen />);
    expect(await screen.findByText('탈퇴한 회원')).toBeInTheDocument();
    expect(screen.getByText('(삭제된 메시지)')).toBeInTheDocument();
  });

  it('[ 더 보기 ]로 다음 쪽을 커서와 함께 이어 붙이고 마지막 쪽이면 사라진다', async () => {
    const user = userEvent.setup();
    const calls: Call[] = [];
    sentList(
      {
        '': sentPage([sentRequest()], 'c2'),
        c2: sentPage([sentRequest({ id: 'r2', status: 'APPROVED', message: '두 번째 쪽' })]),
      },
      calls,
    );
    renderWithQuery(<SentRequestsScreen />);
    await screen.findByText('"디자인 마감 일정을 맞추려고 합니다"');
    await user.click(screen.getByRole('button', { name: '더 보기' }));
    expect(await screen.findByText('"두 번째 쪽"')).toBeInTheDocument();
    expect(screen.getByText('"디자인 마감 일정을 맞추려고 합니다"')).toBeInTheDocument();
    expect(calls.map((c) => c.path)).toEqual([
      '/share-requests/sent',
      '/share-requests/sent?cursor=c2',
    ]);
    expect(screen.queryByRole('button', { name: '더 보기' })).not.toBeInTheDocument();
  });

  it('빈 상태는 안내와 + 공유 요청 이동을 보인다', async () => {
    sentList({ '': sentPage([]) });
    renderWithQuery(<SentRequestsScreen />);
    expect(await screen.findByText(/보낸 요청이 없습니다\./)).toBeInTheDocument();
    const links = screen.getAllByRole('link', { name: '+ 공유 요청' });
    expect(links).toHaveLength(2);
    links.forEach((l) => expect(l).toHaveAttribute('href', '/sharing/new'));
  });

  it('불러오기 실패는 다시 시도로 복구한다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi(() =>
      fail ? problem(500, 'INTERNAL_ERROR') : jsonResponse(200, sentPage([sentRequest()])),
    );
    renderWithQuery(<SentRequestsScreen />);
    expect(await screen.findByText('요청을 불러오지 못했습니다.')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText('한도윤')).toBeInTheDocument();
  });

  it('다음 쪽 실패는 목록을 남기고 다시 시도로 이어 불러온다', async () => {
    const user = userEvent.setup();
    let fail = true;
    mockApi((c) => {
      if (c.path.includes('cursor=c2')) {
        return fail
          ? problem(500, 'INTERNAL_ERROR')
          : jsonResponse(200, sentPage([sentRequest({ id: 'r2', message: '둘째' })]));
      }
      return jsonResponse(200, sentPage([sentRequest()], 'c2'));
    });
    renderWithQuery(<SentRequestsScreen />);
    await screen.findByText('한도윤');
    await user.click(screen.getByRole('button', { name: '더 보기' }));
    expect(await screen.findByText('요청을 불러오지 못했습니다.')).toBeInTheDocument();
    expect(screen.getByText('"디자인 마감 일정을 맞추려고 합니다"')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText('"둘째"')).toBeInTheDocument();
  });

  it('SCR-14는 모바일에서 세로, 넓은 화면에서 가로로 배치되고 공유 탭 머리가 있다', async () => {
    sentList({ '': sentPage([sentRequest()]) });
    renderWithQuery(<SentRequestsScreen />);
    const item = (await screen.findByRole('list', { name: '보낸 요청' })).firstElementChild;
    expect(item?.firstElementChild).toHaveClass('flex-col', 'sm:flex-row');
    const tabs = screen.getByRole('navigation', { name: '공유 하위 탭' });
    expect(tabs.parentElement).toHaveClass('flex-col', 'sm:flex-row');
    expect(screen.getByRole('heading', { name: '공유' })).toBeInTheDocument();
  });
});

describe('AC-56 요청 취소', () => {
  function cancelServer(cancelResponse: () => Response) {
    let requests = [sentRequest()];
    const calls = mockApi((c) => {
      if (c.method === 'POST' && c.path === '/share-requests/r1/cancellation') {
        const res = cancelResponse();
        if (res.ok) requests = [sentRequest({ status: 'CANCELED' })];
        return res;
      }
      return jsonResponse(200, sentPage(requests));
    });
    return calls;
  }

  it('확인 없이 즉시 취소하고 상태가 취소됨으로 바뀌며 토스트로 알린다', async () => {
    const user = userEvent.setup();
    const calls = cancelServer(() => jsonResponse(200, sentRequest({ status: 'CANCELED' })));
    renderWithQuery(<SentRequestsScreen />);
    await user.click(await screen.findByRole('button', { name: '한도윤 요청 취소' }));

    expect(await screen.findByText('요청을 취소했습니다.')).toBeInTheDocument();
    expect(await screen.findByText('취소됨')).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /요청 취소/ })).not.toBeInTheDocument();
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1);
  });

  it('이미 처리된 요청(409)이면 안내하고 목록을 갱신한다', async () => {
    const user = userEvent.setup();
    const calls = cancelServer(() => problem(409, 'SHARE_REQUEST_NOT_PENDING'));
    renderWithQuery(<SentRequestsScreen />);
    await user.click(await screen.findByRole('button', { name: '한도윤 요청 취소' }));
    expect(await screen.findByText('이미 처리된 요청입니다.')).toBeInTheDocument();
    await waitFor(() => expect(calls.filter((c) => c.method === 'GET')).toHaveLength(2));
  });
});

describe('공유 탭 머리와 시각 표시', () => {
  it('현재 탭만 aria-current이고 세 탭이 각 화면으로 이어진다', () => {
    renderWithQuery(<SharingTabs current="shares" />);
    expect(screen.getByRole('link', { name: '공유 관계' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('link', { name: '받은 요청' })).not.toHaveAttribute('aria-current');
    expect(screen.getByRole('link', { name: '받은 요청' })).toHaveAttribute(
      'href',
      '/sharing/received',
    );
    expect(screen.getByRole('link', { name: '보낸 요청' })).toHaveAttribute(
      'href',
      '/sharing/sent',
    );
    expect(screen.getByRole('link', { name: '공유 관계' })).toHaveAttribute(
      'href',
      '/sharing/shares',
    );
  });

  it('AC-62 오프셋 문자열의 현지 값을 변환 없이 표시 형식으로 바꾼다(일광 절약 시간 경계)', () => {
    expect(formatDateTime('2027-03-17T10:00:00-04:00')).toBe('2027-03-17 10:00');
    expect(formatDateTime('2027-03-10T09:00:00-05:00')).toBe('2027-03-10 09:00');
  });
});

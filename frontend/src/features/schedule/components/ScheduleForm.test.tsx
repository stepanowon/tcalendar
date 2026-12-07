// FE-14: SCR-10 일정 등록·수정 오버레이(UC-08, UC-09, FR-20, FR-23, EP-41, EP-43, EP-44)
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { clearSession } from '@/shared/api';
import {
  DEFAULT_CATEGORY_ID,
  SCHEDULE_ID,
  TRIP_CATEGORY_ID,
  detail,
  jsonResponse,
  loginAs,
  mockApi,
  newClient,
  problem,
  push,
  renderOverlay,
  replace,
  setSearch,
  type Call,
} from '../testkit';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

beforeEach(() => {
  loginAs();
  push.mockClear();
  replace.mockClear();
  setSearch('');
});
afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const saved = detail();
// 저장 요청만(EP-42·EP-45 검증 전용 호출은 제외)
const posts = (calls: Call[]) =>
  calls.filter(
    (c) => (c.method === 'POST' || c.method === 'PUT') && !c.path.endsWith('/validations'),
  );

function openCreate(extra = '') {
  setSearch(`schedule=new${extra}`);
  return renderOverlay();
}
const dialog = () => screen.getByRole('dialog', { name: '일정 등록' });
const field = (name: string) => within(dialog()).getByLabelText(new RegExp(`^${name}`));
const save = () => userEvent.click(screen.getByRole('button', { name: '저장' }));
const setValue = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } });

describe('SCR-10 표시와 NFR-04 입력 유지', () => {
  it('데스크톱 대화상자·모바일 전체 화면 시트로 같은 DOM이 CSS로 바뀐다', async () => {
    mockApi(() => undefined);
    openCreate();
    const d = await screen.findByRole('dialog', { name: '일정 등록' });
    expect(d).toHaveAttribute('aria-modal', 'true');
    // 좁은 화면: 전체 화면 시트(h-dvh), lg 이상: 가운데 대화상자(lg:h-auto, 모서리·너비 제한)
    expect(d.className).toContain('h-dvh');
    expect(d.className).toContain('lg:h-auto');
    expect(d.className).toContain('lg:rounded-lg');
    expect(d.className).toContain('lg:max-w-[35rem]');
    // 시간대 이름을 항상 보인다
    expect(within(d).getByText('시간대: Asia/Seoul')).toBeInTheDocument();
    // 버튼 줄은 본문 밖(아래 고정)이며 제목에 포커스가 간다
    expect(field('제목')).toHaveFocus();
  });

  it('화면 회전·크기 변경에도 같은 요소가 남고 입력이 유지된다', async () => {
    mockApi(() => undefined);
    openCreate();
    const d = await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.type(field('제목'), '헬스 PT');
    await userEvent.type(field('시작 시각'), '07:00');
    await userEvent.type(within(d).getByLabelText(/^메모/), '스쿼트');

    act(() => {
      window.innerWidth = 390;
      window.dispatchEvent(new Event('orientationchange'));
      window.dispatchEvent(new Event('resize'));
      window.innerWidth = 1280;
      window.dispatchEvent(new Event('resize'));
    });

    expect(screen.getByRole('dialog', { name: '일정 등록' })).toBe(d);
    expect(field('제목')).toHaveValue('헬스 PT');
    expect(field('시작 시각')).toHaveValue('07:00');
    expect(within(d).getByLabelText(/^메모/)).toHaveValue('스쿼트');
  });

  it('검색 파라미터가 없거나 알 수 없으면 열리지 않는다', () => {
    mockApi(() => undefined);
    setSearch('schedule=abc&edit=1');
    renderOverlay();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('일자·시각을 채워 열면 그 값으로 시작하고 종료 일자도 같다', async () => {
    mockApi(() => undefined);
    openCreate('&startDate=2027-03-05&startTime=09:30');
    await screen.findByRole('dialog', { name: '일정 등록' });
    expect(field('시작 일자')).toHaveValue('2027-03-05');
    expect(field('시작 시각')).toHaveValue('09:30');
    expect(field('종료 일자')).toHaveValue('2027-03-05');
    expect(field('종료 시각')).toHaveValue('');
  });

  it('일자를 채우지 않으면 회원 시간대의 오늘이 들어간다', async () => {
    mockApi(() => undefined);
    openCreate();
    await screen.findByRole('dialog', { name: '일정 등록' });
    expect(field('시작 일자')).toHaveValue(
      new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Seoul' }).format(new Date()),
    );
  });

  it('시작 일자를 바꾸면 따라온 종료 일자도 바뀌고, 더 늦게 고른 종료일은 둔다', async () => {
    mockApi(() => undefined);
    openCreate('&startDate=2027-03-05');
    await screen.findByRole('dialog', { name: '일정 등록' });
    setValue('시작 일자', '2027-03-07');
    expect(field('종료 일자')).toHaveValue('2027-03-07');
    setValue('종료 일자', '2027-03-10');
    setValue('시작 일자', '2027-03-08');
    expect(field('종료 일자')).toHaveValue('2027-03-10');
    setValue('시작 일자', '2027-03-12');
    expect(field('종료 일자')).toHaveValue('2027-03-12');
  });

  it('취소·Esc·닫기는 저장 없이 닫고 다른 검색 파라미터는 보존한다', async () => {
    const calls = mockApi(() => undefined);
    setSearch('view=month&schedule=new');
    renderOverlay();
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.click(screen.getByRole('button', { name: '취소' }));
    expect(replace).toHaveBeenLastCalledWith('/calendar?view=month');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    setSearch('schedule=new');
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.keyboard('{Escape}');
    expect(replace).toHaveBeenLastCalledWith('/calendar');
    expect(posts(calls)).toHaveLength(0);
  });
});

describe('[+ 일정] 연결(FR-20)', () => {
  it('상단 바 [+ 일정]을 누르면 지금 화면 위에 등록 폼이 열린다', async () => {
    mockApi(() => undefined);
    setSearch('view=month');
    renderOverlay();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '일정 등록' }));
    expect(push).toHaveBeenCalledWith('/calendar?view=month&schedule=new');
    expect(await screen.findByRole('dialog', { name: '일정 등록' })).toBeInTheDocument();
  });
});

describe('AC-18 카테고리 없이 저장하면 기본(BR-11)', () => {
  it('categoryId 없이 보내고, 닫기·토스트·관련 조회 무효화를 한다', async () => {
    const calls = mockApi((c) =>
      c.method === 'POST' && c.path === '/schedules' ? jsonResponse(201, saved) : undefined,
    );
    const client = newClient();
    client.setQueryData(['schedules', 'list'], { items: [] });
    client.setQueryData(['member', 'me'], { id: 'm' });
    setSearch('schedule=new&startDate=2027-03-01');
    const { unmount } = renderOverlay(client);
    unmount();
    const view = renderOverlay(client);
    expect(view.client).toBe(client);

    await screen.findByRole('dialog', { name: '일정 등록' });
    // 카테고리 선택은 '기본'을 보이지만 값을 고르지 않았다
    await waitFor(() => expect(field('카테고리')).toHaveValue(DEFAULT_CATEGORY_ID));
    await userEvent.type(field('제목'), '  헬스 PT  ');
    await save();

    await waitFor(() => expect(posts(calls)).toHaveLength(1));
    const [post] = posts(calls);
    expect(post).toMatchObject({ method: 'POST', path: '/schedules' });
    expect(post?.body).toEqual({
      title: '헬스 PT',
      memo: null,
      period: { startDate: '2027-03-01', startTime: null, endDate: '2027-03-01', endTime: null },
      recurrence: null,
    });
    expect(await screen.findByText('일정을 저장했습니다')).toBeInTheDocument();
    expect(replace).toHaveBeenCalledWith('/calendar');
    expect(client.getQueryState(['schedules', 'list'])?.isInvalidated).toBe(true);
    expect(client.getQueryState(['member', 'me'])?.isInvalidated).toBe(false);
  });

  it('카테고리를 고르면 categoryId를 보내고, 시각·메모도 싣는다', async () => {
    const calls = mockApi((c) => (c.method === 'POST' ? jsonResponse(201, saved) : undefined));
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('option', { name: '출장' });
    await userEvent.type(field('제목'), '출장 준비');
    await userEvent.selectOptions(field('카테고리'), TRIP_CATEGORY_ID);
    await userEvent.type(field('시작 시각'), '07:00');
    await userEvent.type(field('종료 시각'), '08:30');
    await userEvent.type(within(dialog()).getByLabelText(/^메모/), '준비물');
    await save();

    await waitFor(() => expect(posts(calls)).toHaveLength(1));
    expect(posts(calls)[0]?.body).toEqual({
      categoryId: TRIP_CATEGORY_ID,
      title: '출장 준비',
      memo: '준비물',
      period: {
        startDate: '2027-03-01',
        startTime: '07:00',
        endDate: '2027-03-01',
        endTime: '08:30',
      },
      recurrence: null,
    });
  });

  it('종일을 켜면 시각 입력이 숨겨지고 시각 없이 보낸다(시작 = 종료 시각 일정도 허용)', async () => {
    const calls = mockApi((c) => (c.method === 'POST' ? jsonResponse(201, saved) : undefined));
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.type(field('제목'), '휴가');
    await userEvent.type(field('시작 시각'), '10:00');
    await userEvent.click(within(dialog()).getByLabelText('시간 지정 안 함(종일)'));
    expect(within(dialog()).queryByLabelText(/^시작 시각/)).not.toBeInTheDocument();
    await save();
    await waitFor(() => expect(posts(calls)).toHaveLength(1));
    expect((posts(calls)[0]?.body as { period: unknown }).period).toEqual({
      startDate: '2027-03-01',
      startTime: null,
      endDate: '2027-03-01',
      endTime: null,
    });
  });
});

describe('입력 길이 경계(AC-18, BR-21)', () => {
  it('제목 100자·메모 1000자는 저장되고 글자 수가 보인다', async () => {
    const calls = mockApi((c) => (c.method === 'POST' ? jsonResponse(201, saved) : undefined));
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('dialog', { name: '일정 등록' });
    setValue('제목', '가'.repeat(100));
    fireEvent.change(within(dialog()).getByLabelText(/^메모/), {
      target: { value: '나'.repeat(1000) },
    });
    expect(within(dialog()).getByText('100/100')).toBeInTheDocument();
    expect(within(dialog()).getByText('1000/1000')).toBeInTheDocument();
    await save();
    await waitFor(() => expect(posts(calls)).toHaveLength(1));
  });

  it('제목 101자·메모 1001자·공백만 제목은 해당 입력 아래에 안내하고 저장하지 않는다', async () => {
    const calls = mockApi(() => undefined);
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('dialog', { name: '일정 등록' });
    setValue('제목', '가'.repeat(101));
    fireEvent.change(within(dialog()).getByLabelText(/^메모/), {
      target: { value: '나'.repeat(1001) },
    });
    await save();

    const title = field('제목');
    expect(title).toHaveAttribute('aria-invalid', 'true');
    expect(await screen.findAllByText('1~100자로 입력해 주세요.')).not.toHaveLength(0);
    expect(within(dialog()).getAllByText('1000자 이하로 입력해 주세요.').length).toBeGreaterThan(0);
    // 오류 2건이라 요약이 위에 있고 입력값은 그대로다
    expect(within(dialog()).getByText(/입력 내용을 확인해 주세요 \(2건\)/)).toBeInTheDocument();
    expect(title).toHaveValue('가'.repeat(101));
    expect(posts(calls)).toHaveLength(0);

    setValue('제목', '   ');
    await save();
    expect((await screen.findAllByText('제목을 입력해 주세요.')).length).toBeGreaterThan(0);
    expect(posts(calls)).toHaveLength(0);
  });
});

describe('AC-19 시간 입력 경계(NFR-51)', () => {
  it('시작 시간만 입력하면 종료 시각 입력 가까이에 안내하고 저장하지 않는다', async () => {
    const calls = mockApi(() => undefined);
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.type(field('제목'), '회의');
    await userEvent.type(field('시작 시각'), '10:00');
    await save();

    const end = field('종료 시각');
    const message = await screen.findByText('시작 시각과 종료 시각을 함께 입력해 주세요.');
    expect(end).toHaveAttribute('aria-invalid', 'true');
    expect(end.getAttribute('aria-describedby')).toBe(message.closest('p')?.id);
    expect(end).toHaveFocus();
    expect(field('시작 시각')).toHaveValue('10:00');
    expect(field('제목')).toHaveValue('회의');
    expect(posts(calls)).toHaveLength(0);
  });

  it('종료가 시작보다 앞서면 종료 일자 아래에 안내하고 저장하지 않는다', async () => {
    const calls = mockApi(() => undefined);
    openCreate('&startDate=2027-03-02');
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.type(field('제목'), '회의');
    setValue('종료 일자', '2027-03-01');
    await save();
    expect(await screen.findByText('종료가 시작보다 앞설 수 없습니다.')).toBeInTheDocument();
    expect(field('종료 일자')).toHaveAttribute('aria-invalid', 'true');
    expect(posts(calls)).toHaveLength(0);
  });

  it('10:00~10:00은 저장된다', async () => {
    const calls = mockApi((c) => (c.method === 'POST' ? jsonResponse(201, saved) : undefined));
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.type(field('제목'), '점검');
    await userEvent.type(field('시작 시각'), '10:00');
    await userEvent.type(field('종료 시각'), '10:00');
    await save();
    await waitFor(() => expect(posts(calls)).toHaveLength(1));
  });
});

describe('서버 오류 매핑(NFR-51)', () => {
  const fill = async () => {
    openCreate('&startDate=2027-03-01');
    await screen.findByRole('dialog', { name: '일정 등록' });
    await userEvent.type(field('제목'), '회의');
    await userEvent.type(field('시작 시각'), '10:00');
    await userEvent.type(field('종료 시각'), '11:00');
  };

  it('422 필드 오류를 해당 입력 아래에 보이고 요약·포커스·입력 유지를 한다', async () => {
    const calls = mockApi((c) =>
      c.method === 'POST'
        ? problem(422, 'VALIDATION_FAILED', [
            { field: 'title', code: 'LENGTH_OUT_OF_RANGE', params: { min: 1, max: 100 } },
            { field: 'period.endTime', code: 'TIME_PAIR_INCOMPLETE' },
            { field: 'categoryId', code: 'UNKNOWN_CATEGORY' },
          ])
        : undefined,
    );
    await fill();
    await save();

    expect(await screen.findByText('카테고리를 다시 선택해 주세요.')).toBeInTheDocument();
    expect(screen.getAllByText('1~100자로 입력해 주세요.').length).toBeGreaterThan(0);
    expect(field('종료 시각')).toHaveAttribute('aria-invalid', 'true');
    expect(within(dialog()).getByText(/\(3건\)/)).toBeInTheDocument();
    // 포커스는 폼 순서의 첫 오류(제목)로 간다
    expect(field('제목')).toHaveFocus();
    expect(field('종료 시각')).toHaveValue('11:00');
    expect(screen.getByRole('dialog', { name: '일정 등록' })).toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
    expect(posts(calls)).toHaveLength(1);
  });

  it('고친 뒤 다시 저장하면 이전 서버 오류가 사라지고 성공한다', async () => {
    let first = true;
    const calls = mockApi((c) => {
      if (c.method !== 'POST') return undefined;
      if (first) {
        first = false;
        return problem(422, 'VALIDATION_FAILED', [
          { field: 'period.startTime', code: 'FORMAT_INVALID' },
        ]);
      }
      return jsonResponse(201, saved);
    });
    await fill();
    await save();
    expect(await screen.findByText('형식을 확인해 주세요.')).toBeInTheDocument();
    await save();
    await waitFor(() => expect(replace).toHaveBeenCalledWith('/calendar'));
    expect(posts(calls)).toHaveLength(2);
  });

  it('반복 규칙 등 폼에 없는 필드 오류는 저장 줄 위 오류 안내에 보인다', async () => {
    mockApi((c) =>
      c.method === 'POST'
        ? problem(422, 'VALIDATION_FAILED', [
            { field: 'recurrence.weekdays', code: 'RECURRENCE_WEEKDAYS_INVALID' },
          ])
        : undefined,
    );
    await fill();
    await save();
    expect(await screen.findByRole('alert')).toHaveTextContent('반복 요일을 확인해 주세요.');
    expect(field('제목')).toHaveValue('회의');
  });

  it('네트워크 실패 등 필드 없는 오류는 오류 안내로 보이고 입력과 열린 상태를 유지한다', async () => {
    mockApi((c) => (c.method === 'POST' ? problem(500, 'INTERNAL_ERROR') : undefined));
    await fill();
    await save();
    expect(await screen.findByRole('alert')).toHaveTextContent('요청을 처리하지 못했습니다');
    expect(field('제목')).toHaveValue('회의');
    expect(screen.getByRole('button', { name: '저장' })).toBeEnabled();
  });

  it('저장 중에는 입력이 잠기고 저장 버튼이 [저장 중]이 된다', async () => {
    let release: (r: Response) => void = () => {};
    mockApi((c) => {
      if (c.method !== 'POST') return undefined;
      return new Promise<Response>((r) => (release = r));
    });
    await fill();
    await save();
    const button = await screen.findByRole('button', { name: '저장 중' });
    expect(button).toHaveAttribute('aria-disabled', 'true');
    expect(field('제목')).toHaveAttribute('readonly');
    expect(screen.getByRole('button', { name: '취소' })).toBeDisabled();
    release(jsonResponse(201, saved));
    await waitFor(() => expect(replace).toHaveBeenCalled());
  });
});

describe('수정 모드(UC-09, FR-23, EP-43, EP-44)', () => {
  const openEdit = () => {
    setSearch(`schedule=${SCHEDULE_ID}&edit=1`);
    return renderOverlay();
  };
  const editDialog = () => screen.findByRole('dialog', { name: '일정 수정' });

  it('불러오는 중을 보이고 기존 값을 채운 뒤 PUT으로 저장한다', async () => {
    const calls = mockApi((c) => {
      if (c.method === 'GET' && c.path === `/schedules/${SCHEDULE_ID}`) {
        return jsonResponse(200, detail());
      }
      if (c.method === 'PUT') return jsonResponse(200, detail({ title: '헬스 PT 2' }));
      return undefined;
    });
    openEdit();
    const d = await editDialog();
    expect(within(d).getByRole('status')).toHaveTextContent('불러오는 중');
    await waitFor(() => expect(within(d).getByLabelText(/^제목/)).toHaveValue('헬스 PT'));
    expect(within(d).getByLabelText('시작 시각')).toHaveValue('07:00');
    expect(within(d).getByLabelText('종료 시각')).toHaveValue('08:00');
    expect(within(d).getByLabelText(/^메모/)).toHaveValue('스쿼트');
    await waitFor(() => expect(within(d).getByLabelText('카테고리')).toHaveValue(TRIP_CATEGORY_ID));
    expect(screen.queryByText(messageRecurring)).not.toBeInTheDocument();

    fireEvent.change(within(d).getByLabelText(/^제목/), { target: { value: '헬스 PT 2' } });
    await save();
    await waitFor(() => expect(posts(calls)).toHaveLength(1));
    expect(posts(calls)[0]).toMatchObject({
      method: 'PUT',
      path: `/schedules/${SCHEDULE_ID}`,
      body: {
        categoryId: TRIP_CATEGORY_ID,
        title: '헬스 PT 2',
        memo: '스쿼트',
        period: {
          startDate: '2027-03-01',
          startTime: '07:00',
          endDate: '2027-03-01',
          endTime: '08:00',
        },
        recurrence: null,
      },
    });
    expect(await screen.findByText('일정을 저장했습니다')).toBeInTheDocument();
    expect(replace).toHaveBeenCalledWith('/calendar');
  });

  it('카테고리를 바꾸면 공유 범위 안내를 보인다', async () => {
    mockApi((c) =>
      c.method === 'GET' && c.path.startsWith('/schedules/')
        ? jsonResponse(200, detail())
        : undefined,
    );
    openEdit();
    const d = await editDialog();
    await within(d).findByRole('option', { name: '출장' });
    await waitFor(() => expect(within(d).getByLabelText(/^제목/)).toHaveValue('헬스 PT'));
    expect(within(d).queryByText(/바로 달라집니다/)).not.toBeInTheDocument();
    await userEvent.selectOptions(within(d).getByLabelText('카테고리'), DEFAULT_CATEGORY_ID);
    expect(
      within(d).getByText('공유 범위에 따라 상대에게 보이는지가 바로 달라집니다.'),
    ).toBeInTheDocument();
  });

  it('반복 일정은 전체 단위 수정 안내를 보이고 기존 반복 규칙을 그대로 보낸다', async () => {
    const recurrence = {
      frequency: 'WEEKLY' as const,
      weekdays: ['MON' as const, 'WED' as const],
      end: { type: 'NONE' as const, untilDate: null },
    };
    const calls = mockApi((c) => {
      if (c.method === 'GET' && c.path.startsWith('/schedules/')) {
        return jsonResponse(200, detail({ recurrence }));
      }
      if (c.method === 'PUT') return jsonResponse(200, detail({ recurrence }));
      return undefined;
    });
    openEdit();
    const d = await editDialog();
    expect(await within(d).findByText(messageRecurring)).toBeInTheDocument();
    await waitFor(() => expect(within(d).getByLabelText(/^제목/)).toHaveValue('헬스 PT'));
    await save();
    await waitFor(() => expect(posts(calls)).toHaveLength(1));
    expect((posts(calls)[0]?.body as { recurrence: unknown }).recurrence).toEqual(recurrence);
  });

  it('종일 일정은 종일을 켜고 일자만 채운다', async () => {
    mockApi((c) =>
      c.method === 'GET' && c.path.startsWith('/schedules/')
        ? jsonResponse(
            200,
            detail({
              period: {
                allDay: true,
                start: null,
                end: null,
                startDate: '2027-03-01',
                endDate: '2027-03-02',
              },
            }),
          )
        : undefined,
    );
    openEdit();
    const d = await editDialog();
    await waitFor(() => expect(within(d).getByLabelText(/^종료 일자/)).toHaveValue('2027-03-02'));
    expect(within(d).getByLabelText('시간 지정 안 함(종일)')).toBeChecked();
    expect(within(d).queryByLabelText('시작 시각')).not.toBeInTheDocument();
  });

  it('없는 일정·공유받은 일정은 같은 "찾을 수 없습니다"를 보인다', async () => {
    mockApi((c) =>
      c.method === 'GET' && c.path.startsWith('/schedules/')
        ? problem(404, 'SCHEDULE_NOT_FOUND')
        : undefined,
    );
    openEdit();
    const d = await editDialog();
    expect(await within(d).findByText('일정을 찾을 수 없습니다.')).toBeInTheDocument();
    expect(within(d).queryByLabelText(/^제목/)).not.toBeInTheDocument();
    await userEvent.click(within(d).getByRole('button', { name: '취소' }));
    expect(replace).toHaveBeenCalledWith('/calendar');
  });

  it('공유받은 일정(읽기 전용)이 오면 수정 폼을 열지 않는다', async () => {
    mockApi((c) =>
      c.method === 'GET' && c.path.startsWith('/schedules/')
        ? jsonResponse(200, detail({ access: 'SHARED_READ_ONLY' }))
        : undefined,
    );
    openEdit();
    const d = await editDialog();
    expect(await within(d).findByText('일정을 찾을 수 없습니다.')).toBeInTheDocument();
    expect(within(d).queryByRole('button', { name: '저장' })).not.toBeInTheDocument();
  });

  it('불러오기 실패는 오류와 [다시 시도]를 보이고 다시 시도하면 폼이 열린다', async () => {
    let fail = true;
    mockApi((c) => {
      if (c.method !== 'GET' || !c.path.startsWith('/schedules/')) return undefined;
      if (fail) return problem(500, 'INTERNAL_ERROR');
      return jsonResponse(200, detail());
    });
    openEdit();
    const d = await editDialog();
    expect(await within(d).findByRole('alert')).toHaveTextContent('일정을 불러오지 못했습니다.');
    fail = false;
    await userEvent.click(within(d).getByRole('button', { name: '다시 시도' }));
    await waitFor(() => expect(within(d).getByLabelText(/^제목/)).toHaveValue('헬스 PT'));
  });
});

const messageRecurring = '반복 일정은 전체 단위로만 수정합니다. 특정 회차만 바꿀 수 없습니다.';

describe('useScheduleFormNavigation', () => {
  it('수정 열기는 일정 id와 edit=1을 더한다', async () => {
    const { useScheduleFormNavigation } = await import('../hooks/useScheduleFormNavigation');
    const { renderHook } = await import('@testing-library/react');
    setSearch('view=week');
    const { result } = renderHook(() => useScheduleFormNavigation());
    result.current.openEdit(SCHEDULE_ID);
    expect(push).toHaveBeenCalledWith(`/calendar?view=week&schedule=${SCHEDULE_ID}&edit=1`);
    result.current.openCreate({ startDate: '2027-03-01', startTime: '07:00' });
    expect(push).toHaveBeenLastCalledWith(
      '/calendar?view=week&schedule=new&startDate=2027-03-01&startTime=07%3A00',
    );
  });
});

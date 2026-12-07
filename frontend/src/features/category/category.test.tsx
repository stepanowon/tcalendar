import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useState } from 'react';
import { CategoryManagement, CategorySelect, useCategories } from '.';
import type { Category, CategoryDeletionImpact } from './api/categoryApi';
import { cat, jsonResponse, mockApi, problem, renderWithQuery, type Call } from './testkit';
import { defaultExposureLine, shareImpactLine } from './labels';

afterEach(() => vi.unstubAllGlobals());

const DEFAULT = cat('c0', '기본', 1, true);
const TRIP = cat('c1', '출장', 2);
const EDU = cat('c2', '교육', 4);

/** 상태를 가진 가짜 서버. 변경 후 목록 조회에 반영된다. */
function fakeServer(initial: Category[], extra?: (c: Call) => Response | undefined) {
  let items = [...initial];
  return mockApi((c) => {
    const custom = extra?.(c);
    if (custom) return custom;
    if (c.method === 'GET' && c.path === '/categories') return jsonResponse(200, { items });
    if (c.method === 'POST' && c.path === '/categories') {
      const name = (c.body as { name: string }).name;
      const created = cat(`n${items.length}`, name);
      items = [...items, created];
      return jsonResponse(201, created);
    }
    if (c.method === 'PATCH') {
      const id = c.path.split('/')[2];
      const name = (c.body as { name: string }).name;
      items = items.map((i) => (i.id === id ? { ...i, name, initial: name.slice(0, 1) } : i));
      return jsonResponse(
        200,
        items.find((i) => i.id === id),
      );
    }
    if (c.method === 'DELETE') {
      const id = c.path.split('/')[2];
      items = items.filter((i) => i.id !== id);
      return jsonResponse(204);
    }
    return problem(404, 'NOT_FOUND');
  });
}

const impact = (over: Partial<CategoryDeletionImpact> = {}): CategoryDeletionImpact => ({
  categoryId: 'c2',
  name: '교육',
  movedScheduleCount: 4,
  shareImpacts: [],
  defaultCategorySharedWith: [],
  ...over,
});

const deletionImpactRoute = (body: CategoryDeletionImpact) => (c: Call) =>
  c.method === 'GET' && c.path.endsWith('/deletion-impact') ? jsonResponse(200, body) : undefined;

describe('AC-12 기본 카테고리 보호', () => {
  it("'기본' 행에는 수정·삭제 버튼이 없고 다른 행에는 있다", async () => {
    fakeServer([DEFAULT, TRIP]);
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('출장');

    expect(screen.queryByRole('button', { name: /기본/ })).not.toBeInTheDocument();
    expect(screen.getByText('이름 변경과 삭제를 할 수 없습니다')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '출장 이름 수정' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '출장 삭제' })).toBeInTheDocument();
    expect(screen.getByText('내 카테고리 (2)')).toBeInTheDocument();
    expect(screen.getByText('일정 2건')).toBeInTheDocument();
  });
});

describe('AC-13, AC-14, NFR-51 이름 추가 검증', () => {
  it("'Work' 중복 409는 이름 입력 아래에 안내하고 입력값을 유지한다", async () => {
    const user = userEvent.setup();
    const calls = fakeServer([DEFAULT], (c) =>
      c.method === 'POST'
        ? problem(409, 'CATEGORY_NAME_DUPLICATE', [
            { field: 'name', code: 'CATEGORY_NAME_DUPLICATE', params: { name: 'Work' } },
          ])
        : undefined,
    );
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('내 카테고리 (1)');

    const input = screen.getByLabelText('새 카테고리');
    await user.type(input, 'Work');
    await user.click(screen.getByRole('button', { name: '추가' }));

    const msg = await screen.findByText(
      "'Work'와 같은 이름의 카테고리가 이미 있습니다. 영문 대소문자는 구분하지 않습니다.",
    );
    expect(input).toHaveValue('Work');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input.getAttribute('aria-describedby')).toContain(msg.closest('p')!.id);
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1);
  });

  it('필드 오류 없이 코드만 온 409도 messageForError 문구로 이름 아래에 보인다', async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT], (c) =>
      c.method === 'POST' ? problem(409, 'CATEGORY_NAME_DUPLICATE') : undefined,
    );
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('내 카테고리 (1)');
    await user.type(screen.getByLabelText('새 카테고리'), 'work');
    await user.click(screen.getByRole('button', { name: '추가' }));
    expect(
      await screen.findByText(
        '같은 이름의 카테고리가 이미 있습니다. 영문 대소문자는 구분하지 않습니다.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('새 카테고리')).toHaveValue('work');
  });

  it('21자와 공백만은 서버를 부르지 않고 오류를 보인다', async () => {
    const user = userEvent.setup();
    const calls = fakeServer([DEFAULT]);
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('내 카테고리 (1)');
    const input = screen.getByLabelText('새 카테고리');

    await user.type(input, 'a'.repeat(21));
    expect(screen.getByText('21/20')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '추가' }));
    expect(await screen.findByText('카테고리 이름은 1~20자로 입력해 주세요.')).toBeInTheDocument();
    expect(input).toHaveValue('a'.repeat(21));

    await user.clear(input);
    await user.type(input, '   ');
    await user.click(screen.getByRole('button', { name: '추가' }));
    expect(await screen.findByText('이름을 입력해 주세요.')).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'POST')).toBe(false);
  });

  it('성공하면 앞뒤 공백을 제거해 보내고 입력을 비우며 목록을 갱신하고 토스트로 알린다', async () => {
    const user = userEvent.setup();
    const calls = fakeServer([DEFAULT]);
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('내 카테고리 (1)');
    const input = screen.getByLabelText('새 카테고리');

    await user.type(input, '  Study  {Enter}');
    expect(await screen.findByText('내 카테고리 (2)')).toBeInTheDocument();
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'Study' });
    expect(screen.getByText('Study')).toBeInTheDocument();
    expect(input).toHaveValue('');
    expect(screen.getByText('카테고리를 추가했습니다')).toBeInTheDocument();
  });

  it('이름 밖의 오류(429 등)는 토스트로 알리고 입력을 유지한다', async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT], (c) => (c.method === 'POST' ? problem(429, 'RATE_LIMITED') : undefined));
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('내 카테고리 (1)');
    await user.type(screen.getByLabelText('새 카테고리'), 'Gym');
    await user.click(screen.getByRole('button', { name: '추가' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.getByLabelText('새 카테고리')).toHaveValue('Gym');
  });
});

describe('AC-16, AC-17, Q-92, NFR-50 삭제 확인', () => {
  const requester = (displayName: string) => ({ displayName, loginId: null, withdrawn: false });

  it('영향 조회 후 대화상자에 일정 수와 공유 영향이 보이고, 확정하면 DELETE 후 목록을 갱신한다', async () => {
    const user = userEvent.setup();
    const calls = fakeServer(
      [DEFAULT, TRIP, EDU],
      deletionImpactRoute(
        impact({
          shareImpacts: [
            {
              shareId: 's1',
              requester: requester('이지수'),
              result: 'SCOPE_REDUCED',
              remainingScope: [{ id: 'c1', name: '출장', initial: '출' }],
            },
            {
              shareId: 's2',
              requester: requester('한도윤'),
              result: 'REVOKED',
              remainingScope: [],
            },
          ],
          defaultCategorySharedWith: [requester('이지수')],
        }),
      ),
    );
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('교육');

    await user.click(screen.getByRole('button', { name: '교육 삭제' }));
    const dialog = await screen.findByRole('dialog', { name: "'교육' 카테고리를 삭제할까요?" });
    const body = within(dialog);
    expect(await body.findByText("일정 4건이 '기본' 카테고리로 옮겨집니다.")).toBeInTheDocument();
    expect(body.getByText("이지수 님과의 공유 범위가 '출장'으로 줄어듭니다.")).toBeInTheDocument();
    expect(
      body.getByText('한도윤 님과의 공유는 범위가 비어 끝납니다(철회됨, 범위 소멸).'),
    ).toBeInTheDocument();
    expect(
      body.getByText(
        "'기본'이 이지수 님과의 공유 범위에 있어 옮겨진 일정이 이지수 님에게 보이게 됩니다.",
      ),
    ).toBeInTheDocument();
    expect(body.getByText('이 작업은 되돌릴 수 없습니다.')).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false);

    await user.click(body.getByRole('button', { name: '카테고리 삭제' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(calls.find((c) => c.method === 'DELETE')?.path).toBe('/categories/c2');
    expect(await screen.findByText('내 카테고리 (2)')).toBeInTheDocument();
    expect(screen.queryByText('교육')).not.toBeInTheDocument();
    expect(screen.getByText(/카테고리를 삭제했습니다/)).toBeInTheDocument();
  });

  it('취소하면 DELETE를 부르지 않고 목록이 그대로다', async () => {
    const user = userEvent.setup();
    const calls = fakeServer([DEFAULT, EDU], deletionImpactRoute(impact()));
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('교육');
    await user.click(screen.getByRole('button', { name: '교육 삭제' }));
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByText('이 작업은 되돌릴 수 없습니다.');
    await user.click(within(dialog).getByRole('button', { name: '취소' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false);
    expect(screen.getByText('교육')).toBeInTheDocument();
  });

  it('옮길 일정이 없으면 그렇게 안내한다', async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT, EDU], deletionImpactRoute(impact({ movedScheduleCount: 0 })));
    renderWithQuery(<CategoryManagement />);
    await user.click(await screen.findByRole('button', { name: '교육 삭제' }));
    expect(await screen.findByText('옮겨질 일정이 없습니다.')).toBeInTheDocument();
  });

  it('영향 조회가 실패하면 오류와 [다시 시도]를 보이고 확정 버튼은 없다', async () => {
    const user = userEvent.setup();
    let fail = true;
    const calls = fakeServer([DEFAULT, EDU], (c) => {
      if (c.path.endsWith('/deletion-impact')) {
        return fail ? problem(500, 'INTERNAL_ERROR') : jsonResponse(200, impact());
      }
      return undefined;
    });
    renderWithQuery(<CategoryManagement />);
    await user.click(await screen.findByRole('button', { name: '교육 삭제' }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('삭제 영향을 불러오지 못했습니다.')).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: '카테고리 삭제' })).not.toBeInTheDocument();

    fail = false;
    await user.click(within(dialog).getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByRole('button', { name: '카테고리 삭제' })).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false);
  });

  it('삭제 실패는 대화상자 안에 사유를 보이고 닫지 않는다', async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT, EDU], (c) => {
      if (c.method === 'DELETE') return problem(404, 'CATEGORY_NOT_FOUND');
      return deletionImpactRoute(impact())(c);
    });
    renderWithQuery(<CategoryManagement />);
    await user.click(await screen.findByRole('button', { name: '교육 삭제' }));
    await user.click(await screen.findByRole('button', { name: '카테고리 삭제' }));
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('카테고리를 찾을 수 없습니다.')).toBeInTheDocument();
  });

  it('공유 영향 문구: 받침·비한글·탈퇴 회원', () => {
    const base = { shareId: 's', result: 'SCOPE_REDUCED' as const };
    const who = { displayName: null, loginId: 'doyun', withdrawn: false };
    const scope = (...names: string[]) =>
      names.map((name, i) => ({ id: `${i}`, name, initial: 'x' }));
    expect(shareImpactLine({ ...base, requester: who, remainingScope: scope('Work') })).toBe(
      "doyun 님과의 공유 범위가 'Work'(으)로 줄어듭니다.",
    );
    expect(shareImpactLine({ ...base, requester: who, remainingScope: scope('가', '출장') })).toBe(
      "doyun 님과의 공유 범위가 '가', '출장'으로 줄어듭니다.",
    );
    expect(shareImpactLine({ ...base, requester: who, remainingScope: scope('개') })).toBe(
      "doyun 님과의 공유 범위가 '개'로 줄어듭니다.",
    );
    expect(defaultExposureLine({ displayName: null, loginId: null, withdrawn: true })).toContain(
      '탈퇴한 회원',
    );
    expect(defaultExposureLine({ displayName: null, loginId: null, withdrawn: false })).toContain(
      '알 수 없는 회원',
    );
  });
});

describe('FR-10 상태: 로딩·빈·오류', () => {
  it('불러오는 중에는 자리 표시를 보인다', () => {
    mockApi(() => new Promise<Response>(() => undefined));
    renderWithQuery(<CategoryManagement />);
    expect(screen.getByText('불러오는 중')).toBeInTheDocument();
  });

  it("'기본'만 있으면 안내를 보인다", async () => {
    fakeServer([DEFAULT]);
    renderWithQuery(<CategoryManagement />);
    expect(await screen.findByText('카테고리를 추가해 일정을 분류해 보세요.')).toBeInTheDocument();
  });

  it('불러오기 실패는 [다시 시도]로 복구하고 입력은 유지한다', async () => {
    const user = userEvent.setup();
    let fail = true;
    fakeServer([DEFAULT, TRIP], (c) =>
      c.method === 'GET' && c.path === '/categories' && fail
        ? problem(500, 'INTERNAL_ERROR')
        : undefined,
    );
    renderWithQuery(<CategoryManagement />);
    await user.type(screen.getByLabelText('새 카테고리'), 'abc');
    expect(await screen.findByText('카테고리를 불러오지 못했습니다.')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: '다시 시도' }));
    expect(await screen.findByText('출장')).toBeInTheDocument();
    expect(screen.getByLabelText('새 카테고리')).toHaveValue('abc');
  });
});

describe('AC-15 이름 수정', () => {
  it('수정하면 PATCH하고 목록·토스트가 갱신되며 수정 중에는 다른 행 조작이 막힌다', async () => {
    const user = userEvent.setup();
    const calls = fakeServer([DEFAULT, TRIP, EDU]);
    renderWithQuery(<CategoryManagement />);
    await screen.findByText('출장');

    await user.click(screen.getByRole('button', { name: '출장 이름 수정' }));
    expect(screen.getByRole('button', { name: '교육 삭제' })).toBeDisabled();
    expect(screen.getByRole('button', { name: '교육 이름 수정' })).toBeDisabled();
    const input = screen.getByLabelText('카테고리 이름');
    expect(input).toHaveValue('출장');
    await user.clear(input);
    await user.type(input, ' 해외출장 ');
    await user.click(screen.getByRole('button', { name: '저장' }));

    expect(await screen.findByText('해외출장')).toBeInTheDocument();
    expect(calls.find((c) => c.method === 'PATCH')).toMatchObject({
      path: '/categories/c1',
      body: { name: '해외출장' },
    });
    expect(screen.queryByLabelText('카테고리 이름')).not.toBeInTheDocument();
    expect(screen.getByText(/카테고리 이름을 수정했습니다/)).toBeInTheDocument();
  });

  it('중복이면 이름 아래에 안내하고 수정 모드와 입력을 유지한다', async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT, TRIP], (c) =>
      c.method === 'PATCH' ? problem(409, 'CATEGORY_NAME_DUPLICATE') : undefined,
    );
    renderWithQuery(<CategoryManagement />);
    await user.click(await screen.findByRole('button', { name: '출장 이름 수정' }));
    const input = screen.getByLabelText('카테고리 이름');
    await user.clear(input);
    await user.type(input, 'Work');
    await user.click(screen.getByRole('button', { name: '저장' }));
    expect(await screen.findByText(/같은 이름의 카테고리가 이미 있습니다/)).toBeInTheDocument();
    expect(input).toHaveValue('Work');
  });

  it('이름이 그대로면 서버를 부르지 않고, 취소하면 원래 모습으로 돌아간다', async () => {
    const user = userEvent.setup();
    const calls = fakeServer([DEFAULT, TRIP]);
    renderWithQuery(<CategoryManagement />);
    await user.click(await screen.findByRole('button', { name: '출장 이름 수정' }));
    await user.click(screen.getByRole('button', { name: '저장' }));
    await waitFor(() => expect(screen.queryByLabelText('카테고리 이름')).not.toBeInTheDocument());

    await user.click(screen.getByRole('button', { name: '출장 이름 수정' }));
    await user.click(screen.getByRole('button', { name: '취소' }));
    expect(screen.getByRole('button', { name: '출장 이름 수정' })).toBeInTheDocument();
    expect(calls.some((c) => c.method === 'PATCH')).toBe(false);
  });

  it('이름 밖의 오류는 토스트로 알린다', async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT, TRIP], (c) =>
      c.method === 'PATCH' ? problem(404, 'CATEGORY_NOT_FOUND') : undefined,
    );
    renderWithQuery(<CategoryManagement />);
    await user.click(await screen.findByRole('button', { name: '출장 이름 수정' }));
    const input = screen.getByLabelText('카테고리 이름');
    await user.type(input, '2');
    await user.click(screen.getByRole('button', { name: '저장' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('카테고리를 찾을 수 없습니다.');
  });
});

describe('FR-10 공개 진입점: CategorySelect, useCategories', () => {
  function Harness({ initial }: { initial?: string }) {
    const [value, setValue] = useState<string | undefined>(initial);
    return <CategorySelect value={value} onChange={setValue} />;
  }

  it("값이 없으면 '기본'이 선택돼 있고 선택을 바꿀 수 있다", async () => {
    const user = userEvent.setup();
    fakeServer([DEFAULT, TRIP]);
    renderWithQuery(<Harness />);
    const select = await screen.findByRole('combobox', { name: '카테고리' });
    await waitFor(() => expect(select).toBeEnabled());
    expect(select).toHaveValue('c0');
    expect(
      within(select)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['기본', '출장']);
    await user.selectOptions(select, '출장');
    expect(select).toHaveValue('c1');
  });

  it('주어진 값을 그대로 선택하고, 로딩 중에는 비활성이며, 오류를 보인다', async () => {
    fakeServer([DEFAULT, TRIP]);
    const { unmount } = renderWithQuery(<Harness initial="c1" />);
    expect(screen.getByRole('combobox')).toBeDisabled();
    await waitFor(() => expect(screen.getByRole('combobox')).toHaveValue('c1'));
    unmount();

    mockApi(() => problem(500, 'INTERNAL_ERROR'));
    renderWithQuery(
      <CategorySelect onChange={() => undefined} error="카테고리를 다시 선택해 주세요." />,
    );
    expect(await screen.findByRole('button', { name: '다시 시도' })).toBeInTheDocument();
    expect(screen.getByText('카테고리를 다시 선택해 주세요.')).toBeInTheDocument();
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-invalid', 'true');
  });

  it('useCategories는 목록을 돌려준다', async () => {
    fakeServer([DEFAULT, TRIP]);
    function Probe() {
      const { data } = useCategories();
      return <p>{data?.map((c) => c.name).join(',')}</p>;
    }
    renderWithQuery(<Probe />);
    expect(await screen.findByText('기본,출장')).toBeInTheDocument();
  });
});

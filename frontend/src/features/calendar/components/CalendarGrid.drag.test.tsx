// FE-20: 격자의 끌기 연결(안내 라벨, 끌기 중 표시, 터치 스크롤 멈춤). 라이브러리 설정은 가로채 연결만 시험한다.
import { act, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { DragContext, GridContext } from './gridOptions';

const captured: { ctx: GridContext | null } = { ctx: null };
vi.mock('./gridOptions', async (orig) => {
  const real = await orig<typeof import('./gridOptions')>();
  return {
    ...real,
    buildGridOptions: (ctx: GridContext) => {
      captured.ctx = ctx;
      return real.buildGridOptions(ctx);
    },
  };
});

import CalendarGrid from './CalendarGrid';

function setup() {
  const onMove = vi.fn();
  const { container } = render(
    <CalendarGrid
      view="week"
      date="2027-03-09"
      events={[]}
      isDesktop
      selectedDate={null}
      now={() => new Date(Date.UTC(2027, 2, 9, 9))}
      handlers={{
        onEventClick: vi.fn(),
        onDateClick: vi.fn(),
        onMore: vi.fn(),
        onHeaderDay: vi.fn(),
      }}
      onMove={onMove}
    />,
  );
  const drag = () => captured.ctx!.drag as DragContext;
  const root = () => container.querySelector('.tc-calendar') as HTMLElement;
  return { onMove, drag, root };
}

describe('CalendarGrid 끌기 연결', () => {
  it('놓기는 화면이 준 onMove로 간다', () => {
    const { onMove, drag } = setup();
    expect(drag().onMove).toBe(onMove);
  });

  it('Q157_끌기 중 안내 라벨이 낭독기에 읽히는 상태 영역에 보이고 끝나면 사라진다', () => {
    const { drag } = setup();
    act(() =>
      drag().onHint({
        blocked: false,
        text: '2027-03-09 10:00 ~ 11:00 로 이동합니다 (놓으면 바로 저장)',
      }),
    );
    expect(screen.getByRole('status')).toHaveTextContent('로 이동합니다');
    act(() => drag().onHint({ blocked: true, text: '여기에는 놓을 수 없습니다' }));
    expect(screen.getByText('여기에는 놓을 수 없습니다').closest('p')).toHaveAttribute(
      'data-blocked',
    );
    act(() => drag().onHint(null));
    expect(screen.getByRole('status')).toBeEmptyDOMElement();
  });

  it('AC30_끌기 중에는 격자에 표시가 붙고 터치 이동이 스크롤하지 않는다', () => {
    const { drag, root } = setup();
    const move = () => {
      const ev = new Event('touchmove', { bubbles: true, cancelable: true });
      document.body.dispatchEvent(ev);
      return ev.defaultPrevented;
    };
    expect(move()).toBe(false);
    act(() => drag().onActive(true));
    expect(root()).toHaveAttribute('data-dragging');
    expect(move()).toBe(true);
    act(() => drag().onActive(false));
    expect(root()).not.toHaveAttribute('data-dragging');
    expect(move()).toBe(false);
  });
});

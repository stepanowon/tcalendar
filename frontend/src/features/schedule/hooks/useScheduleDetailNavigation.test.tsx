// FE-16: 상세 오버레이 이동(Q-166, Q-303). 열 때는 push, 회차 이동·닫기는 replace다
import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { push, replace, setSearch } from '../navMock';
import { useScheduleDetailNavigation } from './useScheduleDetailNavigation';

vi.mock('next/navigation', async () => (await import('../navMock')).navMock);

const ID = '01890000-0000-7000-8000-000000000001';

beforeEach(() => {
  push.mockClear();
  replace.mockClear();
  setSearch('sharer=me');
});

describe('useScheduleDetailNavigation', () => {
  it('Q-303 open은 필터를 지키며 기록을 쌓고, moveTo·close는 같은 자리를 바꾼다', () => {
    const { result } = renderHook(() => useScheduleDetailNavigation());
    result.current.open({ id: ID, occurrence: '2027-01-04' });
    expect(push).toHaveBeenCalledTimes(1);
    const opened = new URL(push.mock.calls[0]![0], 'https://x').searchParams;
    expect(opened.get('sharer')).toBe('me');
    expect(opened.get('schedule')).toBe(ID);
    expect(opened.get('occurrence')).toBe('2027-01-04');

    result.current.moveTo({ id: ID, occurrence: '2027-01-11' });
    expect(new URL(replace.mock.calls[0]![0], 'https://x').searchParams.get('occurrence')).toBe(
      '2027-01-11',
    );

    result.current.close();
    const closed = new URL(replace.mock.calls[1]![0], 'https://x').searchParams;
    expect(closed.get('schedule')).toBeNull();
    expect(closed.get('occurrence')).toBeNull();
    expect(closed.get('sharer')).toBe('me');
  });
});

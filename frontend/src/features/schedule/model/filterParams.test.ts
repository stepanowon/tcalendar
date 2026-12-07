// FE-17: 필터 주소 파라미터 규칙(API 설계 2.6절, 와이어프레임 6.3절, NFR-04, Q-216, Q-303)
import { describe, expect, it } from 'vitest';
import {
  EMPTY_FILTER,
  clearFiltersHref,
  filterCount,
  filterHref,
  filterQuery,
  parseFilters,
  withoutIgnored,
} from './filterParams';

const parse = (search: string) => parseFilters(new URLSearchParams(search));
const ID = '0190f3a0-0000-7000-8000-0000000000aa';

describe('parseFilters', () => {
  it('NFR04_같은 이름 반복을 읽고 중복·빈 값·모르는 상태를 버린다', () => {
    const f = parse(
      `sharer=me&sharer=${ID}&sharer=me&sharer=&category=${ID}&status=OVERDUE&status=BOGUS&status=OVERDUE`,
    );
    expect(f).toEqual({ sharer: ['me', ID], category: [ID], status: ['OVERDUE'], period: null });
  });

  it('기간은 둘 다 올바르고 from<=to일 때만 읽는다', () => {
    expect(parse('from=2027-01-01&to=2027-01-31').period).toEqual({
      from: '2027-01-01',
      to: '2027-01-31',
    });
    expect(parse('from=2027-01-01').period).toBeNull();
    expect(parse('from=2027-02-30&to=2027-03-01').period).toBeNull();
    expect(parse('from=2027-02-01&to=2027-01-01').period).toBeNull();
  });
});

describe('filterCount / filterQuery', () => {
  it('Q164_선택한 값의 개수 합이고 0이면 비어 있다', () => {
    expect(filterCount(EMPTY_FILTER)).toBe(0);
    expect(filterCount(parse(`sharer=me&category=${ID}&status=COMPLETED&status=OVERDUE`))).toBe(4);
    expect(filterCount(parse('from=2027-01-01&to=2027-01-02'))).toBe(1);
  });

  it('조회 쿼리는 비어 있지 않은 종류만 배열로 준다', () => {
    expect(filterQuery(EMPTY_FILTER)).toEqual({});
    expect(
      filterQuery({
        sharer: ['me'],
        category: [],
        status: ['OVERDUE'],
        period: { from: 'a', to: 'b' },
      }),
    ).toEqual({ sharer: ['me'], status: ['OVERDUE'], from: 'a', to: 'b' });
  });
});

describe('filterHref', () => {
  it('Q303_오버레이·보기·정렬 파라미터를 보존하고 커서는 지운다', () => {
    const href = filterHref(
      '/schedules',
      `?schedule=${ID}&occurrence=2027-01-04&sort=startDesc&cursor=abc&status=COMPLETED&view=month`,
      { sharer: ['me'], category: [], status: ['OVERDUE', 'COMPLETED'] },
    );
    const p = new URL(href, 'http://x').searchParams;
    expect(p.get('schedule')).toBe(ID);
    expect(p.get('occurrence')).toBe('2027-01-04');
    expect(p.get('sort')).toBe('startDesc');
    expect(p.get('view')).toBe('month');
    expect(p.has('cursor')).toBe(false);
    expect(p.getAll('status')).toEqual(['OVERDUE', 'COMPLETED']);
    expect(p.getAll('sharer')).toEqual(['me']);
  });

  it('기간을 주지 않으면 있던 기간을 두고, null이면 푼다', () => {
    const search = 'from=2027-01-01&to=2027-01-31';
    const keep = filterHref('/schedules', search, { sharer: ['me'], category: [], status: [] });
    expect(keep).toContain('from=2027-01-01&to=2027-01-31');
    const drop = filterHref('/schedules', search, {
      sharer: [],
      category: [],
      status: [],
      period: null,
    });
    expect(drop).toBe('/schedules');
  });

  it('기간을 주면 바꾼다', () => {
    const href = filterHref('/schedules', '', {
      ...EMPTY_FILTER,
      period: { from: '2027-02-01', to: '2027-02-02' },
    });
    expect(href).toBe('/schedules?from=2027-02-01&to=2027-02-02');
  });

  it('clearFiltersHref는 필터만 비우고 나머지는 남긴다(와이어프레임 6.3절)', () => {
    expect(
      clearFiltersHref(
        '/schedules',
        `?sort=endAsc&sharer=me&from=2027-01-01&to=2027-01-02&schedule=new`,
      ),
    ).toBe('/schedules?sort=endAsc&schedule=new');
  });
});

describe('withoutIgnored', () => {
  const f = parse(`sharer=me&sharer=${ID}&category=${ID}`);

  it('Q216_뺀 값을 지우고 한 종류가 모두 빠지면 그 종류는 전체가 된다', () => {
    const next = withoutIgnored(f, { sharer: [ID], category: [ID] });
    expect(next).toEqual({ ...f, sharer: ['me'], category: [] });
  });

  it('지울 것이 없거나 알림이 없으면 같은 객체를 돌려준다', () => {
    expect(withoutIgnored(f, { sharer: [], category: [] })).toBe(f);
    expect(withoutIgnored(f, undefined)).toBe(f);
  });
});

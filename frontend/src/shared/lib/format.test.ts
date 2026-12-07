import { describe, expect, it } from 'vitest';

import { formatDate, formatTime } from './index';

// Date 입력은 실행 환경 현지 값으로 읽는다. 시험은 현지 생성자를 써서 어떤 TZ에서도 같다.
describe('FE-06 formatDate / formatTime (NFR-43, Q-91)', () => {
  describe('formatDate는 YYYY-MM-DD', () => {
    it.each([
      [new Date(2027, 0, 5, 0, 0), '2027-01-05'],
      [new Date(2027, 11, 31, 23, 59), '2027-12-31'],
      [new Date(2028, 1, 29, 12, 0), '2028-02-29'],
      [new Date(999, 2, 9, 12, 0), '0999-03-09'],
    ])('Date %#', (d, expected) => {
      expect(formatDate(d)).toBe(expected);
    });

    it.each([
      ['2027-03-09', '2027-03-09'],
      ['2027-03-09T10:00:00+09:00', '2027-03-09'],
      ['2027-03-09T23:59:00-08:00', '2027-03-09'],
      ['2027-03-09T23:59:00Z', '2027-03-09'],
    ])('문자열 %s는 변환 없이 적힌 값을 읽는다', (s, expected) => {
      expect(formatDate(s)).toBe(expected);
    });

    it.each(['', 'abc', '2027/03/09', '27-3-9'])('형식이 아니면 RangeError: %j', (s) => {
      expect(() => formatDate(s)).toThrow(RangeError);
    });
  });

  describe('formatTime은 24시간제 HH:mm', () => {
    it.each([
      [new Date(2027, 0, 5, 0, 0), '00:00'],
      [new Date(2027, 0, 5, 0, 5), '00:05'],
      [new Date(2027, 0, 5, 9, 7), '09:07'],
      [new Date(2027, 0, 5, 12, 0), '12:00'],
      [new Date(2027, 0, 5, 13, 30), '13:30'],
      [new Date(2027, 0, 5, 23, 59), '23:59'],
    ])('Date %#', (d, expected) => {
      expect(formatTime(d)).toBe(expected);
    });

    it.each([
      ['2027-03-09T00:00:00+09:00', '00:00'],
      ['2027-03-09T23:59:00-08:00', '23:59'],
      ['2027-03-09T09:05:30Z', '09:05'],
      ['2027-03-14T03:30:00-04:00', '03:30'],
      ['07:30', '07:30'],
      ['18:45:10', '18:45'],
    ])('문자열 %s', (s, expected) => {
      expect(formatTime(s)).toBe(expected);
    });

    it('오전·오후 표기를 쓰지 않는다', () => {
      for (let h = 0; h < 24; h++) {
        expect(formatTime(new Date(2027, 5, 1, h, 0))).toMatch(/^\d{2}:\d{2}$/);
      }
    });

    it.each(['', 'abc', '9:5', '오후 3시'])('형식이 아니면 RangeError: %j', (s) => {
      expect(() => formatTime(s)).toThrow(RangeError);
    });
  });
});

import { describe, expect, it } from 'vitest';

import { codePointLength } from './index';

describe('FE-06 완료 조건3 codePointLength (Q-85, NFR-43)', () => {
  it.each([
    ['빈 문자열', '', 0],
    ['ASCII', 'abc', 3],
    ['한글', '업무', 2],
    ['한글 음절 + 공백', '업 무', 3],
    ['이모지(서러게이트 쌍)는 1', '😀', 1],
    ['이모지 3개', '😀😀😀', 3],
    ['이모지 + 글자', 'a😀b', 3],
    ['결합 문자 e + U+0301은 2(UTF-16 길이도 2)', 'é', 2],
    ['결합 문자 + 서러게이트 혼합', '😀́', 2],
    ['ZWJ 가족 이모지는 구성 코드 포인트 5', '👨‍👩‍👧', 5],
    ['국기(지역 표시 기호 2개)', '🇰🇷', 2],
    ['U+10000 이상 한자', '𠮷', 1],
    ['조합형 한글 자모(NFD) 가', '가', 2],
  ])('%s', (_n, input, expected) => {
    expect(codePointLength(input)).toBe(expected);
  });

  it('UTF-16 길이와 달라지는 입력에서 코드 포인트로 센다', () => {
    const s = '😀'.repeat(50);
    expect(s.length).toBe(100);
    expect(codePointLength(s)).toBe(50);
  });

  it('짝 없는 서러게이트도 1개로 센다(예외 없음)', () => {
    expect(codePointLength('\ud83d')).toBe(1);
    expect(codePointLength('\ude00')).toBe(1);
    expect(codePointLength('a\ud83db')).toBe(3);
  });
});

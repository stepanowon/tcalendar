// 입력 길이는 유니코드 코드 포인트로 센다(Q-85, NFR-43). 결합 문자·ZWJ 조합은 구성 코드 포인트를 각각 센다.
// 앞뒤 공백 제거는 호출하는 쪽(스키마)이 한다.
export function codePointLength(s: string): number {
  return Array.from(s).length;
}

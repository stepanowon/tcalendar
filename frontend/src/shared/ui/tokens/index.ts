// 디자인 토큰의 TS 상수. 값은 tokens.css, theme.css와 같아야 한다 (스타일 가이드 5.2절, NFR-33).

/** 화면 폭 구간의 시작 폭(px). 태블릿은 768~1023, 데스크톱은 1024 이상(와이어프레임 4.3절). */
export const breakpoints = { tablet: 768, desktop: 1024 } as const;

/** 터치 대상 최소 크기(CSS px, NFR-33). */
export const touchTarget = 44;

// FE-04 완료 조건 1: 의미 토큰이 정의되고 HEX 색 값은 shared/ui/tokens 밖에 없다 (CODE-10, Q-299).
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { describe, expect, it } from 'vitest';
import { breakpoints, touchTarget } from './index';

const SRC = join(process.cwd(), 'src');
const TOKENS_DIR = join(SRC, 'shared', 'ui', 'tokens');
const STYLE_GUIDE = join(process.cwd(), '..', 'docs', '10-style-guide.md');

function walk(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, out);
    else out.push(p);
  }
  return out;
}

/** 스타일 가이드 3.2~3.5절 표에서 의미 색 토큰 이름을 읽는다. `a/-b` 표기는 마지막 마디를 바꾼 이름으로 푼다. */
function documentedColorTokens(): string[] {
  const md = readFileSync(STYLE_GUIDE, 'utf8').replace(/\r\n/g, '\n');
  const start = md.indexOf('### 3.2 의미 색 토큰');
  const end = md.indexOf('### 3.6 ');
  expect(start).toBeGreaterThan(-1);
  expect(end).toBeGreaterThan(start);
  const names = new Set<string>();
  for (const m of md.slice(start, end).matchAll(/`(color-[a-z0-9-]+(?:\/-[a-z0-9-]+)*)`/g)) {
    const [first, ...variants] = (m[1] ?? '').split('/');
    if (!first) continue;
    names.add(first);
    for (const v of variants) names.add(first.replace(/-[a-z0-9]+$/, '') + v);
  }
  // "`a` / `-b`" 표기(백틱 밖 슬래시)로 쓴 이름
  for (const m of md.slice(start, end).matchAll(/`(color-[a-z0-9-]+)` \/ `(-[a-z0-9-]+)`/g)) {
    const [, base, suffix] = m;
    if (!base || !suffix) continue;
    names.add(base);
    // 접미 -link-hover 는 공통 접두 color-text 에 붙는다
    const baseParts = base.split('-');
    const sufParts = suffix.slice(1).split('-');
    const cut = baseParts.findIndex((part, i) => i > 0 && part === sufParts[0]);
    // 겹치는 마디가 없으면(-active) 마지막 마디를 바꾼다
    const head = cut > 0 ? baseParts.slice(0, cut) : baseParts.slice(0, -1);
    names.add([...head, ...sufParts].join('-'));
  }
  return [...names].sort();
}

const tokenCss = walk(TOKENS_DIR)
  .filter((f) => f.endsWith('.css'))
  .map((f) => readFileSync(f, 'utf8'))
  .join('\n');

describe('FE-04 완료조건1 (CODE-10, Q-299) 의미 토큰', () => {
  const tokens = documentedColorTokens();

  it('스타일 가이드 표에서 의미 색 토큰을 충분히 읽는다', () => {
    expect(tokens).toContain('color-bg-surface');
    expect(tokens).toContain('color-text-primary');
    expect(tokens).toContain('color-event-own-border');
    expect(tokens).toContain('color-status-done-bg');
    expect(tokens).toContain('color-success-fg');
    expect(tokens.length).toBeGreaterThan(50);
  });

  it('문서의 모든 의미 색 토큰이 tokens CSS에 정의되어 있다', () => {
    const missing = tokens.filter((t) => !new RegExp(`--${t}[ ]*:`).test(tokenCss));
    expect(missing).toEqual([]);
  });

  it('의미 토큰은 팔레트를 var()로 가리킨다(HEX 직접 값 없음)', () => {
    const theme = readFileSync(join(TOKENS_DIR, 'theme.css'), 'utf8');
    const hexInTheme = theme.match(/--color-[a-z0-9-]+\s*:\s*#[0-9a-fA-F]{3,8}\b/g);
    expect(hexInTheme).toBeNull();
  });

  it('중단점과 터치 대상 상수가 문서 값과 같다', () => {
    expect(breakpoints).toEqual({ tablet: 768, desktop: 1024 });
    expect(touchTarget).toBe(44);
    expect(tokenCss).toMatch(/--breakpoint-md:\s*48rem/);
    expect(tokenCss).toMatch(/--breakpoint-lg:\s*64rem/);
  });
});

describe('FE-04 완료조건1 (CODE-10, Q-299) HEX 색 값 위치', () => {
  const HEX = /#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b/;

  it('shared/ui/tokens 밖의 ts·tsx·css 파일(시험 제외)에는 HEX 색 값이 없다', () => {
    const offenders: string[] = [];
    for (const file of walk(SRC)) {
      if (!/\.(ts|tsx|css)$/.test(file)) continue;
      if (/\.test\.(ts|tsx)$/.test(file)) continue;
      const rel = relative(SRC, file).split(sep).join('/');
      if (rel.startsWith('shared/ui/tokens/')) continue;
      if (rel.startsWith('shared/api/generated/')) continue;
      const lines = readFileSync(file, 'utf8').split(/\r?\n/);
      lines.forEach((line, i) => {
        // 문서 주석의 "#F7F8FA" 같은 설명은 값이 아니다. 주석 줄은 건너뛴다.
        if (/^\s*(\/\/|\/\*|\*)/.test(line)) return;
        if (HEX.test(line)) offenders.push(`${rel}:${i + 1}`);
      });
    }
    expect(offenders).toEqual([]);
  });

  it('tokens 디렉터리에는 팔레트 HEX가 실제로 있다(스캔이 비어 있지 않음)', () => {
    expect(HEX.test(tokenCss)).toBe(true);
  });
});

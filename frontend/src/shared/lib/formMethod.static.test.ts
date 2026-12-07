import { readdirSync, readFileSync } from 'node:fs';
import { join, relative, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

const SRC = resolve(process.cwd(), 'src');

function sourceFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name);
    if (e.isDirectory()) return sourceFiles(p);
    return /\.tsx$/.test(e.name) && !/\.test\.tsx$/.test(e.name) ? [p] : [];
  });
}

/** 각 `<form` 여는 태그(`>`까지)를 돌려준다 */
function formTags(code: string): string[] {
  const tags: string[] = [];
  const re = /<form\b/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(code))) tags.push(code.slice(m.index, code.indexOf('>', m.index) + 1));
  return tags;
}

describe('폼 제출 방식', () => {
  // E2E SC-01 3x: 하이드레이션 전에 제출하면 method가 없는 폼은 GET으로 제출되어
  // 비밀번호 같은 입력값이 URL 쿼리에 남는다. 모든 폼은 method="post"를 지정한다.
  it('모든 <form>은 method="post"를 지정한다', () => {
    const missing = sourceFiles(SRC).flatMap((f) =>
      formTags(readFileSync(f, 'utf8'))
        .filter((tag) => !/\bmethod="post"/.test(tag))
        .map(() => relative(SRC, f)),
    );
    expect(missing).toEqual([]);
  });

  it('검사 대상 폼이 실제로 있다', () => {
    const count = sourceFiles(SRC).reduce(
      (n, f) => n + formTags(readFileSync(f, 'utf8')).length,
      0,
    );
    expect(count).toBeGreaterThanOrEqual(10);
  });
});

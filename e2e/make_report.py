"""e2e/<vp>/results/*.json을 모아 e2e/<vp>/report.md를 만든다.

사용법: python e2e/make_report.py desktop|mobile
결과 JSON은 e2e/runner.js(Playwright MCP browser_run_code_unsafe)가 묶음마다 저장한다.
수동 판정과 결함 설명은 e2e/findings.json에서 읽는다(없으면 생략).
"""
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
VP = sys.argv[1]
OUT = ROOT / 'e2e' / VP
GROUP_ORDER = ['core', 'member', 'category', 'schedule', 'view', 'sharing']
VP_DESC = {
    'desktop': '데스크톱 1440×900, 마우스(Chromium)',
    'mobile': '모바일 375×812, deviceScaleFactor 2, 터치(isMobile, hasTouch, Chromium)',
}

titles = {}
for line in (ROOT / 'docs' / '3-user-scenario.md').read_text(encoding='utf-8').splitlines():
    m = re.match(r'^#{3,4} (SC-\d\d) (.+)$', line)
    if m:
        titles[m.group(1)] = m.group(2).strip()

runs = []
for g in GROUP_ORDER:
    f = OUT / 'results' / f'{g}.json'
    if f.exists():
        runs.append(json.loads(f.read_text(encoding='utf-8')))

findings = {}
ff = ROOT / 'e2e' / 'findings.json'
if ff.exists():
    findings = json.loads(ff.read_text(encoding='utf-8'))

rows = [dict(r, group=run['group']) for run in runs for r in run['results']]
order = sorted({r['sc'] for r in rows}, key=lambda s: int(s[3:]))
count = lambda rs, k: sum(1 for r in rs if r['result'] == k)
esc = lambda s: str(s or '').replace('|', '\\|').replace('\n', ' ')
total = len(rows)
P, F, S = count(rows, 'PASS'), count(rows, 'FAIL'), count(rows, 'SKIP')

L = []
L.append(f'# E2E 테스트 결과 보고서 ({VP})')
L.append('')
L.append('| 항목 | 내용 |')
L.append('|---|---|')
L.append(f'| 대상 | TCalendar 개발 환경 https://localhost:9443 (`deploy/local/dev.ps1`로 호스트에 직접 띄운 구성: PostgreSQL 18·Go·Next.js 개발 서버·Caddy·Mailpit, 메일은 Mailpit) |')
L.append(f'| 기준 문서 | docs/3-user-scenario.md v0.3 (SC-01 ~ SC-63) |')
L.append(f'| 도구 | Playwright MCP `browser_run_code_unsafe` + `e2e/runner.js` |')
L.append(f'| 화면 | {VP_DESC[VP]} |')
L.append(f'| 실행 | ' + ', '.join(f"{r['group']}({r['seconds']}초, 접미사 {r.get('suffix', '')})" for r in runs) + ' |')
L.append(f'| 실행 완료 시각 | ' + (max(r.get('finishedAt', '') for r in runs) if runs else '-') + ' (UTC) |')
L.append(f'| 결과 | 전체 {total}단계: **통과 {P}**, **실패 {F}**, 실행 안 함 {S} |')
L.append('')

L.append('## 1. 요약')
L.append('')
L.append('| 시나리오 | 제목 | 통과 | 실패 | 실행 안 함 |')
L.append('|---|---|---:|---:|---:|')
for sc in order:
    rs = [r for r in rows if r['sc'] == sc]
    L.append(f"| [{sc}](#{sc.lower()}) | {esc(titles.get(sc, ''))} | {count(rs, 'PASS')} | {count(rs, 'FAIL')} | {count(rs, 'SKIP')} |")
L.append('')

common = findings.get('common', [])
own = findings.get(VP, [])
if common or own:
    L.append('## 2. 발견한 결함과 확인 사항')
    L.append('')
    for i, d in enumerate(common + own, 1):
        L.append(f"### 2.{i} [{d['severity']}] {d['title']}")
        L.append('')
        for k in ('status', 'where', 'repro', 'actual', 'expected', 'cause', 'suggestion'):
            if d.get(k):
                label = {'status': '상태', 'where': '관련', 'repro': '재현', 'actual': '실제', 'expected': '기대', 'cause': '원인', 'suggestion': '제안'}[k]
                L.append(f'- **{label}**: {d[k]}')
        for s in d.get('shots', []):
            L.append('')
            L.append(f'![{s}](screenshots/{s})')
        L.append('')

L.append('## 3. 시나리오별 결과')
L.append('')
L.append('판정: PASS 통과, FAIL 실패, SKIP 실행 안 함(사유는 비고). 단계 번호는 시나리오 문서의 단계·예외 번호다.')
L.append('')
for sc in order:
    rs = [r for r in rows if r['sc'] == sc]
    L.append(f'### {sc}')
    L.append('')
    L.append(f"**{esc(titles.get(sc, ''))}** · 묶음 `{rs[0]['group']}`")
    L.append('')
    L.append('| 단계 | 기대 결과 | 판정 | 비고 |')
    L.append('|---|---|---|---|')
    for r in rs:
        mark = {'PASS': '✅ PASS', 'FAIL': '❌ FAIL', 'SKIP': '⏭ SKIP'}[r['result']]
        L.append(f"| {esc(r['step'])} | {esc(r['expect'])} | {mark} | {esc(r['note'])[:300]} |")
    L.append('')
    shots = [s.strip() for r in rs for s in (r.get('shot') or '').split(',') if s.strip()]
    if shots:
        L.append('<details open><summary>스크린샷</summary>')
        L.append('')
        for s in shots:
            step = next(r['step'] for r in rs if s in (r.get('shot') or ''))
            L.append(f'**{esc(step)}** — `{s}`')
            L.append('')
            L.append(f'<img src="screenshots/{s}" alt="{s}" width="{360 if VP == "mobile" else 720}">')
            L.append('')
        L.append('</details>')
        L.append('')

L.append('## 4. 실행하지 않은 범위와 한계')
L.append('')
for t in findings.get('limits', []):
    L.append(f'- {t}')
L.append('')

(OUT / 'report.md').write_text('\n'.join(L) + '\n', encoding='utf-8')
print(f'{VP}: {total} steps, PASS {P}, FAIL {F}, SKIP {S} -> {OUT / "report.md"}')

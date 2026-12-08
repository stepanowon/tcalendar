async (page) => {
  // TCalendar 사용자 시나리오 E2E (docs/3-user-scenario.md). Playwright MCP browser_run_code_unsafe로 실행한다.
  // 실행 방법: MCP 페이지를 about:blank#<desktop|mobile>:<묶음>:<접미사>로 연 뒤 이 파일을 실행한다.
  const [VP, GROUP, SFX] = decodeURIComponent(new URL(page.url()).hash.slice(1)).split(':');
  const O = 'https://localhost:9443';
  const MP = 'http://127.0.0.1:8025';
  const SHOTS = `D:/dev/workspace/ai/tcalendar/e2e/${VP}/screenshots/`;
  const browser = page.context().browser();
  const H = { Origin: O, 'X-TCalendar-CSRF': '1' };
  const PW = 'Strong#Pass123';
  const VIEW = {
    desktop: { viewport: { width: 1440, height: 900 } },
    mobile: { viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
  }[VP];
  const results = [];
  let cur = '';
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const lid = (base) => `${base}_${VP[0]}${SFX}`.slice(0, 20);
  const mailOf = (loginId) => `${loginId}@example.com`;

  // ---------- 기록 ----------
  function rec(step, expect, result, note = '', shot = '') {
    results.push({ sc: cur, step, expect, result, note: String(note).replace(/\s+/g, ' ').slice(0, 400), shot });
  }
  async function shot(p, name, opts = {}) {
    const f = `${cur}_${name}.png`;
    await p.screenshot({ path: SHOTS + f, fullPage: !!opts.full });
    return f;
  }
  async function check(step, expect, fn) {
    try {
      const r = await fn();
      if (r && typeof r === 'object' && 'ok' in r) rec(step, expect, r.ok === null ? 'SKIP' : r.ok ? 'PASS' : 'FAIL', r.note, r.shot);
      else rec(step, expect, r ? 'PASS' : 'FAIL');
    } catch (e) {
      rec(step, expect, 'FAIL', '예외: ' + String(e.message || e).split('\n')[0]);
    }
  }
  const skip = (step, expect, why) => rec(step, expect, 'SKIP', why);
  const text = async (p, sel = 'body') => (await p.locator(sel).first().innerText()).replace(/\s+/g, ' ');

  // ---------- 사용자·메일 ----------
  async function newUser(tz) {
    const ctx = await browser.newContext({ ignoreHTTPSErrors: true, timezoneId: tz, locale: 'ko-KR', ...VIEW });
    const p = await ctx.newPage();
    return { ctx, p, tz };
  }
  async function mailText(to, re, { after = 0 } = {}) {
    for (let i = 0; i < 25; i++) {
      await sleep(800);
      const s = await (await page.context().request.get(`${MP}/api/v1/search?query=${encodeURIComponent('to:"' + to + '"')}`)).json();
      for (const m of s.messages || []) {
        if (after && Date.parse(m.Created) < after) continue;
        const d = await (await page.context().request.get(`${MP}/api/v1/message/${m.ID}`)).json();
        const mm = (d.Text || '').match(re);
        if (mm) return { value: mm[1] ?? mm[0], subject: d.Subject, text: d.Text };
      }
    }
    return null;
  }
  const VERIFY_LINK = /(https:\/\/localhost:9443\/verify-email#[A-Za-z0-9_-]+)/;
  const RESET_LINK = /(https:\/\/localhost:9443\/reset-password#[A-Za-z0-9_-]+)/;
  const CHANGE_LINK = /(https:\/\/localhost:9443\/verify-email-change#[A-Za-z0-9_-]+)/;

  async function api(u, method, path, data) {
    const r = await u.ctx.request.fetch(O + '/api/v1' + path, { method, headers: { ...H, ...(u.A || {}) }, data });
    let body = null;
    try { body = await r.json(); } catch { /* 빈 본문 */ }
    return { status: r.status(), body };
  }
  async function token(u) {
    const r = await api(u, 'POST', '/auth/sessions/current/refresh');
    u.A = { Authorization: 'Bearer ' + r.body.accessToken };
  }
  /** API로 가입·인증하고 화면으로 로그인한다(화면 흐름을 시험하지 않는 준비 단계). */
  async function quickUser(base, name, tz) {
    const u = await newUser(tz);
    u.loginId = lid(base); u.email = mailOf(u.loginId); u.name = name;
    await api(u, 'POST', '/signups', { loginId: u.loginId, email: u.email, password: PW, displayName: name, timeZone: tz });
    const m = await mailText(u.email, /verify-email#([A-Za-z0-9_-]+)/);
    await api(u, 'POST', '/signups/verifications', { token: m.value });
    await loginUI(u);
    await token(u);
    return u;
  }
  /** React 하이드레이션이 끝날 때까지 기다린다(실제 사용자가 화면이 반응한 뒤 조작하는 상황). */
  async function hydrated(p) {
    await p.waitForFunction(() => { const b = document.querySelector('button, form, a'); return !!b && Object.keys(b).some((k) => k.startsWith('__react')); }, null, { timeout: 15000 }).catch(() => {});
  }
  async function loginUI(u, pw = PW) {
    await u.p.goto(O + '/login');
    await hydrated(u.p);
    await u.p.getByLabel('로그인 식별자').fill(u.loginId);
    await u.p.getByLabel(/^비밀번호/).first().fill(pw);
    await u.p.getByRole('button', { name: '로그인', exact: true }).click();
    await u.p.waitForURL(/\/calendar/, { timeout: 10000 });
    await u.p.waitForTimeout(1500);
  }
  async function categoryId(u, name) {
    const r = await api(u, 'GET', '/categories');
    return r.body.items.find((c) => c.name === name)?.id;
  }
  async function addSchedule(u, data) {
    const r = await api(u, 'POST', '/schedules', data);
    if (r.status !== 201 && r.status !== 200) throw new Error('일정 등록 실패 ' + r.status + ' ' + JSON.stringify(r.body).slice(0, 200));
    return r.body;
  }
  const timed = (d1, t1, d2, t2) => ({ allDay: false, startDate: d1, startTime: t1, endDate: d2, endTime: t2 });
  const allDay = (d1, d2) => ({ allDay: true, startDate: d1, startTime: null, endDate: d2, endTime: null });
  async function goto(u, path) {
    await u.p.goto('about:blank');
    await u.p.goto(O + path);
    await hydrated(u.p);
    await u.p.waitForTimeout(1500);
  }
  async function srTexts(u) {
    return (await u.p.locator('.sr-only').allInnerTexts()).filter(Boolean);
  }
  async function openFilter(u) {
    // 모바일·접힌 데스크톱은 [필터 (n)] 시트, 데스크톱은 항상 보이는 패널(와이어프레임 6.3절)
    const btn = u.p.getByRole('button', { name: /^필터 \(/ });
    if (await btn.count()) { await btn.first().click(); await u.p.waitForTimeout(600); return true; }
    return false;
  }
  async function closeFilter(u) {
    const done = u.p.getByRole('dialog').getByRole('button', { name: /^(결과 보기|닫기|적용|완료)$/ });
    if (await done.count()) { await done.first().click(); await u.p.waitForTimeout(600); }
    else await u.p.keyboard.press('Escape');
  }
  async function filterCheck(u, label) {
    const scope = (await u.p.getByRole('dialog').count()) ? u.p.getByRole('dialog') : u.p;
    await scope.getByRole('checkbox', { name: label, exact: true }).first().click();
    await u.p.waitForTimeout(1200);
  }
  async function noHScroll(u) {
    return u.p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1);
  }
  async function fillForm(p, f) {
    const d = p.getByRole('dialog');
    if (f.title !== undefined) await d.getByLabel('제목').fill(f.title);
    if (f.category) await d.getByLabel('카테고리').selectOption({ label: f.category });
    if (f.allDay) await d.getByLabel('시간 지정 안 함(종일)').check();
    if (f.startDate) await d.getByLabel('시작 일자').fill(f.startDate);
    if (f.startTime !== undefined) await d.getByLabel('시작 시각').fill(f.startTime);
    if (f.endDate) await d.getByLabel('종료 일자').fill(f.endDate);
    if (f.endTime !== undefined) await d.getByLabel('종료 시각').fill(f.endTime);
    if (f.memo !== undefined) await d.getByLabel('메모').fill(f.memo);
    if (f.recurrence) await d.getByLabel('반복', { exact: true }).selectOption({ label: f.recurrence });
    for (const w of f.weekdays || []) await d.getByRole('checkbox', { name: new RegExp('^' + w) }).check();
    if (f.untilDate) { await d.getByRole('radio', { name: '종료일' }).check(); await d.getByLabel('반복 종료일').fill(f.untilDate); }
  }
  async function openCreate(u, path = '/calendar?view=month&date=2027-01-04') {
    await goto(u, path);
    await u.p.getByRole('button', { name: /^(\+ )?일정 등록$/ }).first().click();
    await u.p.getByRole('dialog').getByLabel('제목').waitFor({ timeout: 8000 });
  }
  async function saveForm(u) {
    await u.p.getByRole('dialog').getByRole('button', { name: '저장', exact: true }).click();
    await u.p.waitForTimeout(2000);
  }

  // =====================================================================
  // 묶음: core (SC-01, SC-02, SC-03, SC-51)
  // =====================================================================
  async function core() {
    // ---------------- SC-01 ----------------
    cur = 'SC-01';
    const minho = await newUser('Asia/Seoul');
    minho.loginId = lid('minho'); minho.email = mailOf(minho.loginId); minho.name = '김민호';
    await check('1a 입력 오류', '표시 이름 31자·비밀번호 7자는 입력 옆에 규칙을 안내하고 값을 유지한 채 거부', async () => {
      await goto(minho, '/signup');
      await minho.p.getByLabel('로그인 식별자').fill(minho.loginId);
      await minho.p.getByLabel('이메일').fill(minho.email);
      await minho.p.getByLabel(/^비밀번호/).first().fill('abc1234');
      await minho.p.getByLabel('표시 이름').fill('가'.repeat(31));
      await minho.p.getByRole('button', { name: '가입하기' }).click();
      await minho.p.waitForTimeout(1200);
      const t = await text(minho.p, 'main');
      const kept = (await minho.p.getByLabel('표시 이름').inputValue()).length === 31;
      const s = await shot(minho.p, 'signup_invalid');
      return { ok: /비밀번호/.test(t) && /표시 이름/.test(t) && kept && /\/signup/.test(minho.p.url()), note: t.slice(0, 200), shot: s };
    });
    await check('1 가입', '인증 대기 가입을 만들고 "인증 메일을 보냈습니다"와 입력한 이메일, 다시 가입 안내를 보인다', async () => {
      await minho.p.getByLabel(/^비밀번호/).first().fill(PW);
      await minho.p.getByLabel('표시 이름').fill('김민호');
      const s1 = await shot(minho.p, 'signup_filled');
      await minho.p.getByRole('button', { name: '가입하기' }).click();
      await minho.p.waitForTimeout(2000);
      const t = await text(minho.p, 'main');
      const s = await shot(minho.p, 'signup_sent');
      return { ok: /인증 메일을 보냈습니다/.test(t) && t.includes(minho.email), note: t.slice(0, 220), shot: `${s1}, ${s}` };
    });
    await check('1b 식별자 중복', '이미 쓰는 식별자는 사용할 수 없다고 안내', async () => {
      const other = await newUser('Asia/Seoul');
      await goto(other, '/signup');
      await other.p.getByLabel('로그인 식별자').fill(minho.loginId);
      await other.p.getByLabel('이메일').fill('dup_' + minho.email);
      await other.p.getByLabel(/^비밀번호/).first().fill(PW);
      await other.p.getByLabel('표시 이름').fill('다른사람');
      await other.p.getByRole('button', { name: '가입하기' }).click();
      await other.p.waitForTimeout(1500);
      const t = await text(other.p, 'main');
      const s = await shot(other.p, 'signup_duplicate_id');
      await other.ctx.close();
      return { ok: /사용할 수 없/.test(t), note: t.slice(0, 200), shot: s };
    });
    await check('2 인증 링크', '링크를 열면 활성 회원이 되고 인증 완료를 안내하며 로그인 화면으로 간다(자동 로그인 없음)', async () => {
      const m = await mailText(minho.email, VERIFY_LINK);
      if (!m) return { ok: false, note: '인증 메일을 찾지 못함' };
      await minho.p.goto(m.value);
      await minho.p.waitForTimeout(3000);
      const t = await text(minho.p, 'main');
      const s = await shot(minho.p, 'verify_done');
      return { ok: /인증/.test(t) && /\/login|verify-email/.test(minho.p.url()), note: `메일 제목: ${m.subject} / 화면: ${t.slice(0, 150)} / URL ${minho.p.url()}`, shot: s };
    });
    await check('3x 하이드레이션 전 제출(결함 1 회귀 확인)', '화면이 막 열린 직후 로그인을 눌러도 비밀번호가 주소(URL)에 남지 않는다', async () => {
      const u = await newUser('Asia/Seoul');
      await u.p.goto(O + '/login');
      await u.p.getByLabel('로그인 식별자').fill(minho.loginId);
      await u.p.getByLabel(/^비밀번호/).first().fill('Dummy#Pass1');
      await u.p.getByRole('button', { name: '로그인', exact: true }).click();
      await u.p.waitForTimeout(2500);
      const url = u.p.url();
      const sh = await shot(u.p, 'prehydration_password_in_url');
      await u.ctx.close();
      return { ok: !/password=/.test(url), note: '제출 뒤 URL: ' + url.replace(/password=[^&]*/, 'password=***(평문 노출)'), shot: sh };
    });
    await check('3 로그인', '로그인하면 캘린더를 연다', async () => {
      await loginUI(minho);
      await token(minho);
      const s = await shot(minho.p, 'login_calendar');
      return { ok: /\/calendar/.test(minho.p.url()), shot: s };
    });
    await check('4 카테고리', "'기본'만 있고 삭제·이름 변경 수단이 없다. '출장','교육','개인'을 추가한다", async () => {
      await goto(minho, '/categories');
      const before = await text(minho.p, 'main');
      const s0 = await shot(minho.p, 'categories_default');
      const protectedOk = /기본/.test(before) && (await minho.p.getByRole('button', { name: /기본.*(삭제|이름)/ }).count()) === 0;
      for (const n of ['출장', '교육', '개인']) {
        await minho.p.getByLabel('새 카테고리').fill(n);
        await minho.p.getByRole('button', { name: '추가', exact: true }).click();
        await minho.p.waitForTimeout(1200);
      }
      const after = await text(minho.p, 'main');
      const s = await shot(minho.p, 'categories_added');
      return { ok: protectedOk && ['출장', '교육', '개인'].every((n) => after.includes(n)), note: after.slice(0, 200), shot: `${s0}, ${s}` };
    });
    await check('4a 이름 중복·공백', "'  출장  '은 공백 제거 후 같은 이름이라 거부", async () => {
      await minho.p.getByLabel('새 카테고리').fill('  출장  ');
      await minho.p.getByRole('button', { name: '추가', exact: true }).click();
      await minho.p.waitForTimeout(1200);
      const t = await text(minho.p, 'main');
      const s = await shot(minho.p, 'categories_duplicate');
      const cats = (await api(minho, 'GET', '/categories')).body.items.map((c) => c.name);
      return { ok: cats.filter((c) => c === '출장').length === 1 && /이미|같은/.test(t), note: t.slice(0, 200), shot: s };
    });
    await check('5 종일 일정', "'부산 출장'(출장, 2027-01-12~01-14, 시간 없음)을 종일 일정으로 저장", async () => {
      await openCreate(minho);
      await fillForm(minho.p, { title: '부산 출장', category: '출장', allDay: true, startDate: '2027-01-12', endDate: '2027-01-14' });
      const s1 = await shot(minho.p, 'form_allday');
      await saveForm(minho);
      const list = (await api(minho, 'GET', '/schedules')).body.items;
      const it = list.find((x) => x.title === '부산 출장');
      return { ok: !!it && it.period.allDay && it.period.startDate === '2027-01-12' && it.period.endDate === '2027-01-14', note: JSON.stringify(it?.period), shot: s1 };
    });
    await check('5 시각 일정', "'고객사 화상 회의'(출장, 2027-01-13 15:00~16:00)를 서울 현지 시각으로 저장", async () => {
      await openCreate(minho);
      await fillForm(minho.p, { title: '고객사 화상 회의', category: '출장', startDate: '2027-01-13', startTime: '15:00', endDate: '2027-01-13', endTime: '16:00' });
      await saveForm(minho);
      const it = (await api(minho, 'GET', '/schedules')).body.items.find((x) => x.title === '고객사 화상 회의');
      return { ok: it?.period.start === '2027-01-13T15:00:00+09:00', note: JSON.stringify(it?.period) };
    });
    await check('5 매주 반복', "카테고리 미선택 매주 반복은 '기본'으로 등록되고 시작 요일 월요일이 자동 선택되어 해제할 수 없다", async () => {
      await openCreate(minho);
      await fillForm(minho.p, { title: '주간 영업 회의', startDate: '2027-01-04', startTime: '09:00', endDate: '2027-01-04', endTime: '10:00', recurrence: '매주' });
      const mon = minho.p.getByRole('dialog').getByRole('checkbox', { name: /^월/ });
      const fixed = (await mon.isChecked()) && (await mon.isDisabled());
      const s = await shot(minho.p, 'form_weekly');
      await saveForm(minho);
      const it = (await api(minho, 'GET', '/schedules')).body.items.find((x) => x.title === '주간 영업 회의');
      return { ok: fixed && it?.category?.name === '기본' && it?.recurrence?.frequency === 'WEEKLY', note: `월 고정=${fixed}, 카테고리=${it?.category?.name}`, shot: s };
    });
    await check('6 월뷰', "월뷰(2027-01, 일요일 시작)에 '출'과 '기' 첫 글자가 표시된다", async () => {
      await goto(minho, '/calendar?view=month&date=2027-01-04');
      const first = (await minho.p.locator('[role=columnheader]').first().innerText()).trim();
      const t = await text(minho.p, 'main');
      const sr = await srTexts(minho);
      const s = await shot(minho.p, 'calendar_month');
      const weekly = sr.filter((x) => x.startsWith('주간 영업 회의')).length;
      return { ok: /^일/.test(first) && /출/.test(t) && /기/.test(t) && weekly >= 4, note: `첫 열=${first}, 주간 영업 회의 회차 ${weekly}개`, shot: s };
    });

    // ---------------- SC-02 ----------------
    cur = 'SC-02';
    const jisu = await newUser('America/New_York');
    jisu.loginId = lid('jisu'); jisu.email = mailOf(jisu.loginId); jisu.name = '이지수';
    await check('1 가입·인증(뉴욕)', '브라우저 시간대 America/New_York로 활성 회원이 된다', async () => {
      await goto(jisu, '/signup');
      await jisu.p.getByLabel('로그인 식별자').fill(jisu.loginId);
      await jisu.p.getByLabel('이메일').fill(jisu.email);
      await jisu.p.getByLabel(/^비밀번호/).first().fill(PW);
      await jisu.p.getByLabel('표시 이름').fill('이지수');
      await jisu.p.getByRole('button', { name: '가입하기' }).click();
      await jisu.p.waitForTimeout(1500);
      const m = await mailText(jisu.email, VERIFY_LINK);
      await jisu.p.goto(m.value);
      await jisu.p.waitForTimeout(2500);
      await loginUI(jisu);
      await token(jisu);
      const me = (await api(jisu, 'GET', '/me')).body;
      return { ok: me.timeZone === 'America/New_York', note: 'timeZone=' + me.timeZone };
    });
    await check('2a 부분 식별자', "'minho'처럼 일부만 넣으면 찾을 수 없음", async () => {
      await goto(jisu, '/sharing/new');
      await jisu.p.getByLabel('상대의 로그인 식별자').fill('minho');
      await jisu.p.getByRole('button', { name: '찾기' }).click();
      await jisu.p.waitForTimeout(1200);
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'share_find_partial');
      return { ok: /찾을 수 없/.test(t), note: t.slice(0, 160), shot: s };
    });
    await check('2 대상 찾기', '정확한 식별자를 넣으면 표시 이름 김민호만 보인다', async () => {
      await jisu.p.getByLabel('상대의 로그인 식별자').fill(minho.loginId);
      await jisu.p.getByRole('button', { name: '찾기' }).click();
      await jisu.p.waitForTimeout(1200);
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'share_find_ok');
      return { ok: /김민호/.test(t) && !t.includes(minho.email), note: t.slice(0, 160), shot: s };
    });
    await check('3 요청', "메시지를 넣어 요청하면 보낸 요청에 '김민호', 메시지, '대기 중', 만료 시각이 보인다", async () => {
      await jisu.p.getByLabel('요청 메시지').fill('1월 출장 일정에 맞춰 화상 회의를 잡으려고 합니다');
      await jisu.p.getByRole('button', { name: '요청 보내기' }).click();
      await jisu.p.waitForTimeout(2000);
      await goto(jisu, '/sharing/sent');
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'sent_pending');
      return { ok: /김민호/.test(t) && /대기 중/.test(t) && /1월 출장 일정/.test(t) && /만료/.test(t), note: t.slice(0, 220), shot: s };
    });
    await check('4 받은 요청', "민호의 받은 요청에 '이지수', 식별자, 메시지, 만료 시각이 보인다", async () => {
      await goto(minho, '/sharing/received');
      const t = await text(minho.p, 'main');
      const s = await shot(minho.p, 'received');
      return { ok: /이지수/.test(t) && t.includes(jisu.loginId) && /1월 출장 일정/.test(t) && /만료/.test(t), note: t.slice(0, 220), shot: s };
    });
    await check('5a 빈 범위 승인', '카테고리를 하나도 고르지 않으면 승인할 수 없다', async () => {
      await minho.p.getByRole('button', { name: / 승인$/ }).first().click();
      await minho.p.waitForTimeout(800);
      const confirm = minho.p.getByRole('button', { name: '승인하기' });
      const disabled = await confirm.isDisabled();
      let t = '';
      if (!disabled) { await confirm.click(); await minho.p.waitForTimeout(1000); t = await text(minho.p, 'main'); }
      const s = await shot(minho.p, 'approve_empty');
      const still = (await api(jisu, 'GET', '/share-requests/sent')).body.items[0]?.status === 'PENDING';
      return { ok: still && (disabled || /카테고리/.test(t)), note: `버튼 비활성=${disabled} ${t.slice(0, 120)}`, shot: s };
    });
    await check('5 승인', "'출장'만 골라 승인하면 받은 요청에서 빠지고 범위 {출장}의 공유 관계가 생긴다", async () => {
      await minho.p.getByRole('checkbox', { name: '출장', exact: true }).check();
      const s1 = await shot(minho.p, 'approve_select');
      await minho.p.getByRole('button', { name: '승인하기' }).click();
      await minho.p.waitForTimeout(2000);
      const t = await text(minho.p, 'main');
      const s2 = await shot(minho.p, 'approved');
      const sh = (await api(jisu, 'GET', '/shares')).body;
      return { ok: !/1월 출장 일정에 맞춰/.test(t) && JSON.stringify(sh).includes('출장'), note: JSON.stringify(sh).slice(0, 200), shot: `${s1}, ${s2}` };
    });
    await check('6 공유받은 일정(주뷰)', "주뷰 01-10~16에 '부산 출장' 종일, '고객사 화상 회의' 01-13 01:00~02:00이 보이고 '주간 영업 회의'는 없다", async () => {
      await goto(jisu, '/calendar?view=week&date=2027-01-12');
      const sr = await srTexts(jisu);
      const s = await shot(jisu.p, 'calendar_week_shared');
      const busan = sr.find((x) => x.startsWith('부산 출장'));
      const meet = sr.find((x) => x.startsWith('고객사 화상 회의'));
      const weekly = sr.find((x) => x.startsWith('주간 영업 회의'));
      return { ok: !!busan && /종일/.test(busan) && /2027-01-13 01:00 ~ 02:00/.test(meet || '') && !weekly && /김민호/.test(meet || ''), note: `${busan} | ${meet}`, shot: s };
    });
    await check('7 공유자·카테고리 필터', "공유자 선택지는 '나'와 '김민호'. 김민호만 켜면 민호의 일정만 보이고 카테고리에 '김민호 / 출장'이 있다", async () => {
      await jisu.ctx.request.fetch(O + '/api/v1/schedules', { method: 'POST', headers: { ...H, ...jisu.A }, data: { title: '지수 회의', period: timed('2027-01-12', '09:00', '2027-01-12', '10:00') } });
      await goto(jisu, '/calendar?view=week&date=2027-01-12');
      await openFilter(jisu);
      const ft = await text(jisu.p, (await jisu.p.getByRole('dialog').count()) ? '[role=dialog]' : 'main');
      await filterCheck(jisu, '김민호');
      const s = await shot(jisu.p, 'filter_sharer');
      await closeFilter(jisu);
      await jisu.p.waitForTimeout(1200);
      const sr = await srTexts(jisu);
      const s2 = await shot(jisu.p, 'filter_applied');
      return { ok: /나/.test(ft) && /김민호/.test(ft) && /김민호 \/ 출장/.test(ft) && !sr.some((x) => x.startsWith('지수 회의')) && sr.some((x) => x.startsWith('고객사 화상 회의')), note: ft.slice(0, 200), shot: `${s}, ${s2}` };
    });

    // ---------------- SC-51 ----------------
    cur = 'SC-51';
    await check('3 읽기 전용 상세', "공유받은 일정 상세에 '김민호 / 출장', 진행 상태가 보이고 수정·삭제·완료 수단이 없다", async () => {
      const meet = (await api(jisu, 'GET', '/schedules')).body.items.find((x) => x.title === '고객사 화상 회의');
      await goto(jisu, `/calendar?view=week&date=2027-01-12&schedule=${meet.id}`);
      const d = jisu.p.getByRole('dialog');
      const t = await text(jisu.p, '[role=dialog]');
      const actions = await d.getByRole('button', { name: /^(수정|일정 삭제|삭제|완료로 표시)$/ }).count();
      const s = await shot(jisu.p, 'detail_readonly');
      return { ok: /김민호 \/ 출장/.test(t) && /읽기 전용/.test(t) && /시작 전|진행 중|완료|기한 초과/.test(t) && actions === 0 && /01:00 ~ 02:00/.test(t), note: t.slice(0, 220), shot: s };
    });
    await check('3a 서버 직접 요청', '공유받은 일정의 수정·삭제·완료 직접 요청은 모두 거부된다', async () => {
      const meet = (await api(jisu, 'GET', '/schedules')).body.items.find((x) => x.title === '고객사 화상 회의');
      const del = await api(jisu, 'DELETE', `/schedules/${meet.id}`);
      const put = await api(jisu, 'PUT', `/schedules/${meet.id}`, { title: 'x', period: timed('2027-01-13', '01:00', '2027-01-13', '02:00') });
      const done = await api(jisu, 'PUT', `/schedules/${meet.id}/completion`, { completed: true });
      return { ok: [del.status, put.status, done.status].every((c) => c === 404), note: `DELETE ${del.status}, PUT ${put.status}, 완료 ${done.status}` };
    });
    await check('4 끌기 불가', '공유받은 일정은 끌 수 없다(끌기 표식 없음)', async () => {
      await goto(jisu, '/calendar?view=week&date=2027-01-12');
      const draggable = await jisu.p.evaluate(() => [...document.querySelectorAll('.sr-only')].filter((e) => /고객사 화상 회의/.test(e.textContent)).map((e) => getComputedStyle(e.parentElement.closest('[class*=fc]') || e.parentElement).cursor));
      return { ok: !draggable.some((c) => /grab|move/.test(c)), note: '커서=' + draggable.join(',') };
    });

    // ---------------- SC-03 ----------------
    cur = 'SC-03';
    await check('1 새 요청(ACTIVE 중)', 'ACTIVE 관계가 있어도 대기 중 요청이 없으면 새 요청이 된다', async () => {
      const r = await api(jisu, 'POST', '/share-requests', { sharerLoginId: minho.loginId, message: '2월 교육 일정도 함께 보고 싶습니다' });
      return { ok: r.status === 201 || r.status === 200, note: 'HTTP ' + r.status };
    });
    await check('1a 중복 대기 요청', '대기 중 요청이 있으면 새 요청은 거부된다', async () => {
      await goto(jisu, '/sharing/new');
      await jisu.p.getByLabel('상대의 로그인 식별자').fill(minho.loginId);
      await jisu.p.getByRole('button', { name: '찾기' }).click();
      await jisu.p.waitForTimeout(1000);
      await jisu.p.getByLabel('요청 메시지').fill('한 번 더');
      await jisu.p.getByRole('button', { name: '요청 보내기' }).click();
      await jisu.p.waitForTimeout(1500);
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'request_duplicate');
      const pending = (await api(jisu, 'GET', '/share-requests/sent')).body.items.filter((x) => x.status === 'PENDING').length;
      return { ok: pending === 1 && /이미|대기|기다리/.test(t), note: t.slice(0, 200), shot: s };
    });
    await check('2 범위 교체 승인', "승인 화면에 현재 범위 {출장}이 미리 선택되어 있고 '교육'을 더해 승인하면 범위가 {출장, 교육}으로 교체된다", async () => {
      await goto(minho, '/sharing/received');
      await minho.p.getByRole('button', { name: / 승인$/ }).first().click();
      await minho.p.waitForTimeout(800);
      const pre = await minho.p.getByRole('checkbox', { name: '출장', exact: true }).isChecked();
      await minho.p.getByRole('checkbox', { name: '교육', exact: true }).check();
      const s = await shot(minho.p, 'approve_preselected');
      await minho.p.getByRole('button', { name: '승인하기' }).click();
      await minho.p.waitForTimeout(2000);
      const sh = JSON.stringify((await api(jisu, 'GET', '/shares')).body);
      return { ok: pre && sh.includes('교육') && sh.includes('출장'), note: `미리 선택=${pre}`, shot: s };
    });
    await check('3 교육 반영', "지수의 카테고리 필터에 '김민호 / 교육'이 생긴다", async () => {
      const f = (await api(jisu, 'GET', '/schedule-filters')).body;
      return { ok: f.categories.some((c) => c.name === '교육' && c.owner?.displayName === '김민호'), note: JSON.stringify(f.categories.map((c) => (c.owner ? c.owner.displayName + '/' : '') + c.name)) };
    });
    await check('4 공유자 취소', '민호가 공유 관계 화면에서 지수의 공유를 확인 후 취소하면 공유 중 목록에서 빠진다', async () => {
      await goto(minho, '/sharing/shares');
      await minho.p.getByRole('button', { name: /공유 취소/ }).first().click();
      await minho.p.waitForTimeout(700);
      const s1 = await shot(minho.p, 'cancel_confirm');
      await minho.p.getByRole('dialog').or(minho.p.getByRole('alertdialog')).getByRole('button', { name: /^공유 취소$/ }).click();
      await minho.p.waitForTimeout(2000);
      const t = await text(minho.p, 'main');
      const s2 = await shot(minho.p, 'canceled_sharer_view');
      return { ok: !/이지수/.test(t), note: t.slice(0, 200), shot: `${s1}, ${s2}` };
    });
    await check('5 철회 기록', "지수의 캘린더에서 민호 일정이 사라지고 공유 관계 화면에 '철회됨'(공유자 취소)이 보인다", async () => {
      await goto(jisu, '/calendar?view=week&date=2027-01-12');
      const sr = await srTexts(jisu);
      await goto(jisu, '/sharing/shares');
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'revoked_record');
      return { ok: !sr.some((x) => /김민호/.test(x)) && /철회/.test(t) && /공유자 취소/.test(t), note: t.slice(0, 220), shot: s };
    });
    await check('6 재요청·새 관계', '다시 요청하고 승인하면 미리 선택된 범위 없이 새 관계가 생기고 이전 철회 기록은 남는다', async () => {
      await api(jisu, 'POST', '/share-requests', { sharerLoginId: minho.loginId, message: '공동 프로젝트' });
      await goto(minho, '/sharing/received');
      await minho.p.getByRole('button', { name: / 승인$/ }).first().click();
      await minho.p.waitForTimeout(800);
      const pre = await minho.p.getByRole('checkbox', { name: '출장', exact: true }).isChecked();
      await minho.p.getByRole('checkbox', { name: '출장', exact: true }).check();
      await minho.p.getByRole('button', { name: '승인하기' }).click();
      await minho.p.waitForTimeout(2000);
      await goto(jisu, '/sharing/shares');
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'reshared');
      return { ok: !pre && /공유자 취소/.test(t) && /김민호/.test(t), note: `미리 선택=${pre} / ${t.slice(0, 200)}`, shot: s };
    });
    await check('7 요청자 해제', '지수가 확인 후 해제하면 철회됨(요청자 해제)이 되고 민호의 일정이 사라진다', async () => {
      await jisu.p.getByRole('button', { name: /공유 해제/ }).first().click();
      await jisu.p.waitForTimeout(700);
      await jisu.p.getByRole('dialog').or(jisu.p.getByRole('alertdialog')).getByRole('button', { name: /^공유 해제$/ }).click();
      await jisu.p.waitForTimeout(2000);
      const t = await text(jisu.p, 'main');
      const s = await shot(jisu.p, 'released');
      const list = (await api(jisu, 'GET', '/schedules')).body.items.filter((x) => x.access !== 'OWNER');
      return { ok: /요청자 해제/.test(t) && list.length === 0, note: t.slice(0, 220), shot: s };
    });
    await minho.ctx.close();
    await jisu.ctx.close();
  }

  // ---------- 공유 준비(API) ----------
  async function share(requester, sharer, catNames, message = '공유 부탁드립니다') {
    const rq = await api(requester, 'POST', '/share-requests', { sharerLoginId: sharer.loginId, message });
    if (!catNames) return rq;
    const recv = (await api(sharer, 'GET', '/share-requests/received')).body.items.find((x) => x.id === rq.body?.id) || (await api(sharer, 'GET', '/share-requests/received')).body.items[0];
    const ids = [];
    for (const n of catNames) ids.push(await categoryId(sharer, n));
    return api(sharer, 'POST', `/share-requests/${recv.id}/approval`, { categoryIds: ids });
  }
  async function addCategory(u, name) { return api(u, 'POST', '/categories', { name }); }
  async function shareIdWith(u, otherName) {
    const b = (await api(u, 'GET', '/shares')).body;
    const all = Object.values(b).filter(Array.isArray).flat();
    return all.find((x) => JSON.stringify(x).includes(otherName) && (!x.status || x.status === 'ACTIVE'))?.shareId;
  }
  const today = () => new Date(Date.now() + 9 * 3600e3).toISOString().slice(0, 10);
  const addDays = (d, n) => new Date(Date.parse(d + 'T00:00:00Z') + n * 864e5).toISOString().slice(0, 10);
  const chipOf = (u, title) => u.p.locator('.sr-only', { hasText: new RegExp('^' + title + ',') }).first().locator('xpath=..');
  const dlgOf = (u) => u.p.getByRole('dialog').or(u.p.getByRole('alertdialog'));
  async function dragTo(u, title, target, opts = {}) {
    const src = await chipOf(u, title).boundingBox();
    const dst = await target.boundingBox();
    const tx = dst.x + dst.width / 2, ty = dst.y + (opts.dy ?? dst.height / 2);
    let label = '';
    if (VP === 'mobile') {
      const cdp = await u.ctx.newCDPSession(u.p);
      const x = src.x + src.width / 2, y = opts.grabAt ?? (src.y + src.height / 2);
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
      await u.p.waitForTimeout(900);
      for (let k = 1; k <= 15; k++) { await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x: x + ((tx - x) * k) / 15, y: y + ((ty - y) * k) / 15 }] }); await u.p.waitForTimeout(30); }
      label = (await u.p.locator('[role=status]').allInnerTexts()).join('|');
      if (opts.shotName) opts.shotFile = await shot(u.p, opts.shotName);
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
    } else {
      const gy = opts.grabAt ?? (src.y + src.height / 2);
      await u.p.mouse.move(src.x + 10, gy);
      await u.p.mouse.down();
      await u.p.mouse.move(src.x + 30, gy, { steps: 5 });
      await u.p.mouse.move(tx, ty, { steps: 15 });
      await u.p.waitForTimeout(300);
      label = (await u.p.locator('[role=status]').allInnerTexts()).join('|');
      if (opts.shotName) opts.shotFile = await shot(u.p, opts.shotName);
      await u.p.mouse.up();
    }
    await u.p.waitForTimeout(2000);
    return label;
  }
  async function signupUI(u, loginId, email, name, pw = PW) {
    await goto(u, '/signup');
    await u.p.getByLabel('로그인 식별자').fill(loginId);
    await u.p.getByLabel('이메일').fill(email);
    await u.p.getByLabel(/^비밀번호/).first().fill(pw);
    await u.p.getByLabel('표시 이름').fill(name);
    await u.p.getByRole('button', { name: '가입하기' }).click();
    await u.p.waitForTimeout(2000);
    return text(u.p, 'main');
  }
  async function loginAttempt(u, loginId, pw) {
    await goto(u, '/login');
    await u.p.getByLabel('로그인 식별자').fill(loginId);
    await u.p.getByLabel(/^비밀번호/).first().fill(pw);
    await u.p.getByRole('button', { name: '로그인', exact: true }).click();
    await u.p.waitForTimeout(1800);
    return text(u.p, 'main');
  }
  /** 공유 관계 화면에서 특정 공유자 항목의 [공유 해제] 버튼. */
  function releaseBtn(u, name) {
    return u.p.getByRole('button', { name: `${name} 공유 해제` });
  }
  const DAILY = { frequency: 'DAILY', weekdays: [], end: { type: 'NONE', untilDate: null } };
  /** 계정 보안 화면의 접힌 섹션을 펼치고 그 영역(region)을 돌려준다. */
  async function section(u, name) {
    const t = u.p.locator('button[aria-expanded="false"]', { hasText: name });
    if (await t.count()) { await t.first().click(); await u.p.waitForTimeout(400); }
    return u.p.getByRole('region', { name });
  }
  /** 인증 대기 안내 화면에서 비밀번호를 다시 넣고 인증 메일을 다시 보낸다. */
  async function resend(u, pw = PW) {
    await u.p.locator('main').getByLabel(/^비밀번호/).first().fill(pw);
    await u.p.getByRole('button', { name: /다시 보내기/ }).first().click();
    await u.p.waitForTimeout(1500);
  }

  // =====================================================================
  // 묶음: member (SC-10 ~ SC-15)
  // =====================================================================
  async function member() {
    cur = 'SC-10';
    const su = await newUser('Asia/Seoul');
    su.loginId = lid('sujin'); su.email = su.loginId + '@example.con';
    await check('1 오타 이메일 가입', '형식 검사를 통과해 인증 대기 가입을 만들고 입력한 이메일(오타)과 다시 가입 안내를 보인다', async () => {
      const t = await signupUI(su, su.loginId, su.email, '박수진');
      return { ok: /인증 메일을 보냈습니다/.test(t) && t.includes(su.email), note: t.slice(0, 200), shot: await shot(su.p, 'signup_typo') };
    });
    await check('2 인증 전 로그인', '토큰 없이 "이메일 인증 필요" 안내, 다시 보내기 수단, 입력한 이메일을 보인다', async () => {
      const t = await loginAttempt(su, su.loginId, PW);
      const resend = await su.p.getByRole('button', { name: /다시 보내기/ }).count();
      return { ok: /이메일 인증이 필요/.test(t) && t.includes(su.email) && resend > 0 && !/\/calendar/.test(su.p.url()), note: t.slice(0, 220), shot: await shot(su.p, 'login_unverified') };
    });
    await check('2a 다시 보내기', '다시 보내기를 누르면 같은 안내를 보이고 같은 주소로 다시 보낸다', async () => {
      const t0 = Date.now();
      await resend(su);
      const t = await text(su.p, 'main');
      const m = await mailText(su.email, VERIFY_LINK, { after: t0 - 2000 });
      return { ok: !!m, note: t.slice(0, 160), shot: await shot(su.p, 'resend') };
    });
    await check('3 같은 식별자 재가입', '인증 대기 가입이 쓰는 식별자로는 다시 가입할 수 없다', async () => {
      const t = await signupUI(su, su.loginId, su.loginId + '@example.com', '박수진');
      return { ok: /사용할 수 없/.test(t), note: t.slice(0, 160), shot: await shot(su.p, 'signup_pending_id') };
    });
    skip('4 7일 뒤 삭제', '인증하지 않은 가입은 7×24시간 뒤 삭제되어 식별자를 다시 쓸 수 있다', '서버 시계를 7일 앞당길 수 없어 실행하지 않음(주기 작업은 백엔드 통합 시험으로 검증됨)');
    await su.ctx.close();

    cur = 'SC-11';
    const s11 = await newUser('Asia/Seoul');
    s11.loginId = lid('sujin2'); s11.email = mailOf(s11.loginId);
    await check('1 로그인 없이 캘린더', '캘린더 주소로 들어가면 로그인 화면으로 보내고 데이터를 주지 않는다', async () => {
      await goto(s11, '/calendar?view=month&date=2027-03-01');
      await s11.p.waitForTimeout(1500);
      const t = await text(s11.p, 'main');
      return { ok: /\/login/.test(s11.p.url()) && /로그인이 필요/.test(t), note: s11.p.url(), shot: await shot(s11.p, 'anon_redirect') };
    });
    let L1 = null, L2 = null;
    await check('3 유효하지 않은 링크', '쓸 수 없는 인증 링크를 열면 "유효하지 않은 링크"와 다시 받기 수단을 보인다', async () => {
      await api(s11, 'POST', '/signups', { loginId: s11.loginId, email: s11.email, password: PW, displayName: '박수진', timeZone: 'Asia/Seoul' });
      L1 = (await mailText(s11.email, VERIFY_LINK)).value;
      await goto(s11, '/verify-email#invalidtoken0000000000000000');
      const t = await text(s11.p, 'main');
      return { ok: /유효하지 않은 링크/.test(t) && /다시/.test(t), note: '24시간 경과는 시계 제어가 없어 쓸 수 없는 토큰으로 같은 화면을 확인. ' + t.slice(0, 150), shot: await shot(s11.p, 'link_invalid') };
    });
    await check('4 다시 보내기 후 L1 무효', '다시 보내면 새 링크 L2를 보내고 L1은 무효가 된다', async () => {
      const t0 = Date.now();
      await loginAttempt(s11, s11.loginId, PW);
      await resend(s11);
      L2 = (await mailText(s11.email, VERIFY_LINK, { after: t0 - 1000 }))?.value;
      await s11.p.goto(L1);
      await s11.p.waitForTimeout(2500);
      const t = await text(s11.p, 'main');
      return { ok: !!L2 && L2 !== L1 && /유효하지 않은 링크/.test(t), note: t.slice(0, 150), shot: await shot(s11.p, 'L1_invalid') };
    });
    await check('5 L2로 인증', 'L2를 열면 활성 회원이 되고 인증 완료를 안내하며 로그인할 수 있다', async () => {
      await s11.p.goto('about:blank');
      await s11.p.goto(L2);
      await s11.p.waitForTimeout(3000);
      const t = await text(s11.p, 'main');
      const sh = await shot(s11.p, 'L2_verified');
      await loginUI(s11);
      return { ok: /인증이 완료/.test(t) && /\/calendar/.test(s11.p.url()), note: t.slice(0, 120), shot: sh };
    });
    await check('5a 쓴 링크 재사용', '인증에 쓴 L2를 다시 열면 "유효하지 않은 링크"다', async () => {
      const u = await newUser('Asia/Seoul');
      await u.p.goto(L2);
      await u.p.waitForTimeout(2500);
      const t = await text(u.p, 'main');
      const sh = await shot(u.p, 'L2_reused');
      await u.ctx.close();
      return { ok: /유효하지 않은 링크/.test(t), note: t.slice(0, 120), shot: sh };
    });
    await check('4a 다시 보내기 한도', '60분 안에 다시 보내기 3번 뒤 4번째는 메일 없이 잠시 뒤 다시 시도하라고 안내한다', async () => {
      const u = await newUser('Asia/Seoul');
      u.loginId = lid('ratelim'); u.email = mailOf(u.loginId);
      await api(u, 'POST', '/signups', { loginId: u.loginId, email: u.email, password: PW, displayName: '한도시험', timeZone: 'Asia/Seoul' });
      await loginAttempt(u, u.loginId, PW);
      let t = '';
      for (let i = 0; i < 4; i++) {
        await resend(u);
        t = await text(u.p, 'main');
      }
      const sh = await shot(u.p, 'resend_limited');
      await u.ctx.close();
      return { ok: /잠시 뒤|나중에|너무 많/.test(t), note: t.slice(0, 200), shot: sh };
    });
    await s11.ctx.close();

    cur = 'SC-12';
    const doyun = await quickUser('doyun', '한도윤', 'Asia/Seoul');
    await check('1 이미 쓰는 이메일로 가입', '정상 가입과 같은 안내와 입력한 그대로의 이메일을 보이고, 메일은 "이미 가입된 이메일" 안내가 간다', async () => {
      const u = await newUser('Asia/Seoul');
      const upper = doyun.email.charAt(0).toUpperCase() + doyun.email.slice(1).replace('example.com', 'Example.com');
      const t0 = Date.now();
      const t = await signupUI(u, lid('doyunh'), upper, '한도윤');
      const sh = await shot(u.p, 'signup_existing_email');
      const m = await mailText(doyun.email, /(이미 가입)/, { after: t0 - 1000 });
      await u.ctx.close();
      return { ok: /인증 메일을 보냈습니다/.test(t) && t.includes(upper) && !!m, note: `메일: ${m?.subject}`, shot: sh };
    });
    await check('2 로그인 5회 실패 후 잠금', '5번 실패하면 매번 같은 메시지, 6번째부터 15분 동안 거부한다', async () => {
      const msgs = [];
      for (let i = 0; i < 6; i++) msgs.push(((await loginAttempt(doyun, doyun.loginId, 'Wrong#Pass' + i)).match(/로그인[^.]*\./) || [''])[0]);
      return { ok: new Set(msgs.slice(0, 5)).size === 1 && /너무 많/.test(msgs[5]), note: msgs.join(' | ').slice(0, 300), shot: await shot(doyun.p, 'login_locked') };
    });
    let R1 = null;
    await check('3 재설정 요청', '이메일을 넣으면 계정 존재와 무관한 같은 안내를 보이고 재설정 링크를 보낸다', async () => {
      const t0 = Date.now();
      await goto(doyun, '/forgot-password');
      await doyun.p.getByRole('textbox').first().fill(doyun.email);
      await doyun.p.getByRole('button', { name: '재설정 링크 보내기' }).click();
      await doyun.p.waitForTimeout(1500);
      const t = await text(doyun.p, 'main');
      const sh = await shot(doyun.p, 'reset_requested');
      R1 = (await mailText(doyun.email, RESET_LINK, { after: t0 - 1000 }))?.value;
      return { ok: /일치하는 계정이 있으면/.test(t) && !!R1, note: t.slice(0, 150), shot: sh };
    });
    await check('3a 없는 계정', '없는 식별자로 요청해도 같은 안내를 보인다', async () => {
      const u = await newUser('Asia/Seoul');
      await goto(u, '/forgot-password');
      await u.p.getByRole('textbox').first().fill('nobody_' + SFX);
      await u.p.getByRole('button', { name: '재설정 링크 보내기' }).click();
      await u.p.waitForTimeout(1500);
      const t = await text(u.p, 'main');
      await u.ctx.close();
      return { ok: /일치하는 계정이 있으면/.test(t), note: t.slice(0, 120) };
    });
    await check('4 새 비밀번호', '7자 비밀번호는 정책 안내와 함께 거부, 정책에 맞는 값이면 바뀌고 로그인 화면으로 간다', async () => {
      await doyun.p.goto('about:blank');
      await doyun.p.goto(R1);
      await doyun.p.waitForTimeout(2500);
      const pw = doyun.p.getByLabel(/새 비밀번호/).first();
      await pw.fill('abc1234');
      await doyun.p.locator('main').getByRole('button').filter({ hasText: /변경|재설정|저장/ }).first().click();
      await doyun.p.waitForTimeout(1200);
      const t1 = await text(doyun.p, 'main');
      const s1 = await shot(doyun.p, 'reset_weak');
      await pw.fill('NewStrong#456');
      await doyun.p.locator('main').getByRole('button').filter({ hasText: /변경|재설정|저장/ }).first().click();
      await doyun.p.waitForTimeout(2500);
      const s2 = await shot(doyun.p, 'reset_done');
      return { ok: /8~64자|비밀번호 규칙|비밀번호는/.test(t1) && /\/login/.test(doyun.p.url()), note: t1.slice(0, 150) + ' → ' + doyun.p.url(), shot: `${s1}, ${s2}` };
    });
    await check('5 새 비밀번호로 로그인', '잠금이 풀리고 새 비밀번호로 바로 로그인된다', async () => {
      await loginUI(doyun, 'NewStrong#456');
      return { ok: /\/calendar/.test(doyun.p.url()) };
    });
    await check('4b 쓴 재설정 링크', '이미 쓴 R1을 다시 열면 "유효하지 않은 링크"와 재설정 다시 요청 수단을 보인다', async () => {
      const u = await newUser('Asia/Seoul');
      await u.p.goto(R1);
      await u.p.waitForTimeout(2500);
      const t = await text(u.p, 'main');
      const sh = await shot(u.p, 'reset_reused');
      await u.ctx.close();
      return { ok: /유효하지 않은 링크/.test(t) && /재설정 다시 요청/.test(t), note: t.slice(0, 150), shot: sh };
    });
    await doyun.ctx.close();

    cur = 'SC-13';
    const jisu = await quickUser('jisu13', '이지수', 'America/New_York');
    await addSchedule(jisu, { title: 'NY 팀 주간 점검', period: timed('2027-01-20', '09:00', '2027-01-20', '10:00') });
    await addSchedule(jisu, { title: '서울 워크숍', period: allDay('2027-01-22', '2027-01-22') });
    await addSchedule(jisu, { title: '데일리 스탠드업', period: timed('2027-01-04', '08:30', '2027-01-04', '08:45'), recurrence: DAILY });
    const lap = await newUser('Asia/Seoul');
    lap.loginId = jisu.loginId;
    await check('1 시간대 불일치 안내', '브라우저(서울)와 회원(뉴욕) 시간대가 다르면 안내 띠를 보이고 일시는 뉴욕 기준이다', async () => {
      await loginUI(lap); await token(lap);
      await goto(lap, '/calendar?view=week&date=2027-01-20');
      const t = await text(lap.p, 'body');
      const sr = await srTexts(lap);
      return { ok: /시간대.*다릅니다/.test(t) && sr.some((x) => x.startsWith('NY 팀 주간 점검') && /09:00 ~ 10:00/.test(x)), note: t.slice(0, 160), shot: await shot(lap.p, 'tz_banner') };
    });
    await check('2 회원 정보 수정', '식별자는 수정 수단이 없고 표시 이름을 바꿀 수 있다', async () => {
      await goto(lap, '/account');
      const locked = /변경할 수 없습니다/.test(await text(lap.p, 'main'));
      await lap.p.getByLabel('표시 이름').fill('이지수 PM');
      await lap.p.getByRole('button', { name: '저장', exact: true }).click();
      await lap.p.waitForTimeout(1500);
      const sh = await shot(lap.p, 'profile_saved');
      const me = (await api(lap, 'GET', '/me')).body;
      return { ok: locked && me.displayName === '이지수 PM', note: 'displayName=' + me.displayName, shot: sh };
    });
    await check('3a 틀린 현재 비밀번호', '현재 비밀번호를 틀리면 변경이 거부된다', async () => {
      await goto(lap, '/account/security');
      const sec = await section(lap, '비밀번호 변경');
      await sec.getByLabel(/현재 비밀번호/).fill('Wrong#Pass1');
      await sec.getByLabel(/새 비밀번호/).fill('Changed#789');
      await sec.getByRole('button', { name: '비밀번호 변경' }).click();
      await lap.p.waitForTimeout(1500);
      const t = await text(lap.p, 'body');
      return { ok: !/비밀번호를 변경했습니다/.test(t), note: t.slice(0, 160), shot: await shot(lap.p, 'password_wrong_current') };
    });
    await check('3 비밀번호 변경', '바꾸면 이 기기는 유지되고 다른 기기는 다음 갱신 때 로그인 화면으로 간다', async () => {
      const sec = await section(lap, '비밀번호 변경');
      await sec.getByLabel(/현재 비밀번호/).fill(PW);
      await sec.getByLabel(/새 비밀번호/).fill('Changed#789');
      await sec.getByRole('button', { name: '비밀번호 변경' }).click();
      await lap.p.waitForTimeout(2000);
      const t = await text(lap.p, 'body');
      const sh = await shot(lap.p, 'password_changed');
      const other = await api(jisu, 'POST', '/auth/sessions/current/refresh');
      const mine = await api(lap, 'POST', '/auth/sessions/current/refresh');
      return { ok: /비밀번호를 변경했습니다/.test(t) && other.status === 401 && mine.status === 200, note: `다른 기기 갱신 ${other.status}, 이 기기 갱신 ${mine.status}`, shot: sh };
    });
    await check('2a 시간대 변경', "Asia/Seoul로 바꾸면 'NY 팀 주간 점검'은 23:00, '데일리 스탠드업'은 22:30~22:45이고 안내가 사라진다", async () => {
      await token(lap);
      await goto(lap, '/account');
      const tz = lap.p.getByLabel('시간대');
      if ((await tz.evaluate((e) => e.tagName)) === 'SELECT') await tz.selectOption('Asia/Seoul');
      else await lap.p.getByRole('button', { name: '이 기기 시간대 선택' }).click();
      await lap.p.getByRole('button', { name: '저장', exact: true }).click();
      await lap.p.waitForTimeout(2000);
      await goto(lap, '/calendar?view=week&date=2027-01-20');
      const t = await text(lap.p, 'body');
      const sr = await srTexts(lap);
      const ny = sr.find((x) => x.startsWith('NY 팀 주간 점검')) || '';
      const daily = sr.find((x) => x.startsWith('데일리 스탠드업')) || '';
      return { ok: /23:00/.test(ny) && /22:30 ~ 22:45/.test(daily) && !/시간대.*다릅니다/.test(t), note: `${ny} | ${daily}`, shot: await shot(lap.p, 'tz_changed') };
    });
    await check('2b 다시 뉴욕으로', "다시 America/New_York으로 바꾸면 '데일리 스탠드업'이 08:30~08:45로 돌아온다", async () => {
      await api(lap, 'PATCH', '/me', { timeZone: 'America/New_York' });
      const occ = JSON.stringify((await api(lap, 'GET', '/calendar/occurrences?from=2027-01-20&to=2027-01-20')).body);
      return { ok: occ.includes('2027-01-20T08:30:00-05:00'), note: (occ.match(/2027-01-20T0\d:\d\d:00-05:00/) || ['없음'])[0] };
    });
    await check('4 로그아웃', '로그아웃하면 이 기기 세션만 끝나고 로그인 화면으로 간다', async () => {
      await goto(lap, '/account');
      await lap.p.getByRole('button', { name: '로그아웃' }).first().click();
      await lap.p.waitForTimeout(2000);
      return { ok: /\/login/.test(lap.p.url()), note: lap.p.url(), shot: await shot(lap.p, 'logged_out') };
    });
    await jisu.ctx.close(); await lap.ctx.close();

    cur = 'SC-14';
    const mh = await quickUser('minho14', '김민호', 'Asia/Seoul');
    const newEmail = mh.loginId + '@example.org';
    let changeLink = null;
    const requestChange = async (addr) => {
      await goto(mh, '/account/security');
      const sec = await section(mh, '이메일 변경');
      await sec.getByLabel(/새 이메일 주소/).fill(addr);
      await sec.getByLabel(/현재 비밀번호/).fill(PW);
      await sec.getByRole('button', { name: '인증 메일 보내기' }).click();
      await mh.p.waitForTimeout(2000);
      return text(mh.p, 'main');
    };
    await check('1 이메일 변경 요청', '현재 비밀번호를 확인받아 새 주소로 인증 링크를 보내고, 회원 정보에는 기존 주소만 보인다', async () => {
      const t0 = Date.now();
      const t = await requestChange(newEmail);
      const sh = await shot(mh.p, 'email_change_sent');
      changeLink = (await mailText(newEmail, CHANGE_LINK, { after: t0 - 1000 }))?.value;
      const me = (await api(mh, 'GET', '/me')).body;
      return { ok: /인증 메일을 보냈습니다/.test(t) && !!changeLink && me.email === mh.email, note: t.slice(0, 150), shot: sh };
    });
    await check('2 변경 전 재설정', '링크를 열기 전 재설정 메일은 기존 주소로 간다', async () => {
      const t0 = Date.now();
      await api(mh, 'POST', '/password-resets', { loginIdOrEmail: mh.loginId });
      const old = await mailText(mh.email, RESET_LINK, { after: t0 - 1000 });
      return { ok: !!old, note: old ? '기존 주소로 수신' : '기존 주소에 메일 없음' };
    });
    await check('3 링크로 변경 완료', '새 주소의 링크를 열면 이메일이 바뀐다', async () => {
      await mh.p.goto('about:blank');
      await mh.p.goto(changeLink);
      await mh.p.waitForTimeout(3000);
      const t = await text(mh.p, 'main');
      const sh = await shot(mh.p, 'email_changed');
      const me = (await api(mh, 'GET', '/me')).body;
      return { ok: me.email === newEmail, note: t.slice(0, 120), shot: sh };
    });
    await check('1b 다른 회원이 쓰는 주소', '화면은 정상 요청과 같은 안내이고 정보는 바뀌지 않는다', async () => {
      const other = await quickUser('other14', '다른회원', 'Asia/Seoul');
      const t = await requestChange(other.email);
      const sh = await shot(mh.p, 'email_change_taken');
      const me = (await api(mh, 'GET', '/me')).body;
      await other.ctx.close();
      return { ok: /인증 메일을 보냈습니다/.test(t) && me.email === newEmail, note: t.slice(0, 120), shot: sh };
    });
    await mh.ctx.close();

    cur = 'SC-15';
    const d15 = await quickUser('doyun15', '한도윤', 'Asia/Seoul');
    const j15 = await quickUser('jisu15', '이지수', 'America/New_York');
    const m15 = await quickUser('minho15', '김민호', 'Asia/Seoul');
    const s15 = await quickUser('sujin15', '박수진', 'Asia/Seoul');
    await addCategory(d15, '디자인');
    await addSchedule(d15, { title: '도윤 디자인 마감', categoryId: await categoryId(d15, '디자인'), period: timed('2027-05-04', '10:00', '2027-05-04', '11:00') });
    await share(j15, d15, ['디자인']);
    await share(d15, m15, ['기본']);
    await share(m15, d15, null, '민호가 도윤에게');
    await share(d15, s15, null, '도윤이 수진에게');
    await check('1 탈퇴 안내', '탈퇴를 고르면 삭제·철회·취소와 되돌릴 수 없다는 안내를 보이고 비밀번호를 다시 확인받는다', async () => {
      await goto(d15, '/account/security');
      await (await section(d15, '회원 탈퇴')).getByRole('button', { name: '회원 탈퇴' }).click();
      await d15.p.waitForTimeout(800);
      const t = await text(d15.p, 'body');
      return { ok: /되돌릴 수 없/.test(t) && (await d15.p.getByRole('dialog').getByLabel(/비밀번호 확인/).count()) > 0, note: t.slice(0, 200), shot: await shot(d15.p, 'withdraw_dialog') };
    });
    await check('1a 틀린 비밀번호', '비밀번호를 틀리면 탈퇴되지 않는다', async () => {
      await d15.p.getByRole('dialog').getByLabel(/비밀번호 확인/).fill('Wrong#Pass1');
      await d15.p.getByRole('button', { name: '탈퇴하기' }).click();
      await d15.p.waitForTimeout(1500);
      const sh = await shot(d15.p, 'withdraw_wrong_pw');
      const me = await api(d15, 'GET', '/me');
      return { ok: me.status === 200, note: 'GET /me ' + me.status, shot: sh };
    });
    await check('2 탈퇴', '비밀번호를 넣어 탈퇴하면 로그인이 끝난다', async () => {
      await d15.p.getByRole('dialog').getByLabel(/비밀번호 확인/).fill(PW);
      await d15.p.getByRole('button', { name: '탈퇴하기' }).click();
      await d15.p.waitForTimeout(2500);
      const sh = await shot(d15.p, 'withdrawn');
      const me = await api(d15, 'GET', '/me');
      return { ok: me.status === 401 && !/\/account/.test(d15.p.url()), note: `URL ${d15.p.url()}, GET /me ${me.status}`, shot: sh };
    });
    await check('3 요청자 화면', "지수의 공유 관계 화면에 '철회됨'(회원 탈퇴), 상대 '탈퇴한 회원'이 보이고 도윤의 일정이 사라진다", async () => {
      await goto(j15, '/sharing/shares');
      const t = await text(j15.p, 'main');
      const sh = await shot(j15.p, 'requester_after_withdraw');
      const list = (await api(j15, 'GET', '/schedules')).body.items.filter((x) => x.access !== 'OWNER');
      return { ok: /회원 탈퇴/.test(t) && /탈퇴한 회원/.test(t) && list.length === 0, note: t.slice(0, 220), shot: sh };
    });
    await check('4 민호·수진 화면', "민호의 보낸 요청은 '취소됨'·'탈퇴한 회원', 수진의 받은 요청에서 도윤의 요청이 사라진다", async () => {
      await goto(m15, '/sharing/sent');
      const t = await text(m15.p, 'main');
      const sh = await shot(m15.p, 'sent_canceled_withdrawn');
      const recv = (await api(s15, 'GET', '/share-requests/received')).body.items;
      return { ok: /취소됨/.test(t) && /탈퇴한 회원/.test(t) && recv.length === 0, note: t.slice(0, 200), shot: sh };
    });
    await check('5 재가입', '탈퇴한 식별자로는 다시 가입할 수 없고 새 식별자와 같은 이메일로는 가입된다', async () => {
      const u = await newUser('Asia/Seoul');
      const a = await api(u, 'POST', '/signups', { loginId: d15.loginId, email: 'x_' + d15.email, password: PW, displayName: '한도윤', timeZone: 'Asia/Seoul' });
      const b = await api(u, 'POST', '/signups', { loginId: lid('doyunb'), email: d15.email, password: PW, displayName: '한도윤', timeZone: 'Asia/Seoul' });
      await u.ctx.close();
      return { ok: a.status === 409 && (b.status === 202 || b.status === 201), note: `옛 식별자 ${a.status} ${a.body?.code || ''}, 새 식별자 ${b.status}` };
    });
    for (const u of [d15, j15, m15, s15]) await u.ctx.close();
  }

  // =====================================================================
  // 묶음: category (SC-20, SC-21)
  // =====================================================================
  async function category() {
    cur = 'SC-20';
    const su = await quickUser('sujin20', '박수진', 'Asia/Seoul');
    const add = async (n) => {
      await su.p.getByLabel('새 카테고리').fill(n);
      await su.p.getByRole('button', { name: '추가', exact: true }).click();
      await su.p.waitForTimeout(1200);
      return text(su.p, 'main');
    };
    const names = async () => (await api(su, 'GET', '/categories')).body.items.map((c) => c.name);
    const renameUI = async (from, to) => {
      await su.p.getByRole('listitem').filter({ hasText: from }).getByRole('button', { name: '이름 수정' }).click();
      await su.p.getByLabel('카테고리 이름').fill(to);
      await su.p.getByRole('button', { name: '저장', exact: true }).click();
      await su.p.waitForTimeout(1200);
    };
    await check('1 기본만', "'기본'만 있고 삭제·이름 변경 수단이 없다", async () => {
      await goto(su, '/categories');
      const t = await text(su.p, 'main');
      return { ok: /기본/.test(t) && /이름 변경과 삭제를 할 수 없습니다/.test(t), note: t.slice(0, 150), shot: await shot(su.p, 'only_default') };
    });
    await check('2~4 추가·공백·대소문자', "'운동' 추가, '  Study  '는 'Study'로 저장, 'study'는 같은 이름이라 거부", async () => {
      await add('운동'); await add('  Study  ');
      const t = await add('study');
      const sh = await shot(su.p, 'duplicate_case');
      const n = await names();
      return { ok: n.includes('운동') && n.includes('Study') && !n.includes('study'), note: JSON.stringify(n) + ' / ' + t.slice(0, 100), shot: sh };
    });
    await check('2a 경계', '21자·공백만·기본은 거부하고 20자는 통과', async () => {
      await add('가'.repeat(21)); await add('   '); await add('기본'); await add('나'.repeat(20));
      const sh = await shot(su.p, 'name_bounds');
      const n = await names();
      return { ok: !n.includes('가'.repeat(21)) && n.includes('나'.repeat(20)) && n.filter((x) => x === '기본').length === 1 && !n.includes(''), note: JSON.stringify(n), shot: sh };
    });
    await check('5 자기 이름 대소문자 변경', "'Study'를 'STUDY'로 바꾸는 것은 허용", async () => {
      await renameUI('Study', 'STUDY');
      return { ok: (await names()).includes('STUDY'), shot: await shot(su.p, 'rename_case') };
    });
    await check('6 이름 변경과 첫 글자', "'운동'을 '헬스'로 바꾸면 소속 일정의 캘린더 첫 글자가 '헬'로 바뀐다", async () => {
      await addSchedule(su, { title: '아침 운동', categoryId: await categoryId(su, '운동'), period: timed('2027-03-03', '07:00', '2027-03-03', '08:00') });
      await goto(su, '/categories');
      await renameUI('운동', '헬스');
      await goto(su, '/calendar?view=week&date=2027-03-03');
      const t = await text(su.p, 'main');
      return { ok: (await names()).includes('헬스') && /헬/.test(t), shot: await shot(su.p, 'initial_changed') };
    });
    await check('6a 첫 글자 같은 카테고리', "'학교'와 '학원'을 함께 둘 수 있다", async () => {
      const a = await addCategory(su, '학교'); const b = await addCategory(su, '학원');
      return { ok: a.status === 201 && b.status === 201, note: `${a.status}, ${b.status}` };
    });
    await su.ctx.close();

    cur = 'SC-21';
    const minho = await quickUser('minho21', '김민호', 'Asia/Seoul');
    const jisu = await quickUser('jisu21', '이지수', 'America/New_York');
    const doyun = await quickUser('doyun21', '한도윤', 'Asia/Seoul');
    await addCategory(minho, '출장'); await addCategory(minho, '교육');
    const edu = await categoryId(minho, '교육');
    for (let i = 1; i <= 4; i++) await addSchedule(minho, { title: '교육 ' + i, categoryId: edu, period: timed(`2027-03-0${i}`, '10:00', `2027-03-0${i}`, '11:00') });
    await share(jisu, minho, ['출장', '교육']);
    await share(doyun, minho, ['교육']);
    await check('1a 기본 삭제 불가', "'기본'에는 삭제 수단이 없고 직접 요청도 거부된다", async () => {
      const r = await api(minho, 'DELETE', `/categories/${await categoryId(minho, '기본')}`);
      return { ok: r.status >= 400, note: `DELETE 기본 → ${r.status} ${r.body?.code || ''}` };
    });
    await check('1 삭제 영향 안내', "'교육' 삭제를 고르면 일정 4건 이동, 지수 범위 축소, 도윤 공유 종료를 안내하고 확인을 받는다", async () => {
      await goto(minho, '/categories');
      await minho.p.getByRole('listitem').filter({ hasText: '교육' }).getByRole('button', { name: '삭제' }).click();
      await minho.p.waitForTimeout(1500);
      const t = await text(minho.p, '[role=dialog], [role=alertdialog]');
      return { ok: /4/.test(t) && /이지수/.test(t) && /한도윤/.test(t), note: t.slice(0, 300), shot: await shot(minho.p, 'delete_impact') };
    });
    await check('1c 확인 단계 취소', '취소하면 아무것도 바뀌지 않는다', async () => {
      await dlgOf(minho).getByRole('button', { name: '취소' }).click();
      await minho.p.waitForTimeout(800);
      return { ok: !!(await categoryId(minho, '교육')) };
    });
    await check('2 삭제 확정', "일정 4건은 '기본'으로 옮겨지고, 지수와의 관계는 {출장}, 도윤과의 관계는 철회됨(범위 소멸)", async () => {
      await minho.p.getByRole('listitem').filter({ hasText: '교육' }).getByRole('button', { name: '삭제' }).click();
      await minho.p.waitForTimeout(1200);
      await dlgOf(minho).getByRole('button', { name: /삭제/ }).last().click();
      await minho.p.waitForTimeout(2000);
      const sh = await shot(minho.p, 'deleted');
      const items = (await api(minho, 'GET', '/schedules')).body.items.filter((x) => x.title.startsWith('교육 '));
      const js = JSON.stringify((await api(jisu, 'GET', '/shares')).body);
      return { ok: items.length === 4 && items.every((x) => x.category.name === '기본') && js.includes('출장') && !js.includes('교육'), note: js.slice(0, 200), shot: sh };
    });
    await check('3 지수 조회', "옮겨진 일정은 보이지 않고 카테고리 필터에서 '김민호 / 교육'이 사라진다", async () => {
      const f = (await api(jisu, 'GET', '/schedule-filters')).body;
      const list = (await api(jisu, 'GET', '/schedules')).body.items.filter((x) => x.title.startsWith('교육 '));
      return { ok: list.length === 0 && !f.categories.some((c) => c.name === '교육'), note: JSON.stringify(f.categories.map((c) => c.name)) };
    });
    await check('4 도윤 조회', "민호의 일정과 공유자 '김민호'가 사라지고 공유 관계 화면에 철회됨(범위 소멸)", async () => {
      await goto(doyun, '/sharing/shares');
      const t = await text(doyun.p, 'main');
      const sh = await shot(doyun.p, 'scope_vanished');
      const f = (await api(doyun, 'GET', '/schedule-filters')).body;
      return { ok: /범위 소멸/.test(t) && !f.sharers.some((x) => x.displayName === '김민호'), note: t.slice(0, 200), shot: sh };
    });
    for (const u of [minho, jisu, doyun]) await u.ctx.close();
  }

  // =====================================================================
  // 묶음: schedule (SC-30 ~ SC-35)
  // =====================================================================
  async function schedule() {
    cur = 'SC-30';
    const su = await quickUser('sujin30', '박수진', 'Asia/Seoul');
    await check('1 날짜를 눌러 등록', '월뷰에서 3/5를 누르면 시작·종료 일자에 2027-03-05가 채워진다', async () => {
      await goto(su, '/calendar?view=month&date=2027-03-05');
      const cell = su.p.locator('[data-date="2027-03-05"]').first();
      const box = await cell.boundingBox();
      await cell.click({ position: { x: Math.min(10, box.width / 2), y: Math.min(box.height - 6, 40) } });
      await su.p.waitForTimeout(1200);
      if (!(await su.p.getByRole('dialog').getByLabel('시작 일자').count())) {
        // 모바일은 날짜를 누르면 선택만 되고, [+ 이 날 일정 등록]으로 폼을 연다
        const dayAdd = su.p.getByRole('button', { name: /이 날 일정 등록/ });
        await ((await dayAdd.count()) ? dayAdd.first() : su.p.getByRole('button', { name: /^(\+ )?일정 등록$/ }).first()).click();
        await su.p.waitForTimeout(1200);
      }
      const d = su.p.getByRole('dialog');
      const sd = await d.getByLabel('시작 일자').inputValue();
      const ed = await d.getByLabel('종료 일자').inputValue();
      return { ok: sd === '2027-03-05' && ed === '2027-03-05', note: `${sd} ~ ${ed}`, shot: await shot(su.p, 'form_prefilled') };
    });
    await check('2a 시작 시각만', '시간은 둘 다 넣거나 둘 다 비워야 한다고 거부한다', async () => {
      await fillForm(su.p, { title: '치과 예약', startTime: '10:00', endTime: '' });
      await su.p.getByRole('dialog').getByRole('button', { name: '저장', exact: true }).click();
      await su.p.waitForTimeout(1200);
      const t = await text(su.p, '[role=dialog]');
      return { ok: /시각/.test(t) && (await api(su, 'GET', '/schedules')).body.items.length === 0, note: t.slice(0, 200), shot: await shot(su.p, 'only_start_time') };
    });
    await check('2 카테고리 미선택', "'치과 예약' 10:00~11:00을 카테고리 없이 저장하면 '기본'으로 등록된다", async () => {
      await fillForm(su.p, { endTime: '11:00' });
      await saveForm(su);
      const it = (await api(su, 'GET', '/schedules')).body.items.find((x) => x.title === '치과 예약');
      return { ok: it?.category.name === '기본' && it.period.start === '2027-03-05T10:00:00+09:00', note: JSON.stringify(it?.period) };
    });
    await check('2b·2c 입력 경계', '종료 일자가 시작보다 앞서거나 제목 101자·메모 1,001자는 입력 옆 안내와 함께 거부하고 값을 유지한다', async () => {
      await openCreate(su, '/calendar?view=month&date=2027-03-05');
      await fillForm(su.p, { title: '가'.repeat(101), startDate: '2027-03-05', endDate: '2027-03-04', memo: 'm'.repeat(1001) });
      await su.p.getByRole('dialog').getByRole('button', { name: '저장', exact: true }).click();
      await su.p.waitForTimeout(1500);
      const t = await text(su.p, '[role=dialog]');
      const kept = (await su.p.getByRole('dialog').getByLabel('제목').inputValue()).length;
      const sh = await shot(su.p, 'input_bounds');
      const n = (await api(su, 'GET', '/schedules')).body.items.length;
      await su.p.keyboard.press('Escape');
      return { ok: /제목/.test(t) && kept >= 100 && n === 1, note: `제목 유지 길이 ${kept} / ${t.slice(0, 200)}`, shot: sh };
    });
    await check('3 여러 날 종일', "'제주 여행' 03-19~03-21 시간 없음은 종일 일정으로 월뷰에 3일에 걸쳐 보인다", async () => {
      await openCreate(su, '/calendar?view=month&date=2027-03-05');
      await fillForm(su.p, { title: '제주 여행', allDay: true, startDate: '2027-03-19', endDate: '2027-03-21' });
      await saveForm(su);
      await goto(su, '/calendar?view=month&date=2027-03-19');
      const sh = await shot(su.p, 'multi_day');
      const it = (await api(su, 'GET', '/schedules')).body.items.find((x) => x.title === '제주 여행');
      return { ok: !!it?.period.allDay && it.period.endDate === '2027-03-21', note: JSON.stringify(it?.period), shot: sh };
    });
    await check('4 길이 0 일정', "'과제 제출 마감' 03-10 23:59~23:59는 시작=종료로 허용된다", async () => {
      const r = await api(su, 'POST', '/schedules', { title: '과제 제출 마감', period: timed('2027-03-10', '23:59', '2027-03-10', '23:59') });
      return { ok: r.status === 201, note: 'HTTP ' + r.status };
    });
    await su.ctx.close();

    cur = 'SC-31';
    const s31 = await quickUser('sujin31', '박수진', 'Asia/Seoul');
    await addCategory(s31, '헬스');
    await check('1 매주 월·수·금', '매주 반복에서 시작 요일 월요일은 자동 선택·해제 불가, 수·금을 더해 무기한 저장', async () => {
      await openCreate(s31, '/calendar?view=month&date=2027-03-01');
      await fillForm(s31.p, { title: '헬스 PT', category: '헬스', startDate: '2027-03-01', startTime: '07:00', endDate: '2027-03-01', endTime: '08:00', recurrence: '매주', weekdays: ['수', '금'] });
      const mon = s31.p.getByRole('dialog').getByRole('checkbox', { name: /^월/ });
      const fixed = (await mon.isChecked()) && (await mon.isDisabled());
      const sh = await shot(s31.p, 'weekly_mwf');
      await saveForm(s31);
      const it = (await api(s31, 'GET', '/schedules')).body.items.find((x) => x.title === '헬스 PT');
      return { ok: fixed && JSON.stringify(it?.recurrence?.weekdays) === '["MON","WED","FRI"]', note: JSON.stringify(it?.recurrence), shot: sh };
    });
    await check('2 매월 31일 보정', "'월세 이체' 03-31 매월은 04-30이고 2028-02는 02-29로 보정된다", async () => {
      await addSchedule(s31, { title: '월세 이체', period: allDay('2027-03-31', '2027-03-31'), recurrence: { frequency: 'MONTHLY', weekdays: [], end: { type: 'NONE', untilDate: null } } });
      const a = JSON.stringify((await api(s31, 'GET', '/calendar/occurrences?from=2027-04-01&to=2027-05-12')).body);
      const b = JSON.stringify((await api(s31, 'GET', '/calendar/occurrences?from=2028-02-01&to=2028-03-13')).body);
      return { ok: a.includes('2027-04-30') && b.includes('2028-02-29'), note: `04-30=${a.includes('2027-04-30')}, 2028-02-29=${b.includes('2028-02-29')}` };
    });
    await check('3 반복 종료일 포함', "'학기 수업' 화·목, 종료일 06-17이면 06-17 회차까지 포함한다", async () => {
      await addSchedule(s31, { title: '학기 수업', period: timed('2027-03-02', '13:00', '2027-03-02', '15:00'), recurrence: { frequency: 'WEEKLY', weekdays: ['TUE', 'THU'], end: { type: 'UNTIL_DATE', untilDate: '2027-06-17' } } });
      const a = JSON.stringify((await api(s31, 'GET', '/calendar/occurrences?from=2027-06-13&to=2027-06-26')).body);
      return { ok: a.includes('2027-06-17') && !a.includes('2027-06-22'), note: '06-17 포함=' + a.includes('2027-06-17') };
    });
    await check('3a 종료일이 시작보다 앞섬', '반복 종료일을 시작 일자보다 앞으로 넣으면 저장을 거부한다', async () => {
      await openCreate(s31, '/calendar?view=month&date=2027-03-01');
      await fillForm(s31.p, { title: '학기 수업2', startDate: '2027-03-02', startTime: '13:00', endDate: '2027-03-02', endTime: '15:00', recurrence: '매주', untilDate: '2027-03-01' });
      await s31.p.getByRole('dialog').getByRole('button', { name: '저장', exact: true }).click();
      await s31.p.waitForTimeout(1500);
      const t = await text(s31.p, '[role=dialog]');
      const sh = await shot(s31.p, 'until_before_start');
      await s31.p.keyboard.press('Escape');
      return { ok: /반복 종료일은 시작 일자와 같거나 뒤/.test(t), note: t.slice(0, 160), shot: sh };
    });
    await check('1a 회차 겹침', '매일 반복을 2일 종일로 저장하면 거부, 22:00~다음 날 06:00은 허용', async () => {
      const a = await api(s31, 'POST', '/schedules', { title: '겹침', period: allDay('2027-03-01', '2027-03-02'), recurrence: DAILY });
      const b = await api(s31, 'POST', '/schedules', { title: '야간', period: timed('2027-03-01', '22:00', '2027-03-02', '06:00'), recurrence: DAILY });
      return { ok: a.status === 422 && b.status === 201, note: `2일 종일 ${a.status} ${a.body?.code || ''}, 22~06시 ${b.status}` };
    });
    await check('4 목록과 캘린더', '목록에는 반복 일정이 1건씩, 캘린더에는 회차마다 나온다', async () => {
      await goto(s31, '/schedules');
      const t = await text(s31.p, 'main');
      const sh = await shot(s31.p, 'list_recurring', { full: true });
      await goto(s31, '/calendar?view=week&date=2027-03-01');
      const sr = (await srTexts(s31)).filter((x) => x.startsWith('헬스 PT'));
      const sh2 = await shot(s31.p, 'week_occurrences');
      const n = (t.match(/헬스 PT/g) || []).length;
      return { ok: n === 1 && sr.length === 3, note: `목록 ${n}건, 주뷰 회차 ${sr.length}개`, shot: `${sh}, ${sh2}` };
    });

    cur = 'SC-32';
    const pt = (await api(s31, 'GET', '/schedules')).body.items.find((x) => x.title === '헬스 PT');
    const doneCount = async () => (JSON.stringify((await api(s31, 'GET', '/calendar/occurrences?from=2027-02-28&to=2027-03-06')).body).match(/"completed":true/g) || []).length;
    await check('1 회차 완료', '03-01, 03-03 회차에 완료를 표시하면 그 회차만 완료로 기록된다', async () => {
      let sh = '';
      for (const d of ['2027-03-01', '2027-03-03']) {
        await goto(s31, `/calendar?view=week&date=${d}&schedule=${pt.id}&occurrence=${d}`);
        await s31.p.getByRole('dialog').getByRole('button', { name: '완료로 표시' }).click();
        await s31.p.waitForTimeout(1500);
        sh = await shot(s31.p, 'occurrence_completed');
      }
      const n = await doneCount();
      return { ok: n === 2, note: `완료 회차 ${n}개`, shot: sh };
    });
    await check('3 회차만 수정 불가', '특정 회차만 수정하는 수단은 없고 전체 수정만 있다', async () => {
      const t = await text(s31.p, '[role=dialog]');
      const btns = (await s31.p.getByRole('dialog').getByRole('button').allInnerTexts()).join(',');
      return { ok: !/이 회차만/.test(t), note: '상세 버튼: ' + btns };
    });
    await check('4 시각만 전체 수정', '18:00~19:00으로 바꾸면 확인 없이 저장되고 완료 기록이 유지된다', async () => {
      await goto(s31, `/calendar?view=week&date=2027-03-01&schedule=${pt.id}&edit=1`);
      await s31.p.getByRole('dialog').getByLabel('제목').waitFor();
      await fillForm(s31.p, { startTime: '18:00', endTime: '19:00' });
      await s31.p.getByRole('dialog').getByRole('button', { name: '저장', exact: true }).click();
      await s31.p.waitForTimeout(2000);
      const confirmShown = await s31.p.getByRole('button', { name: '기록 삭제하고 저장' }).count();
      const it = (await api(s31, 'GET', `/schedules/${pt.id}`)).body;
      return { ok: confirmShown === 0 && (await doneCount()) === 2 && it.period.start === '2027-03-01T18:00:00+09:00', note: `확인 창=${confirmShown}, ${it.period.start}` };
    });
    await check('4a 요일 변경 시 확인', '시작 03-02·화목으로 바꾸면 완료 기록 2건 삭제 확인을 받고, 취소하면 저장되지 않는다', async () => {
      await goto(s31, `/calendar?view=week&date=2027-03-01&schedule=${pt.id}&edit=1`);
      const d = s31.p.getByRole('dialog');
      await d.getByLabel('제목').waitFor();
      await fillForm(s31.p, { startDate: '2027-03-02', endDate: '2027-03-02' });
      for (const w of ['수', '금']) { const c = d.getByRole('checkbox', { name: new RegExp('^' + w) }); if (await c.isChecked()) await c.click(); }
      const thu = d.getByRole('checkbox', { name: /^목/ }); if (!(await thu.isChecked())) await thu.click();
      await d.getByRole('button', { name: '저장', exact: true }).click();
      await s31.p.waitForTimeout(2000);
      const t = await text(s31.p, 'body');
      const sh = await shot(s31.p, 'completion_delete_confirm');
      const has = await s31.p.getByRole('button', { name: '기록 삭제하고 저장' }).count();
      const cancel = s31.p.getByRole('button', { name: /^(취소|저장하지 않음)$/ });
      if (await cancel.count()) await cancel.last().click();
      await s31.p.waitForTimeout(1000);
      const after = (await api(s31, 'GET', `/schedules/${pt.id}`)).body;
      return { ok: has > 0 && /2/.test(t) && after.period.start.startsWith('2027-03-01') && (await doneCount()) === 2, note: (t.match(/완료 기록[^.]*\./) || [t.slice(0, 160)])[0], shot: sh };
    });
    await s31.ctx.close();

    cur = 'SC-33';
    const s33 = await quickUser('sujin33', '박수진', 'Asia/Seoul');
    const dent = await addSchedule(s33, { title: '치과 예약', period: timed('2027-03-05', '10:00', '2027-03-05', '11:00') });
    await addSchedule(s33, { title: '헬스 PT', period: timed('2027-03-01', '07:00', '2027-03-01', '08:00'), recurrence: { frequency: 'WEEKLY', weekdays: ['MON', 'WED', 'FRI'], end: { type: 'NONE', untilDate: null } } });
    await check('2~3 날짜 칸으로 끌기', "'치과 예약'을 03-09 칸에 놓으면 2027-03-09 10:00~11:00으로 바뀌고 1초 안에 성공을 알린다", async () => {
      await goto(s33, '/calendar?view=month&date=2027-03-05');
      const o = { shotName: 'dragging' };
      const label = await dragTo(s33, '치과 예약', s33.p.locator('[data-date="2027-03-09"]').first(), o);
      const t = await text(s33.p, 'body');
      const sh = await shot(s33.p, 'dropped');
      const it = (await api(s33, 'GET', `/schedules/${dent.id}`)).body;
      return { ok: it.period.start === '2027-03-09T10:00:00+09:00' && /옮겼습니다/.test(t), note: `끌기 라벨: ${label.slice(0, 80)} / ${JSON.stringify(it.period)}`, shot: `${o.shotFile}, ${sh}` };
    });
    await check('1 쓸어 스크롤', '끌기가 아닌 쓸기는 화면 스크롤이고 일정은 움직이지 않는다', async () => {
      if (VP !== 'mobile') return { ok: null, note: '터치 기기 전용 단계(모바일에서 실행)' };
      await goto(s33, '/calendar?view=month&date=2027-03-05');
      const box = await chipOf(s33, '치과 예약').boundingBox();
      const cdp = await s33.ctx.newCDPSession(s33.p);
      const x = box.x + box.width / 2, y = box.y + box.height / 2;
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
      for (let k = 1; k <= 8; k++) { await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: y - k * 25 }] }); await s33.p.waitForTimeout(16); }
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      await s33.p.waitForTimeout(1500);
      const it = (await api(s33, 'GET', `/schedules/${dent.id}`)).body;
      return { ok: it.period.start === '2027-03-09T10:00:00+09:00', note: '쓸기 뒤 일정 ' + it.period.start };
    });
    await check('4 주뷰 15분 단위', '주뷰에서 끌면서 라벨이 14:00 ~ 15:00을 가리킬 때 놓으면 15분 단위로 14:00~15:00이 된다', async () => {
      await goto(s33, '/calendar?view=week&date=2027-03-09');
      await s33.p.locator('[data-time="12:00:00"]').first().evaluate((e) => e.scrollIntoView({ block: 'center' }));
      await s33.p.waitForTimeout(500);
      const r14 = await s33.p.locator('[data-time="14:00:00"]').first().boundingBox();
      const day = await s33.p.locator('[data-date="2027-03-09"]').last().boundingBox();
      const b = await chipOf(s33, '치과 예약').boundingBox();
      const x0 = b.x + b.width / 2, y0 = b.y + b.height / 2, tx = day.x + day.width / 2;
      const seen = [];
      const labelNow = async () => ((await s33.p.locator('[role=status]').allInnerTexts()).join('').match(/(\d{2}:\d{2}) ~ \d{2}:\d{2}/) || ['', ''])[1];
      // 실제 사용자처럼 라벨을 보며 조금씩 내려 14:00이 보이면 놓는다
      let cdp = null, found = false, sh = '';
      if (VP === 'mobile') {
        cdp = await s33.ctx.newCDPSession(s33.p);
        await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: x0, y: y0 }] });
        await s33.p.waitForTimeout(900);
      } else { await s33.p.mouse.move(x0, y0); await s33.p.mouse.down(); await s33.p.mouse.move(x0 + 5, y0, { steps: 3 }); }
      for (let y = r14.y - 48; y <= r14.y + 72 && !found; y += 4) {
        if (cdp) await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x: tx, y }] });
        else await s33.p.mouse.move(tx, y, { steps: 2 });
        await s33.p.waitForTimeout(60);
        const l = await labelNow();
        if (seen[seen.length - 1] !== l) seen.push(l);
        if (l === '14:00') { found = true; sh = await shot(s33.p, 'week_dragging_14'); }
      }
      if (cdp) await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      else await s33.p.mouse.up();
      await s33.p.waitForTimeout(2000);
      const it = (await api(s33, 'GET', `/schedules/${dent.id}`)).body;
      const sh2 = await shot(s33.p, 'week_dropped');
      const steps = seen.filter(Boolean);
      const all15 = steps.every((t) => Number(t.slice(3)) % 15 === 0);
      return { ok: found && all15 && it.period.start === '2027-03-09T14:00:00+09:00' && it.period.end === '2027-03-09T15:00:00+09:00', note: `끌기 중 라벨 변화: ${steps.join(' → ')} / 저장 ${it.period.start}`, shot: `${sh}, ${sh2}` };
    });
    await check('4b 제자리에 놓기(결함 2 회귀 확인)', '일정을 끌고 나갔다가 같은 자리에 놓으면 시각이 바뀌지 않는다(칩의 가운데·위쪽·아래쪽 어디를 잡아도)', async () => {
      const res = [];
      let sh = '';
      for (const grab of ['center', 'top', 'bottom']) {
        const title = '제자리 ' + grab;
        const c = await addSchedule(s33, { title, period: timed('2027-03-10', '10:00', '2027-03-10', '11:00') });
        await goto(s33, '/calendar?view=week&date=2027-03-10');
        await s33.p.locator('[data-time="11:00:00"]').first().evaluate((e) => e.scrollIntoView({ block: 'center' }));
        await s33.p.waitForTimeout(500);
        const b = await chipOf(s33, title).locator('xpath=..').boundingBox();
        const x = b.x + b.width / 2, y = grab === 'center' ? b.y + b.height / 2 : grab === 'top' ? b.y + 4 : b.y + b.height - 4;
        let label = '';
        if (VP === 'mobile') {
          const cdp = await s33.ctx.newCDPSession(s33.p);
          await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
          await s33.p.waitForTimeout(900);
          for (let k = 1; k <= 8; k++) { await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: y + k * 8 }] }); await s33.p.waitForTimeout(30); }
          for (let k = 7; k >= 0; k--) { await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: y + k * 8 }] }); await s33.p.waitForTimeout(30); }
          await s33.p.waitForTimeout(250);
          label = (await s33.p.locator('[role=status]').allInnerTexts()).join('');
          if (grab === 'top') sh = await shot(s33.p, 'drop_in_place_shift');
          await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
        } else {
          await s33.p.mouse.move(x, y); await s33.p.mouse.down();
          await s33.p.mouse.move(x, y + 60, { steps: 8 }); await s33.p.waitForTimeout(150);
          await s33.p.mouse.move(x, y, { steps: 8 }); await s33.p.waitForTimeout(250);
          label = (await s33.p.locator('[role=status]').allInnerTexts()).join('');
          if (grab === 'top') sh = await shot(s33.p, 'drop_in_place_shift');
          await s33.p.mouse.up();
        }
        await s33.p.waitForTimeout(1800);
        const after = (await api(s33, 'GET', `/schedules/${c.id}`)).body.period.start.slice(11, 16);
        res.push({ grab, after, label: (label.match(/\d{2}:\d{2} ~ \d{2}:\d{2}/) || [''])[0] });
        await api(s33, 'DELETE', `/schedules/${c.id}`);
      }
      return { ok: res.every((r) => r.after === '10:00'), note: '원래 10:00~11:00. ' + res.map((r) => `${r.grab} 잡기 → 끌기 라벨 ${r.label}, 저장 ${r.after}`).join(' / '), shot: sh };
    });
    await check('2a 반복 회차 끌기 불가', "'헬스 PT' 회차는 끌기가 시작되지 않는다", async () => {
      await goto(s33, '/calendar?view=month&date=2027-03-05');
      const label = await dragTo(s33, '헬스 PT', s33.p.locator('[data-date="2027-03-11"]').first());
      const it = (await api(s33, 'GET', '/schedules')).body.items.find((x) => x.title === '헬스 PT');
      return { ok: !/이동합니다/.test(label) && it.period.start.startsWith('2027-03-01'), note: `라벨: "${label.slice(0, 60)}"` };
    });
    await s33.ctx.close();

    cur = 'SC-34';
    const ny = await quickUser('jisu34', '이지수', 'America/New_York');
    await check('1~2 DST 시작일 반복 회차', '매일 02:30~04:00(03-08~03-19)의 03-14 회차는 03:30~05:00, 03-15부터 02:30~04:00', async () => {
      await addSchedule(ny, { title: '서울 회의 대응', period: timed('2027-03-08', '02:30', '2027-03-08', '04:00'), recurrence: { frequency: 'DAILY', weekdays: [], end: { type: 'UNTIL_DATE', untilDate: '2027-03-19' } } });
      await goto(ny, '/calendar?view=week&date=2027-03-14');
      const sr = (await srTexts(ny)).filter((x) => x.startsWith('서울 회의 대응'));
      const sh = await shot(ny.p, 'dst_week');
      const d14 = sr.find((x) => x.includes('2027-03-14')) || '';
      const d15 = sr.find((x) => x.includes('2027-03-15')) || '';
      return { ok: /03:30 ~ 05:00/.test(d14) && /02:30 ~ 04:00/.test(d15), note: `${d14} | ${d15}`, shot: sh };
    });
    await check('1a 없는 시각 사전 안내', '03-14 02:30~04:00 입력 시 시작이 03:30으로 정해진다는 안내를 보이고 저장하면 03:30~04:00', async () => {
      await openCreate(ny, '/calendar?view=month&date=2027-03-14');
      await fillForm(ny.p, { title: 'DST 단일', startDate: '2027-03-14', startTime: '02:30', endDate: '2027-03-14', endTime: '04:00' });
      await ny.p.getByRole('dialog').getByLabel('제목').click();
      await ny.p.waitForTimeout(1500);
      const t = await text(ny.p, '[role=dialog]');
      const sh = await shot(ny.p, 'dst_notice');
      await saveForm(ny);
      const it = (await api(ny, 'GET', '/schedules')).body.items.find((x) => x.title === 'DST 단일');
      return { ok: /03:30/.test(t) && it?.period.start === '2027-03-14T03:30:00-04:00', note: ((t.match(/[^.]*03:30[^.]*\./) || [''])[0]) + ' / ' + it?.period.start, shot: sh };
    });
    await check('1b 시작이 종료보다 늦어짐', '02:30~03:15는 이유를 안내하고 저장을 거부하며 입력값을 유지한다', async () => {
      await openCreate(ny, '/calendar?view=month&date=2027-03-14');
      await fillForm(ny.p, { title: 'DST 역전', startDate: '2027-03-14', startTime: '02:30', endDate: '2027-03-14', endTime: '03:15' });
      await ny.p.getByRole('dialog').getByLabel('제목').click();
      await ny.p.waitForTimeout(1200);
      await ny.p.getByRole('dialog').getByRole('button', { name: '저장', exact: true }).click();
      await ny.p.waitForTimeout(1500);
      const t = await text(ny.p, '[role=dialog]');
      const sh = await shot(ny.p, 'dst_reject');
      const kept = await ny.p.getByRole('dialog').getByLabel('시작 시각').inputValue();
      const none = !(await api(ny, 'GET', '/schedules')).body.items.some((x) => x.title === 'DST 역전');
      await ny.p.keyboard.press('Escape');
      return { ok: /03:30/.test(t) && /03:15/.test(t) && none && kept === '02:30', note: t.slice(0, 220), shot: sh };
    });
    await check('1c 반복 첫 회차', "'야간 서버 점검'(03-14 시작 매일 02:30~03:15)은 거부 없이 저장되고 첫 회차는 03:30~04:15", async () => {
      const r = await api(ny, 'POST', '/schedules', { title: '야간 서버 점검', period: timed('2027-03-14', '02:30', '2027-03-14', '03:15'), recurrence: DAILY });
      const occ = JSON.stringify((await api(ny, 'GET', '/calendar/occurrences?from=2027-03-14&to=2027-03-15')).body);
      return { ok: r.status === 201 && occ.includes('2027-03-14T03:30:00-04:00') && occ.includes('2027-03-14T04:15:00-04:00'), note: 'HTTP ' + r.status };
    });
    await check('3~4 DST를 걸친 일정 끌기', "'데이터센터 이전 작업'(03-13 22:00~03-14 04:00)을 03-12로 끌면 03-12 22:00~03-13 04:00", async () => {
      const dc = await addSchedule(ny, { title: '데이터센터 이전 작업', period: timed('2027-03-13', '22:00', '2027-03-14', '04:00') });
      await goto(ny, '/calendar?view=month&date=2027-03-13');
      await dragTo(ny, '데이터센터 이전 작업', ny.p.locator('[data-date="2027-03-12"]').first());
      const it = (await api(ny, 'GET', `/schedules/${dc.id}`)).body;
      return { ok: it.period.start === '2027-03-12T22:00:00-05:00' && it.period.end === '2027-03-13T04:00:00-05:00', note: JSON.stringify(it.period), shot: await shot(ny.p, 'dst_drag') };
    });
    await check('5 DST 종료일 반복', "'백업 확인'(매일 01:30~01:45)의 11-07 회차는 앞의 01:30(UTC-4)부터", async () => {
      await addSchedule(ny, { title: '백업 확인', period: timed('2027-11-01', '01:30', '2027-11-01', '01:45'), recurrence: DAILY });
      const occ = JSON.stringify((await api(ny, 'GET', '/calendar/occurrences?from=2027-11-07&to=2027-11-07')).body);
      return { ok: occ.includes('2027-11-07T01:30:00-04:00'), note: (occ.match(/2027-11-07T01:30:00[-+]\d\d:\d\d/) || ['없음'])[0] };
    });
    await ny.ctx.close();

    cur = 'SC-35';
    const m35 = await quickUser('minho35', '김민호', 'Asia/Seoul');
    const j35 = await quickUser('jisu35', '이지수', 'America/New_York');
    await addCategory(m35, '출장'); await addCategory(m35, '개인');
    const trip = await categoryId(m35, '출장');
    const pay = await addSchedule(m35, { title: '출장비 정산', categoryId: trip, period: timed('2027-03-05', '10:00', '2027-03-05', '11:00') });
    const party = await addSchedule(m35, { title: '팀 회식', categoryId: trip, period: timed('2027-03-06', '19:00', '2027-03-06', '21:00') });
    const dj = await addSchedule(m35, { title: '대전 출장', categoryId: trip, period: allDay('2027-03-10', '2027-03-11') });
    await share(j35, m35, ['출장']);
    await check('1 미리 완료', "시작 전 일정 '출장비 정산'도 완료로 표시된다", async () => {
      await goto(m35, `/calendar?view=week&date=2027-03-05&schedule=${pay.id}`);
      await m35.p.getByRole('dialog').getByRole('button', { name: '완료로 표시' }).click();
      await m35.p.waitForTimeout(1500);
      const sh = await shot(m35.p, 'completed');
      return { ok: (await api(m35, 'GET', `/schedules/${pay.id}`)).body.completed === true, shot: sh };
    });
    await check('2 요청자에게 완료로 보임', '지수에게도 완료로 보이고 완료 표시 수단이 없다', async () => {
      await goto(j35, `/calendar?view=week&date=2027-03-05&schedule=${pay.id}`);
      const t = await text(j35.p, '[role=dialog]');
      const n = await j35.p.getByRole('dialog').getByRole('button', { name: /완료/ }).count();
      return { ok: /완료/.test(t) && n === 0, note: t.slice(0, 160), shot: await shot(j35.p, 'shared_completed') };
    });
    await check('3 완료 해제', '완료를 해제하면 현재 시각 기준 시작 전으로 다시 판정한다', async () => {
      await goto(m35, `/calendar?view=week&date=2027-03-05&schedule=${pay.id}`);
      await m35.p.getByRole('dialog').getByRole('button', { name: '완료 해제' }).click();
      await m35.p.waitForTimeout(1500);
      const t = await text(m35.p, '[role=dialog]');
      return { ok: /시작 전/.test(t), note: t.slice(0, 120) };
    });
    await check('4 카테고리 이동', "'팀 회식'을 '개인'으로 바꾸면 지수의 다음 조회부터 빠진다", async () => {
      await goto(m35, `/calendar?view=week&date=2027-03-05&schedule=${party.id}&edit=1`);
      await m35.p.getByRole('dialog').getByLabel('제목').waitFor();
      await fillForm(m35.p, { category: '개인' });
      const sh = await shot(m35.p, 'category_move');
      await saveForm(m35);
      const list = (await api(j35, 'GET', '/schedules')).body.items.map((x) => x.title);
      return { ok: !list.includes('팀 회식') && list.includes('출장비 정산'), note: JSON.stringify(list), shot: sh };
    });
    await check('5 삭제', "'대전 출장'을 확인 후 삭제하면 지수의 조회에서도 사라진다", async () => {
      await goto(m35, `/calendar?view=week&date=2027-03-10&schedule=${dj.id}`);
      await m35.p.getByRole('dialog').getByRole('button', { name: /^(일정 삭제|삭제)$/ }).first().click();
      await m35.p.waitForTimeout(800);
      const sh = await shot(m35.p, 'delete_confirm');
      await dlgOf(m35).getByRole('button', { name: /^(삭제|일정 삭제)$/ }).last().click();
      await m35.p.waitForTimeout(1500);
      const list = (await api(j35, 'GET', '/schedules')).body.items.map((x) => x.title);
      return { ok: !list.includes('대전 출장') && (await api(m35, 'GET', `/schedules/${dj.id}`)).status === 404, note: JSON.stringify(list), shot: sh };
    });
    await check('5a 요청자의 직접 요청', '지수가 삭제·완료를 서버에 직접 요청하면 거부된다', async () => {
      const a = await api(j35, 'DELETE', `/schedules/${pay.id}`);
      const b = await api(j35, 'PUT', `/schedules/${pay.id}/completion`, { completed: true });
      return { ok: a.status === 404 && b.status === 404, note: `DELETE ${a.status}, 완료 ${b.status}` };
    });
    await m35.ctx.close(); await j35.ctx.close();
  }

  // =====================================================================
  // 묶음: view (SC-40, SC-41, SC-50)
  // =====================================================================
  async function view() {
    cur = 'SC-40';
    const j = await quickUser('jisu40', '이지수', 'America/New_York');
    const m = await quickUser('minho40', '김민호', 'Asia/Seoul');
    const d = await quickUser('doyun40', '한도윤', 'Asia/Seoul');
    const s = await quickUser('sujin40', '박수진', 'Asia/Seoul');
    for (const [u, c] of [[j, '출장'], [m, '출장'], [d, '디자인'], [s, '운동']]) await addCategory(u, c);
    await addSchedule(j, { title: '뉴욕 출장 준비', categoryId: await categoryId(j, '출장'), period: timed('2027-02-28', '23:00', '2027-03-01', '00:00') });
    await addSchedule(j, { title: 'Q1 마감 알림', period: timed('2027-03-08', '00:00', '2027-03-08', '00:00') });
    await addSchedule(j, { title: '주간 1:1', period: timed('2027-03-03', '10:00', '2027-03-03', '10:30'), recurrence: { frequency: 'WEEKLY', weekdays: ['WED'], end: { type: 'NONE', untilDate: null } } });
    await addSchedule(m, { title: '서울 고객 미팅', categoryId: await categoryId(m, '출장'), period: timed('2027-03-08', '13:00', '2027-03-08', '14:00') });
    await addSchedule(m, { title: '부산 출장', categoryId: await categoryId(m, '출장'), period: allDay('2027-03-08', '2027-03-08') });
    await addSchedule(d, { title: '도윤 시안', categoryId: await categoryId(d, '디자인'), period: timed('2027-03-02', '10:00', '2027-03-02', '11:00') });
    await share(j, m, ['출장']); await share(j, d, ['디자인']); await share(j, s, ['운동']);
    await api(s, 'DELETE', `/categories/${await categoryId(s, '운동')}`);
    const titles = async (q) => (await api(j, 'GET', '/schedules' + q)).body.items.map((x) => x.title);
    await check('1 필터 없는 목록', "시작 일시 오름차순, 반복은 1건, 공유받은 카테고리는 '김민호 / 출장'", async () => {
      await goto(j, '/schedules');
      const t = await text(j.p, 'main');
      const sh = await shot(j.p, 'list_all', { full: true });
      const order = ['뉴욕 출장 준비', '도윤 시안', '주간 1:1', '서울 고객 미팅', 'Q1 마감 알림', '부산 출장'].map((x) => t.indexOf(x));
      return { ok: order.every((v, i) => v >= 0 && (i === 0 || v > order[i - 1])) && /김민호 \/ 출장/.test(t) && (t.match(/주간 1:1/g) || []).length === 1, note: '등장 위치 ' + order.join(','), shot: sh };
    });
    await check('2 기간 03-01~03-07', "'서울 고객 미팅'과 '주간 1:1'이 나오고 맞닿기만 한 일정과 '부산 출장'은 빠진다", async () => {
      const r = await titles('?from=2027-03-01&to=2027-03-07');
      await goto(j, '/schedules?from=2027-03-01&to=2027-03-07');
      const sh = await shot(j.p, 'list_period', { full: true });
      return { ok: r.includes('서울 고객 미팅') && r.includes('주간 1:1') && !r.includes('뉴욕 출장 준비') && !r.includes('Q1 마감 알림') && !r.includes('부산 출장'), note: JSON.stringify(r), shot: sh };
    });
    await check('3 공유자 필터', "선택지는 '나', '김민호', '한도윤'(철회된 수진 없음). 김민호만 고르면 민호의 일정만", async () => {
      await goto(j, '/schedules');
      await openFilter(j);
      const ft = await text(j.p, (await j.p.getByRole('dialog').count()) ? '[role=dialog]' : 'main');
      await filterCheck(j, '김민호');
      const sh = await shot(j.p, 'list_sharer_filter');
      await closeFilter(j);
      await j.p.waitForTimeout(1200);
      const t = await text(j.p, 'main');
      return { ok: /한도윤/.test(ft) && !/박수진/.test(ft) && /서울 고객 미팅/.test(t) && !/뉴욕 출장 준비/.test(t) && !/도윤 시안/.test(t), note: ft.slice(0, 160), shot: sh };
    });
    await check('4~5 카테고리 필터와 AND', "'출장'과 '김민호 / 출장'이 따로 있고, 공유자 {나,김민호}+카테고리 {출장(지수)}는 지수의 '출장'만", async () => {
      const f = (await api(j, 'GET', '/schedule-filters')).body;
      const mine = f.categories.find((c) => c.name === '출장' && !c.owner)?.id;
      const theirs = f.categories.find((c) => c.name === '출장' && c.owner);
      const mv = f.sharers.find((x) => x.displayName === '김민호')?.value;
      const r = await titles(`?sharer=me&sharer=${mv}&category=${mine}`);
      return { ok: !!theirs && JSON.stringify(r) === '["뉴욕 출장 준비"]', note: JSON.stringify(r) };
    });
    await check('1a 종료 일시 정렬', '종료 오름차순으로 바꾸면 뉴욕 출장 준비, 서울 고객 미팅, Q1 마감 알림, 부산 출장, 주간 1:1 순이고 새로고침해도 유지', async () => {
      await goto(j, '/schedules');
      await j.p.getByLabel('정렬').selectOption({ label: '종료 일시 오름차순' });
      await j.p.waitForTimeout(1500);
      await j.p.reload();
      await j.p.waitForTimeout(2500);
      const t = await text(j.p, 'main');
      const sh = await shot(j.p, 'list_sort_end', { full: true });
      const order = ['뉴욕 출장 준비', '서울 고객 미팅', 'Q1 마감 알림', '부산 출장', '주간 1:1'].map((x) => t.indexOf(x));
      const kept = /종료/.test(await j.p.getByLabel('정렬').evaluate((e) => e.options[e.selectedIndex].text));
      return { ok: kept && order.every((v, i) => v >= 0 && (i === 0 || v > order[i - 1])), note: `유지=${kept}, 위치 ${order.join(',')}`, shot: sh };
    });
    for (const u of [m, d, s]) await u.ctx.close();

    cur = 'SC-41';
    const su = await quickUser('sujin41', '박수진', 'Asia/Seoul');
    const D0 = today();
    const vit = await addSchedule(su, { title: '비타민 먹기', period: timed(addDays(D0, -2), '09:00', addDays(D0, -2), '09:10'), recurrence: { frequency: 'DAILY', weekdays: [], end: { type: 'UNTIL_DATE', untilDate: addDays(D0, -1) } } });
    await api(su, 'PUT', `/schedules/${vit.id}/occurrences/${addDays(D0, -2)}/completion`, { completed: true });
    const WD = ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT'][new Date(Date.parse(addDays(D0, -7) + 'T00:00:00Z')).getUTCDay()];
    await addSchedule(su, { title: '헬스 PT', period: timed(addDays(D0, -7), '07:00', addDays(D0, -7), '08:00'), recurrence: { frequency: 'WEEKLY', weekdays: [WD], end: { type: 'NONE', untilDate: null } } });
    const ori = await addSchedule(su, { title: '오리엔테이션 과제', period: allDay(addDays(D0, -14), addDays(D0, -14)), recurrence: { frequency: 'DAILY', weekdays: [], end: { type: 'UNTIL_DATE', untilDate: addDays(D0, -10) } } });
    for (let k = 14; k >= 10; k--) await api(su, 'PUT', `/schedules/${ori.id}/occurrences/${addDays(D0, -k)}/completion`, { completed: true });
    const ls = async (st) => (await api(su, 'GET', `/schedules?status=${st}`)).body.items.map((x) => x.title);
    await check('1~3 목록 상태 필터(일정 단위)', "기한 초과 → '비타민 먹기', 완료 → '오리엔테이션 과제', 진행 중 → '헬스 PT'", async () => {
      const a = await ls('OVERDUE'), b = await ls('COMPLETED'), c = await ls('IN_PROGRESS');
      await goto(su, '/schedules');
      await openFilter(su);
      await filterCheck(su, '기한 초과');
      await closeFilter(su);
      await su.p.waitForTimeout(1000);
      const sh = await shot(su.p, 'list_overdue');
      return { ok: JSON.stringify(a) === '["비타민 먹기"]' && JSON.stringify(b) === '["오리엔테이션 과제"]' && JSON.stringify(c) === '["헬스 PT"]', note: `기한 초과 ${JSON.stringify(a)}, 완료 ${JSON.stringify(b)}, 진행 중 ${JSON.stringify(c)}. 시나리오 날짜(2027-03) 대신 실행일(${D0}) 기준 상대 날짜로 준비`, shot: sh };
    });
    await check('4~5 캘린더 상태 필터(회차 단위)', "기한 초과는 '비타민 먹기'의 미완료 회차만, 완료는 완료한 회차만 보인다", async () => {
      const ov = JSON.stringify((await api(su, 'GET', `/calendar/occurrences?from=${addDays(D0, -3)}&to=${addDays(D0, -1)}&status=OVERDUE`)).body);
      const dn = JSON.stringify((await api(su, 'GET', `/calendar/occurrences?from=${addDays(D0, -3)}&to=${addDays(D0, -1)}&status=COMPLETED`)).body);
      const a = ov.match(/"title":"[^"]+"/g) || [], b = dn.match(/"title":"[^"]+"/g) || [];
      await goto(su, `/calendar?view=week&date=${addDays(D0, -2)}`);
      await openFilter(su);
      await filterCheck(su, '기한 초과');
      await closeFilter(su);
      await su.p.waitForTimeout(1000);
      const sh = await shot(su.p, 'calendar_overdue');
      return { ok: a.length === 1 && a[0].includes('비타민 먹기') && b.length >= 1 && b.some((x) => x.includes('비타민 먹기')), note: `기한 초과 회차 ${a.join(',')} / 완료 회차 ${b.join(',')}`, shot: sh };
    });
    await su.ctx.close();

    cur = 'SC-50';
    await j.ctx.close();
    const j5 = await quickUser('jisu50', '이지수', 'America/New_York');
    const m50 = await quickUser('minho50', '김민호', 'Asia/Seoul');
    await addCategory(m50, '출장');
    await addSchedule(m50, { title: '고객사 화상 회의', categoryId: await categoryId(m50, '출장'), period: timed('2027-01-13', '15:00', '2027-01-13', '16:00') });
    await addSchedule(j5, { title: '지수 회의', period: timed('2027-01-12', '09:00', '2027-01-12', '10:00') });
    await share(j5, m50, ['출장']);
    await check('1 월뷰', '내 일정에는 카테고리 첫 글자, 공유받은 일정에는 다른 표시가 보이고 페이지 가로 스크롤이 없다', async () => {
      await goto(j5, '/calendar?view=month&date=2027-01-11');
      const sh = await shot(j5.p, 'month');
      const sr = await srTexts(j5);
      return { ok: (await noHScroll(j5)) && sr.some((x) => /고객사 화상 회의.*공유받은 일정/.test(x)) && sr.some((x) => x.startsWith('지수 회의')), shot: sh };
    });
    await check('2 주뷰와 소유자', "주뷰의 01-13 01:00~02:00에 '고객사 화상 회의'가 있고 눌러서 소유자 '김민호'를 확인한다", async () => {
      await j5.p.getByRole('button', { name: '주', exact: true }).click();
      await j5.p.waitForTimeout(1500);
      const hit = (await srTexts(j5)).find((x) => x.startsWith('고객사 화상 회의')) || '';
      await chipOf(j5, '고객사 화상 회의').click();
      await j5.p.waitForTimeout(1500);
      const t = (await j5.p.getByRole('dialog').count()) ? await text(j5.p, '[role=dialog]') : await text(j5.p, 'body');
      return { ok: /2027-01-13 01:00 ~ 02:00/.test(hit) && /김민호/.test(t), note: hit, shot: await shot(j5.p, 'week_owner') };
    });
    await check('3 일뷰 이동', '일뷰로 바꾸고 다음 날, 오늘로 이동하면 해당 날짜가 보인다', async () => {
      await goto(j5, '/calendar?view=day&date=2027-01-13');
      await j5.p.getByRole('button', { name: /다음/ }).first().click();
      await j5.p.waitForTimeout(1200);
      const next = j5.p.url();
      await j5.p.getByRole('button', { name: '오늘', exact: true }).click();
      await j5.p.waitForTimeout(1200);
      return { ok: /date=2027-01-14/.test(next) && !/date=2027-01/.test(j5.p.url()), note: `${next} → ${j5.p.url()}`, shot: await shot(j5.p, 'day_today') };
    });
    await check('4 필터', "카테고리 '김민호 / 출장'만 고르면 민호의 '출장' 일정만 보인다", async () => {
      await goto(j5, '/calendar?view=week&date=2027-01-12');
      await openFilter(j5);
      await filterCheck(j5, '김민호 / 출장');
      const sh = await shot(j5.p, 'filter_sheet');
      await closeFilter(j5);
      await j5.p.waitForTimeout(1200);
      const sr = await srTexts(j5);
      const sh2 = await shot(j5.p, 'filtered');
      return { ok: sr.some((x) => x.startsWith('고객사 화상 회의')) && !sr.some((x) => x.startsWith('지수 회의')), shot: `${sh}, ${sh2}` };
    });
    await check('4a·1a 화면 회전과 320px', '가로로 돌려도 필터가 유지되고 320px에서도 가로 스크롤 없이 쓸 수 있다', async () => {
      const url = j5.p.url();
      await j5.p.setViewportSize({ width: VIEW.viewport.height, height: VIEW.viewport.width });
      await j5.p.waitForTimeout(1200);
      const kept = j5.p.url() === url;
      await j5.p.setViewportSize({ width: 320, height: 640 });
      await goto(j5, '/calendar?view=month&date=2027-01-11');
      const m320 = await noHScroll(j5);
      const sh = await shot(j5.p, 'w320_month');
      await goto(j5, '/calendar?view=week&date=2027-01-11');
      const w320 = await noHScroll(j5);
      const sh2 = await shot(j5.p, 'w320_week');
      await j5.p.setViewportSize(VIEW.viewport);
      return { ok: kept && m320 && w320, note: `필터 유지=${kept}, 320px 월뷰 가로 스크롤 없음=${m320}, 주뷰=${w320}`, shot: `${sh}, ${sh2}` };
    });
    await m50.ctx.close(); await j5.ctx.close();
  }

  // =====================================================================
  // 묶음: sharing (SC-60 ~ SC-63)
  // =====================================================================
  async function sharing() {
    cur = 'SC-60';
    const j = await quickUser('jisu60', '이지수', 'America/New_York');
    const d = await quickUser('doyun60', '한도윤', 'Asia/Seoul');
    await addCategory(d, '디자인');
    const pend = await newUser('Asia/Seoul');
    pend.loginId = lid('pend60');
    await api(pend, 'POST', '/signups', { loginId: pend.loginId, email: mailOf(pend.loginId), password: PW, displayName: '대기', timeZone: 'Asia/Seoul' });
    const find = async (v) => {
      await goto(j, '/sharing/new');
      await j.p.getByLabel('상대의 로그인 식별자').fill(v);
      await j.p.getByRole('button', { name: '찾기' }).click();
      await j.p.waitForTimeout(1200);
      return text(j.p, 'main');
    };
    await check('1 부분 식별자', '일부만 넣으면 찾을 수 없음', async () => { const t = await find(d.loginId.slice(0, 5)); return { ok: /찾을 수 없/.test(t), note: t.slice(0, 120), shot: await shot(j.p, 'not_found_partial') }; });
    await check('2 이메일', '이메일로는 찾지 않는다', async () => { const t = await find(d.email); return { ok: /찾을 수 없|형식|식별자/.test(t) && !/한도윤/.test(t), note: t.slice(0, 120), shot: await shot(j.p, 'not_found_email') }; });
    await check('3 자기 자신', '자기 식별자에는 요청할 수 없다고 안내', async () => { const t = await find(j.loginId); return { ok: /자기 자신|본인|자신/.test(t), note: t.slice(0, 120), shot: await shot(j.p, 'self') }; });
    await check('1a 인증 대기 식별자', '인증 대기 가입의 식별자도 찾을 수 없음', async () => { const t = await find(pend.loginId); return { ok: /찾을 수 없/.test(t), note: t.slice(0, 120) }; });
    await check('4 정확한 식별자', "표시 이름 '한도윤'만 보인다", async () => { const t = await find(d.loginId); return { ok: /한도윤/.test(t) && !t.includes(d.email), shot: await shot(j.p, 'found') }; });
    await check('5 메시지 경계', '빈 메시지·공백만·201자는 거부하고 정상 메시지는 요청된다', async () => {
      const counts = [], how = [];
      for (const msg of ['', '   ', '가'.repeat(201)]) {
        await j.p.getByLabel('요청 메시지').fill(msg);
        const btn = j.p.getByRole('button', { name: '요청 보내기' });
        if (await btn.isEnabled()) { await btn.click(); await j.p.waitForTimeout(1000); how.push('눌러서 거부 확인'); } else how.push('버튼 비활성');
        counts.push((await api(j, 'GET', '/share-requests/sent')).body.items.length);
      }
      const kept = (await j.p.getByLabel('요청 메시지').inputValue()).length;
      const sh = await shot(j.p, 'message_bounds');
      await j.p.getByLabel('요청 메시지').fill('디자인 마감 일정을 맞추려고 합니다');
      await j.p.getByRole('button', { name: '요청 보내기' }).click();
      await j.p.waitForTimeout(1500);
      const n = (await api(j, 'GET', '/share-requests/sent')).body.items.length;
      return { ok: counts.every((x) => x === 0) && n === 1, note: `빈 값·공백·201자: ${how.join(' / ')}, 거부 뒤 요청 수 ${counts.join(',')}, 201자 입력 길이 ${kept}, 정상 요청 뒤 ${n}`, shot: sh };
    });
    await check('6 만료 시각 표시', '보낸 요청에 한도윤, 메시지, 대기 중, 만료 시각(요청+7×24시간)이 보인다', async () => {
      await goto(j, '/sharing/sent');
      const t = await text(j.p, 'main');
      const sh = await shot(j.p, 'sent');
      const it = (await api(j, 'GET', '/share-requests/sent')).body.items[0];
      const diff = (Date.parse(it.expiresAt) - Date.parse(it.requestedAt || it.createdAt)) / 3600e3;
      return { ok: /한도윤/.test(t) && /대기 중/.test(t) && /만료/.test(t) && diff === 168, note: `만료-요청 = ${diff}시간. DST를 걸친 표시(시나리오 03-10→03-17)는 실행일 기준이라 재현하지 않음`, shot: sh };
    });
    await check('6a 중복과 역방향', '같은 방향 재요청은 거부, 도윤→지수 요청은 별개라 가능', async () => {
      const a = await api(j, 'POST', '/share-requests', { sharerLoginId: d.loginId, message: '다시' });
      const b = await api(d, 'POST', '/share-requests', { sharerLoginId: j.loginId, message: '역방향' });
      return { ok: a.status === 409 && (b.status === 201 || b.status === 200), note: `재요청 ${a.status} ${a.body?.code || ''}, 역방향 ${b.status}` };
    });

    cur = 'SC-61';
    await check('1 요청 취소', '대기 중 요청을 취소하면 취소됨이 되고 도윤의 받은 요청에서 빠진다', async () => {
      await goto(j, '/sharing/sent');
      await j.p.getByRole('button', { name: '요청 취소' }).first().click();
      await j.p.waitForTimeout(800);
      if (await dlgOf(j).count()) await dlgOf(j).getByRole('button', { name: /요청 취소|확인/ }).last().click();
      await j.p.waitForTimeout(1500);
      const t = await text(j.p, 'main');
      const sh = await shot(j.p, 'canceled');
      const recv = (await api(d, 'GET', '/share-requests/received')).body.items.filter((x) => JSON.stringify(x).includes(j.loginId));
      return { ok: /취소됨/.test(t) && recv.length === 0, note: t.slice(0, 160), shot: sh };
    });
    await check('2~3 재요청과 거절', "다시 요청하고 도윤이 거절하면 지수의 보낸 요청에 '거절됨'이 보인다", async () => {
      await api(j, 'POST', '/share-requests', { sharerLoginId: d.loginId, message: '프로젝트 일정 공유 부탁드립니다' });
      await goto(d, '/sharing/received');
      const rt = await text(d.p, 'main');
      const sh1 = await shot(d.p, 'received');
      const item = d.p.getByRole('listitem').filter({ hasText: '프로젝트 일정 공유' });
      await ((await item.count()) ? item.getByRole('button', { name: '거절' }) : d.p.getByRole('button', { name: '거절' }).last()).click();
      await d.p.waitForTimeout(800);
      if (await dlgOf(d).count()) await dlgOf(d).getByRole('button', { name: /거절|확인/ }).last().click();
      await d.p.waitForTimeout(1500);
      await goto(j, '/sharing/sent');
      const t = await text(j.p, 'main');
      const sh2 = await shot(j.p, 'rejected');
      return { ok: /이지수/.test(rt) && rt.includes(j.loginId) && /거절됨/.test(t), note: t.slice(0, 200), shot: `${sh1}, ${sh2}` };
    });
    await check('4 재요청과 승인', "다시 요청하고 도윤이 '디자인'을 골라 승인하면 새 ACTIVE 관계가 생긴다", async () => {
      const r = await share(j, d, ['디자인'], '계약 완료, 다시 요청합니다');
      const sh = JSON.stringify((await api(j, 'GET', '/shares')).body);
      return { ok: r.status === 200 && sh.includes('디자인'), note: 'approval HTTP ' + r.status };
    });
    await check('4a 승인된 요청 취소', '승인된 요청은 대기 중이 아니라 취소가 거부된다', async () => {
      const it = (await api(j, 'GET', '/share-requests/sent')).body.items.find((x) => x.status === 'APPROVED');
      const r = await api(j, 'POST', `/share-requests/${it.id}/cancellation`);
      return { ok: r.status === 409, note: `${r.status} ${r.body?.code || ''}` };
    });

    cur = 'SC-62';
    skip('1~2 7일 뒤 만료', '요청 후 7×24시간이 지나면 받은 요청에서 빠지고 보낸 요청에 만료됨', '서버 시계를 7일 앞당길 수 없어 실행하지 않음(만료 판정과 주기 작업은 백엔드 통합 시험으로 검증됨)');
    const m = await quickUser('minho62', '김민호', 'Asia/Seoul');
    const d2 = await quickUser('doyun62', '한도윤', 'Asia/Seoul');
    await addCategory(d2, '디자인');
    await check('3a 취소와 승인 동시 도착', '먼저 처리된 하나만 성공하고 나머지는 이미 처리된 요청이라고 안내한다', async () => {
      const rq = (await api(m, 'POST', '/share-requests', { sharerLoginId: d2.loginId, message: '동시 처리' })).body;
      const cat = await categoryId(d2, '디자인');
      const [a, b] = await Promise.all([api(m, 'POST', `/share-requests/${rq.id}/cancellation`), api(d2, 'POST', `/share-requests/${rq.id}/approval`, { categoryIds: [cat] })]);
      const okCount = [a.status, b.status].filter((x) => x >= 200 && x < 300).length;
      return { ok: okCount === 1 && [a.status, b.status].some((x) => x === 409), note: `취소 ${a.status} ${a.body?.code || ''}, 승인 ${b.status} ${b.body?.code || ''}` };
    });
    await check('3b 승인 직전 카테고리 삭제', '고른 카테고리가 승인 직전에 삭제되었으면 승인을 거부한다', async () => {
      await addCategory(d2, '임시');
      const tmp = await categoryId(d2, '임시');
      const rq = (await api(m, 'POST', '/share-requests', { sharerLoginId: d2.loginId, message: '카테고리 삭제 경합' })).body;
      await api(d2, 'DELETE', `/categories/${tmp}`);
      const r = await api(d2, 'POST', `/share-requests/${rq?.id}/approval`, { categoryIds: [tmp] });
      return { ok: r.status >= 400 && r.status < 500, note: `${r.status} ${r.body?.code || ''}` };
    });
    await m.ctx.close(); await d2.ctx.close();

    cur = 'SC-63';
    const m63 = await quickUser('minho63', '김민호', 'Asia/Seoul');
    const s63 = await quickUser('sujin63', '박수진', 'Asia/Seoul');
    await addCategory(m63, '출장'); await addCategory(s63, '운동');
    await share(j, m63, ['출장']); await share(j, s63, ['운동']);
    await api(m63, 'POST', `/shares/${await shareIdWith(m63, '이지수')}/cancellation`);
    await api(s63, 'DELETE', `/categories/${await categoryId(s63, '운동')}`);
    await check('1 요청자 화면', "공유받는 '한도윤'(디자인)과 철회 기록 '김민호'(공유자 취소), '박수진'(범위 소멸)이 보인다", async () => {
      await goto(j, '/sharing/shares');
      const t = await text(j.p, 'main');
      return { ok: /한도윤/.test(t) && /디자인/.test(t) && /공유자 취소/.test(t) && /범위 소멸/.test(t), note: t.slice(0, 300), shot: await shot(j.p, 'requester_view', { full: true }) };
    });
    await check('2 공유자 화면', "도윤에게 공유 중인 관계 '이지수'(디자인)가 보인다", async () => {
      await goto(d, '/sharing/shares');
      const t = await text(d.p, 'main');
      return { ok: /이지수/.test(t) && /디자인/.test(t), note: t.slice(0, 200), shot: await shot(d.p, 'sharer_view') };
    });
    await check('3b 해제 확인 단계 취소', '확인 단계에서 취소하면 공유는 그대로다', async () => {
      await goto(j, '/sharing/shares');
      await releaseBtn(j, '한도윤').click();
      await j.p.waitForTimeout(700);
      const sh = await shot(j.p, 'release_confirm');
      await dlgOf(j).getByRole('button', { name: '취소' }).click();
      await j.p.waitForTimeout(800);
      const recv = (await api(j, 'GET', '/shares')).body.receiving.map((x) => x.sharer?.displayName);
      return { ok: recv.includes('한도윤'), note: '공유받는 중: ' + JSON.stringify(recv), shot: sh };
    });
    await check('3 공유 해제', "확인 후 해제하면 철회됨(요청자 해제)이 되고 공유자 필터의 '한도윤'이 사라진다", async () => {
      await releaseBtn(j, '한도윤').click();
      await j.p.waitForTimeout(700);
      await dlgOf(j).getByRole('button', { name: /^공유 해제$/ }).click();
      await j.p.waitForTimeout(2000);
      const t = await text(j.p, 'main');
      const sh = await shot(j.p, 'released', { full: true });
      const f = (await api(j, 'GET', '/schedule-filters')).body;
      return { ok: /요청자 해제/.test(t) && !f.sharers.some((x) => x.displayName === '한도윤'), note: t.slice(0, 200), shot: sh };
    });
    await check('4 공유자 재조회', '도윤의 공유 중 목록에서 지수가 빠지고 철회 기록은 보이지 않는다', async () => {
      await goto(d, '/sharing/shares');
      const t = await text(d.p, 'main');
      return { ok: !/이지수/.test(t), note: t.slice(0, 160), shot: await shot(d.p, 'sharer_after') };
    });
    for (const u of [j, d, pend, m63, s63]) await u.ctx.close();
  }

  const groups = { core, member, category, schedule, view, sharing };
  if (!groups[GROUP]) return { error: 'unknown group ' + GROUP };
  const started = Date.now();
  try { await groups[GROUP](); } catch (e) { rec('중단', '묶음 실행', 'FAIL', '예외: ' + String(e.message || e).split('\n')[0]); }
  const out = { vp: VP, group: GROUP, suffix: SFX, finishedAt: new Date().toISOString(), seconds: Math.round((Date.now() - started) / 1000), results };
  // 결과 JSON을 파일로 남긴다(run_code 안에서는 fs를 쓸 수 없어 다운로드 saveAs를 쓴다).
  try {
    const ctx = await browser.newContext({ acceptDownloads: true });
    const p = await ctx.newPage();
    await p.setContent('<a id="d" download="r.json">d</a>');
    await p.evaluate((json) => { const a = document.getElementById('d'); a.href = URL.createObjectURL(new Blob([json], { type: 'application/json' })); }, JSON.stringify(out, null, 2));
    const [dl] = await Promise.all([p.waitForEvent('download'), p.click('#d')]);
    await dl.saveAs(`D:/dev/workspace/ai/tcalendar/e2e/${VP}/results/${GROUP}.json`);
    await ctx.close();
    out.saved = true;
  } catch (e) { out.saved = String(e.message || e).split(String.fromCharCode(10))[0]; }
  return { vp: VP, group: GROUP, seconds: out.seconds, saved: out.saved, summary: results.map((r) => `${r.result} ${r.sc} ${r.step}${r.result === 'FAIL' ? ' :: ' + r.note.slice(0, 160) : ''}`) };
}

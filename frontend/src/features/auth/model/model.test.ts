// FR-02 next 검증(Q-172), SCR-01 ⑧ 결과 안내(Q-107, Q-114), Q-115 메모리 전달
import { describe, expect, it } from 'vitest';
import { messages } from '@/shared/messages';
import { loginNotice } from './loginNotice';
import {
  clearPendingVerification,
  getPendingVerification,
  setPendingVerification,
} from './pendingVerification';
import { loginPath, safeNextPath } from './safeNext';

describe('FR-02 safeNextPath(Q-172, 오픈 리디렉트 방지)', () => {
  it.each([
    ['/calendar', '/calendar'],
    ['/schedules?view=week&date=2027-03-01#a', '/schedules?view=week&date=2027-03-01#a'],
  ])('같은 출처 내부 경로 %s는 허용한다', (raw, expected) => {
    expect(safeNextPath(raw)).toBe(expected);
  });

  it.each([
    null,
    undefined,
    '',
    'calendar',
    'https://evil.example/x',
    '//evil.example',
    '/\\evil.example',
    '/\\/evil.example',
    'javascript:alert(1)',
    '/a\nb',
    '/a\tb',
  ])('외부·비정상 값 %j는 무시한다', (raw) => {
    expect(safeNextPath(raw)).toBeNull();
  });
});

describe('FR-02 loginPath', () => {
  it('next와 done을 쿼리로 싣고, 안전하지 않은 next는 싣지 않는다', () => {
    expect(loginPath()).toBe('/login');
    expect(loginPath({ next: '/calendar?a=1', done: 'required' })).toBe(
      '/login?next=%2Fcalendar%3Fa%3D1&done=required',
    );
    expect(loginPath({ next: 'https://evil.example' })).toBe('/login');
    expect(loginPath({ done: 'verified' })).toBe('/login?done=verified');
  });
});

describe('Q-107, Q-114 loginNotice(SCR-01 ⑧)', () => {
  it('done 값마다 정해진 한 줄을 돌려준다', () => {
    expect(loginNotice('verified')).toBe(messages.signupVerified);
    expect(loginNotice('reset')).toBe(messages.passwordResetDone);
    expect(loginNotice('withdrawn')).toBe(messages.withdrawalDone);
    expect(loginNotice('required')).toBe(messages.loginRequired);
  });

  it.each([null, undefined, '', 'unknown', 'toString'])('%j는 안내가 없다', (v) => {
    expect(loginNotice(v)).toBeNull();
  });
});

describe('Q-115 pendingVerification', () => {
  it('메모리에만 두고 지울 수 있다', () => {
    clearPendingVerification();
    expect(getPendingVerification()).toBeNull();
    setPendingVerification({ loginId: 'doyun_h', email: 'Doyun@Example.com' });
    expect(getPendingVerification()).toEqual({ loginId: 'doyun_h', email: 'Doyun@Example.com' });
    clearPendingVerification();
    expect(getPendingVerification()).toBeNull();
  });
});

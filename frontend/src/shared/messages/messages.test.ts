import { readFileSync } from 'node:fs';
import { resolve as resolvePath } from 'node:path';

import { describe, expect, it } from 'vitest';

import { ApiError, toApiError } from '@/shared/api';
import { networkError } from '@/shared/api/errors';

import {
  currentPasswordLockedMessage,
  errorMessages,
  fieldErrorMessages,
  messageForError,
  messageForFieldError,
  messages,
  moveFailedMessage,
  movedMessage,
} from './index';

// 저장소 루트(frontend/src/shared/messages 기준 4단계 위)
// vitest는 frontend/에서 실행되므로 저장소 루트는 cwd의 상위다
const root = (rel: string): string => resolvePath(process.cwd(), '..', rel);

const apiDoc = readFileSync(root('docs/7-api-design.md'), 'utf8');

function sectionCodes(doc: string, startHeading: string, endHeading: string): string[] {
  const start = doc.indexOf(startHeading);
  const end = doc.indexOf(endHeading, start + 1);
  expect(start, `${startHeading} 절을 찾지 못함`).toBeGreaterThanOrEqual(0);
  expect(end, `${endHeading} 절을 찾지 못함`).toBeGreaterThan(start);
  const codes: string[] = [];
  for (const m of doc.slice(start, end).matchAll(/^\| ([A-Z][A-Z0-9_]+) \|/gm)) {
    if (m[1]) codes.push(m[1]);
  }
  return codes;
}

const docErrorCodes = sectionCodes(apiDoc, '### 7.1 최상위 오류 코드', '### 7.2 필드 오류 코드');
const docFieldCodes = sectionCodes(apiDoc, '### 7.2 필드 오류 코드', '## 8. 추적표');

// 생성 타입 파일에서 유니온 리터럴을 읽는다(타입 수준 일치는 typecheck가 보장)
function generatedUnion(name: string): string[] {
  const src = readFileSync(
    resolvePath(process.cwd(), 'src/shared/api/generated/schema.ts'),
    'utf8',
  );
  const m = new RegExp(`\\b${name}: ([^;]+);`).exec(src);
  expect(m, `${name} 유니온을 찾지 못함`).not.toBeNull();
  return [...(m?.[1] ?? '').matchAll(/"([A-Z0-9_]+)"/g)].map((x) => x[1] as string);
}

const params = {
  min: 1,
  max: 50,
  minLength: 8,
  maxLength: 72,
  name: '업무',
  resolvedStart: '2027-03-14T03:30:00-04:00',
  resolvedEnd: '2027-03-14T03:10:00-04:00',
};

const resolve = (code: string, p?: Record<string, unknown>): string => {
  const m = (fieldErrorMessages as Record<string, string | ((x: unknown) => string)>)[code];
  return typeof m === 'function' ? m(p) : (m as string);
};

describe('FE-06 완료 조건2 (CODE-07): 7.1·7.2절 코드 전부에 문구가 있다', () => {
  it('문서 표에서 코드를 뽑을 수 있다(점검용)', () => {
    expect(docErrorCodes.length).toBeGreaterThanOrEqual(30);
    expect(docFieldCodes.length).toBeGreaterThanOrEqual(15);
  });

  it.each(docErrorCodes)('7.1 %s에 비어 있지 않은 문구가 있다', (code) => {
    const text = (errorMessages as Record<string, string>)[code];
    expect(typeof text).toBe('string');
    expect(text?.trim().length).toBeGreaterThan(0);
    expect(messageForError(new ApiError({ status: 400, code }))).toBe(text);
  });

  it.each(docFieldCodes)('7.2 %s에 비어 있지 않은 문구가 있다', (code) => {
    const text = resolve(code, params);
    expect(typeof text).toBe('string');
    expect(text.trim().length).toBeGreaterThan(0);
    expect(messageForFieldError({ field: 'x', code, params })).toBe(text);
    // params가 없어도 깨지지 않는다
    expect(resolve(code, undefined).trim().length).toBeGreaterThan(0);
    expect(messageForFieldError({ field: 'x', code }).trim().length).toBeGreaterThan(0);
  });

  it('문구 표의 코드 집합이 문서와 같다(여분·누락 없음)', () => {
    expect(Object.keys(errorMessages).sort()).toEqual([...docErrorCodes].sort());
    expect(Object.keys(fieldErrorMessages).sort()).toEqual([...docFieldCodes].sort());
  });

  it('생성 타입 ErrorCode·FieldErrorCode가 문서와 같다', () => {
    expect([...generatedUnion('ErrorCode')].sort()).toEqual([...docErrorCodes].sort());
    expect([...generatedUnion('FieldErrorCode')].sort()).toEqual([...docFieldCodes].sort());
  });
});

describe('FE-06 완료 조건2 (CODE-07): messageForError', () => {
  it('모르는 코드는 일반 오류 문구', () => {
    expect(messageForError(new ApiError({ status: 418, code: 'SOMETHING_NEW' }))).toBe(
      messages.genericError,
    );
  });

  it('Object 프로토타입 키도 모르는 코드로 본다', () => {
    expect(messageForError(new ApiError({ status: 400, code: 'toString' }))).toBe(
      messages.genericError,
    );
    expect(messageForFieldError({ field: 'x', code: 'constructor' })).toBe(messages.genericError);
  });

  it.each([
    ['null', null],
    ['undefined', undefined],
    ['Error', new Error('boom 비밀번호 abc')],
    ['문자열', 'LOGIN_LOCKED'],
    ['code만 있는 객체', { code: 'LOGIN_LOCKED' }],
  ])('ApiError가 아니면(%s) 일반 오류 문구', (_n, err) => {
    expect(messageForError(err)).toBe(messages.genericError);
  });

  it('title·detail만 있는 응답(code 없음)은 일반 문구이고 서버 문장이 없다', async () => {
    const res = new Response(
      JSON.stringify({ title: '서버 제목 SECRET-T', detail: '서버 상세 SECRET-D', status: 500 }),
      { status: 500, headers: { 'Content-Type': 'application/problem+json' } },
    );
    const text = messageForError(await toApiError(res));
    expect(text).toBe(messages.genericError);
    expect(text).not.toContain('SECRET');
  });

  it('모르는 코드 + title·detail도 서버 문장을 쓰지 않는다', async () => {
    const res = new Response(
      JSON.stringify({ code: 'BRAND_NEW', title: '서버 제목 SECRET-T', detail: '상세 SECRET-D' }),
      { status: 400, headers: { 'Content-Type': 'application/problem+json' } },
    );
    const text = messageForError(await toApiError(res));
    expect(text).toBe(messages.genericError);
    expect(text).not.toContain('SECRET');
  });

  it('아는 코드 + title·detail도 고정 문구만 쓴다', async () => {
    const res = new Response(
      JSON.stringify({
        code: 'LINK_INVALID',
        title: '서버 제목 SECRET-T',
        detail: '상세 SECRET-D',
      }),
      { status: 400, headers: { 'Content-Type': 'application/problem+json' } },
    );
    const text = messageForError(await toApiError(res));
    expect(text).toBe(messages.linkInvalid);
    expect(text).not.toContain('SECRET');
  });

  it('extensions에 title·detail이 있어도 결과에 없다', () => {
    const err = new ApiError({
      status: 400,
      code: 'MALFORMED_REQUEST',
      extensions: { title: 'SECRET-T', detail: 'SECRET-D' },
    });
    expect(messageForError(err)).not.toContain('SECRET');
  });

  it('네트워크 오류는 네트워크 문구(계정 정보 없음)', () => {
    expect(messageForError(networkError())).toBe(messages.networkError);
  });

  it.each([
    [900, 15],
    [901, 16],
    [60, 1],
    [61, 2],
    [1, 1],
    [0, 1],
  ])('CURRENT_PASSWORD_LOCKED retryAfterSeconds=%i는 %i분으로 올림한다', (sec, minutes) => {
    const text = messageForError(
      new ApiError({ status: 429, code: 'CURRENT_PASSWORD_LOCKED', retryAfterSeconds: sec }),
    );
    expect(text).toBe(currentPasswordLockedMessage(minutes));
    expect(text).toContain(`${minutes}분 뒤에 다시 시도해 주세요.`);
  });

  it('CURRENT_PASSWORD_LOCKED에 시간이 없으면 대체 문구', () => {
    const text = messageForError(new ApiError({ status: 429, code: 'CURRENT_PASSWORD_LOCKED' }));
    expect(text).toBe(errorMessages.CURRENT_PASSWORD_LOCKED);
    expect(text).toContain('로그인 상태는 그대로 유지됩니다.');
  });
});

describe('FE-06 messageForFieldError params (7.2절)', () => {
  it('LENGTH_OUT_OF_RANGE는 min·max를 문구에 채운다', () => {
    expect(
      messageForFieldError({
        field: 'name',
        code: 'LENGTH_OUT_OF_RANGE',
        params: { min: 1, max: 30 },
      }),
    ).toBe('1~30자로 입력해 주세요.');
    expect(
      messageForFieldError({ field: 'memo', code: 'LENGTH_OUT_OF_RANGE', params: { max: 500 } }),
    ).toContain('500');
    expect(
      messageForFieldError({ field: 'memo', code: 'LENGTH_OUT_OF_RANGE', params: { min: 2 } }),
    ).toContain('2');
    expect(
      messageForFieldError({ field: 'memo', code: 'LENGTH_OUT_OF_RANGE', params: { min: 'x' } }),
    ).not.toContain('NaN');
  });

  it('PASSWORD_POLICY_VIOLATION은 minLength·maxLength를 채운다', () => {
    const text = messageForFieldError({
      field: 'password',
      code: 'PASSWORD_POLICY_VIOLATION',
      params: { minLength: 10, maxLength: 64 },
    });
    expect(text).toContain('10');
    expect(text).toContain('64');
  });

  it('CATEGORY_NAME_DUPLICATE는 name이 있으면 이름을 넣는다', () => {
    expect(
      messageForFieldError({
        field: 'name',
        code: 'CATEGORY_NAME_DUPLICATE',
        params: { name: '업무' },
      }),
    ).toContain('업무');
    expect(messageForFieldError({ field: 'name', code: 'CATEGORY_NAME_DUPLICATE' })).toContain(
      '같은 이름',
    );
  });

  it('START_AFTER_END는 DST로 정한 시각을 보여 주고 없으면 기본 문구', () => {
    const text = messageForFieldError({
      field: 'period',
      code: 'START_AFTER_END',
      params: {
        resolvedStart: '2027-03-14T03:30:00-04:00',
        resolvedEnd: '2027-03-14T03:10:00-04:00',
      },
    });
    expect(text).toContain('03:30');
    expect(text).toContain('03:10');
    expect(messageForFieldError({ field: 'period', code: 'START_AFTER_END' })).toBe(
      messages.endBeforeStart,
    );
  });

  it('REQUIRED·LOGIN_ID_UNAVAILABLE은 6.5·6.7절 고정 문구', () => {
    expect(messageForFieldError({ field: 'x', code: 'REQUIRED' })).toBe(messages.required);
    expect(messageForFieldError({ field: 'loginId', code: 'LOGIN_ID_UNAVAILABLE' })).toBe(
      '사용할 수 없는 로그인 식별자입니다.',
    );
  });
});

// 와이어프레임 6.7절 표의 문구(Q-158)
describe('FE-06 6.7절 고정 문구 (Q-158)', () => {
  it.each([
    ['loginFailed', '로그인 식별자 또는 비밀번호가 올바르지 않습니다.'],
    [
      'loginLocked',
      '로그인 시도가 너무 많습니다. 15분 뒤에 다시 시도하거나 비밀번호를 재설정해 주세요.',
    ],
    ['emailVerificationRequired', '이메일 인증이 필요합니다.'],
    ['verificationMailSent', '인증 메일을 보냈습니다.'],
    ['loginIdUnavailable', '사용할 수 없는 로그인 식별자입니다.'],
    [
      'passwordResetRequested',
      '입력하신 정보와 일치하는 계정이 있으면 재설정 링크를 이메일로 보냈습니다. 링크는 30분 동안 유효합니다.',
    ],
    [
      'emailChangeRequested',
      '인증 메일을 보냈습니다. 새 주소로 간 링크를 24시간 안에 열면 이메일이 바뀌고, 그 전까지는 현재 이메일이 쓰입니다.',
    ],
    ['verificationMailResent', '인증 메일을 다시 보냈습니다. 이전 링크는 쓸 수 없습니다.'],
    ['emailRequestLimited', '잠시 뒤 다시 시도해 주세요.'],
    ['rateLimited', '잠시 뒤 다시 시도해 주세요.'],
    ['withdrawnSender', '탈퇴한 회원'],
    ['deletedMessage', '(삭제된 메시지)'],
    ['linkInvalid', '유효하지 않은 링크입니다.'],
    ['shareTargetNotFound', '찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요.'],
    ['scheduleNotFound', '일정을 찾을 수 없습니다.'],
  ] as const)('%s', (key, expected) => {
    expect(messages[key]).toBe(expected);
  });

  it('와이어프레임 문서에 같은 문구가 있다(문서가 원본)', () => {
    const wire = readFileSync(root('docs/4-wireframe.md'), 'utf8');
    for (const key of [
      'loginFailed',
      'loginLocked',
      'loginIdUnavailable',
      'passwordResetRequested',
      'emailChangeRequested',
      'verificationMailResent',
      'linkInvalid',
      'shareTargetNotFound',
      'scheduleNotFound',
      'deletedMessage',
    ] as const) {
      expect(wire, key).toContain(messages[key]);
    }
    expect(wire).toContain(currentPasswordLockedMessage(0).replace('0분', '{n}분'));
  });

  it('코드 → 문구 매핑이 6.7절 문구를 쓴다', () => {
    expect(errorMessages.INVALID_CREDENTIALS).toBe(messages.loginFailed);
    expect(errorMessages.LOGIN_LOCKED).toBe(messages.loginLocked);
    expect(errorMessages.LINK_INVALID).toBe(messages.linkInvalid);
    expect(errorMessages.LOGIN_ID_UNAVAILABLE).toBe(messages.loginIdUnavailable);
    expect(errorMessages.EMAIL_REQUEST_LIMITED).toBe(messages.emailRequestLimited);
    expect(errorMessages.RATE_LIMITED).toBe(messages.rateLimited);
    expect(errorMessages.SHARE_TARGET_NOT_FOUND).toBe(messages.shareTargetNotFound);
    expect(errorMessages.SCHEDULE_NOT_FOUND).toBe(messages.scheduleNotFound);
  });

  it('계정 존재·상태를 드러내는 표현이 어떤 문구에도 없다(BR-52, BR-54, NFR-29)', () => {
    const banned = [
      '이미 사용 중인 이메일',
      '해당 계정이 없',
      '인증 대기 중인 가입',
      '변경 대기 중인 주소',
    ];
    const all = [
      ...Object.values(messages),
      ...Object.values(errorMessages),
      ...Object.keys(fieldErrorMessages).map((c) => resolve(c, params)),
    ];
    for (const text of all) for (const b of banned) expect(text).not.toContain(b);
  });

  it('문구 값에 빈 문자열이 없다', () => {
    for (const [k, v] of Object.entries(messages)) expect(v.trim(), k).not.toBe('');
  });
});

describe('FE-06 문구 함수', () => {
  it('currentPasswordLockedMessage는 {n}분을 채우고 세션 유지를 알린다(Q-180)', () => {
    const text = currentPasswordLockedMessage(7);
    expect(text).toContain('현재 비밀번호를 5번 틀려 잠시 막았습니다.');
    expect(text).toContain('7분 뒤에 다시 시도해 주세요.');
    expect(text).toContain('로그인 상태는 그대로 유지됩니다.');
    expect(text).not.toContain('{n}');
  });

  it('movedMessage·moveFailedMessage', () => {
    expect(movedMessage('2027-03-09 10:00 ~ 11:00')).toBe(
      '일정을 옮겼습니다. 2027-03-09 10:00 ~ 11:00',
    );
    expect(moveFailedMessage('충돌')).toBe(
      `옮기지 못했습니다. (충돌) ${messages.dragMoveFailedSuffix}`,
    );
  });
});

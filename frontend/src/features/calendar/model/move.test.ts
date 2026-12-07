// FE-20: 드래그 이동의 순수 규칙(요청 본문, 이동 라벨, 실패 사유). 달력 Date는 UTC 필드에 현지 값이 담긴다.
import { describe, expect, it } from 'vitest';
import { ApiError } from '@/shared/api';
import { moveFailedMessage } from '@/shared/messages';
import { occurrence, sharedOccurrence } from '../testkit';
import { moveFailureReason, movePeriodText, toRescheduleRequest } from './move';
import { isDraggable, periodTextOf, toCalendarEvent } from './occurrence';

const utc = (s: string) => new Date(`${s}Z`);

describe('끌 수 있는 일정(BR-23, BR-40, AC-29)', () => {
  it('AC29_내_단일_일정만_끌_수_있다', () => {
    expect(isDraggable(occurrence())).toBe(true);
    expect(isDraggable(occurrence({ recurring: true, occurrenceStartDate: '2027-01-13' }))).toBe(
      false,
    );
    expect(isDraggable(sharedOccurrence())).toBe(false);
  });

  it('AC29_라이브러리 이벤트에 끌기 가능 여부가 담기고 길이는 바꿀 수 없다', () => {
    expect(toCalendarEvent(occurrence())).toMatchObject({
      startEditable: true,
      durationEditable: false,
    });
    expect(toCalendarEvent(occurrence({ recurring: true }))?.startEditable).toBe(false);
    expect(toCalendarEvent(sharedOccurrence())?.startEditable).toBe(false);
  });
});

describe('EP-47 본문: 새 현지 시작만(BR-23)', () => {
  it('AC28_시각 일정은 날짜와 HH:mm, 종료는 보내지 않는다', () => {
    const body = toRescheduleRequest(utc('2027-03-05T10:00:00'), false);
    expect(body).toEqual({ startDate: '2027-03-05', startTime: '10:00' });
    expect(Object.keys(body)).not.toContain('end');
  });

  it('Q87_종일 일정은 startTime이 null이다', () => {
    expect(toRescheduleRequest(utc('2027-03-05T00:00:00'), true)).toEqual({
      startDate: '2027-03-05',
      startTime: null,
    });
  });
});

describe('이동 라벨 기간 글자(와이어프레임 6.6절 ④)', () => {
  it.each([
    ['같은 날', '2027-03-09T10:00:00', '2027-03-09T11:00:00', false, '2027-03-09 10:00 ~ 11:00'],
    [
      '날을 넘김',
      '2027-03-05T10:00:00',
      '2027-03-06T12:00:00',
      false,
      '2027-03-05 10:00 ~ 2027-03-06 12:00',
    ],
    ['종일 하루(끝 배타)', '2027-03-05T00:00:00', '2027-03-06T00:00:00', true, '2027-03-05'],
    ['종일 여러 날', '2027-03-05T00:00:00', '2027-03-08T00:00:00', true, '2027-03-05 ~ 2027-03-07'],
  ])('%s', (_n, start, end, allDay, text) => {
    expect(movePeriodText({ start: utc(start), end: utc(end), allDay })).toBe(text);
  });

  it('끝이 없으면 시작만 보인다', () => {
    expect(movePeriodText({ start: utc('2027-03-09T10:00:00'), end: null, allDay: false })).toBe(
      '2027-03-09 10:00',
    );
    expect(movePeriodText({ start: utc('2027-03-09T00:00:00'), end: null, allDay: true })).toBe(
      '2027-03-09',
    );
  });

  it('periodTextOf는 응답 기간만으로 같은 글자를 만든다', () => {
    expect(
      periodTextOf({
        allDay: false,
        start: '2027-03-09T10:00:00-05:00',
        end: '2027-03-09T11:00:00-05:00',
        startDate: null,
        endDate: null,
      }),
    ).toBe('2027-03-09 10:00 ~ 11:00');
  });
});

describe('실패 사유(NFR-53, AC-90)', () => {
  const err = (code: string, status: number, errors: ApiError['errors'] = []) =>
    new ApiError({ status, code, errors });

  it('AC90_DST로 정한 시작이 종료보다 늦으면 정한 시각을 담은 사유다', () => {
    const reason = moveFailureReason(
      err('VALIDATION_FAILED', 422, [
        {
          field: 'period',
          code: 'START_AFTER_END',
          params: {
            resolvedStart: '2027-03-14T03:30:00-04:00',
            resolvedEnd: '2027-03-14T03:15:00-04:00',
          },
        },
      ]),
    );
    expect(reason).toBe('정해진 시작 03:30이 종료 03:15보다 늦어 저장할 수 없습니다.');
    expect(moveFailedMessage(reason)).toContain('일정 수정에서 날짜를 바꿀 수 있습니다.');
  });

  it('종일↔시각 전환 시도는 편집으로 안내한다(Q-87)', () => {
    expect(
      moveFailureReason(
        err('VALIDATION_FAILED', 422, [
          { field: 'startTime', code: 'ALL_DAY_CONVERSION_NOT_ALLOWED' },
        ]),
      ),
    ).toBe('종일과 시각 지정은 일정 수정에서 바꿀 수 있습니다.');
  });

  it('필드 오류가 없는 검증 실패는 일반 검증 문구다', () => {
    expect(moveFailureReason(err('VALIDATION_FAILED', 422))).not.toBe('');
  });

  it.each([
    ['SCHEDULE_NOT_MOVABLE', 422, '반복 일정은 끌어서 옮길 수 없습니다'],
    ['CONCURRENT_MODIFICATION', 409, '다른 곳에서 일정이 먼저 바뀌었습니다'],
    ['SCHEDULE_NOT_FOUND', 404, '일정을 찾을 수 없습니다.'],
    ['RATE_LIMITED', 429, '잠시 뒤 다시 시도해 주세요.'],
  ])('%s', (code, status, text) => {
    expect(moveFailureReason(err(code, status))).toBe(text);
  });

  it('네트워크 오류·알 수 없는 오류도 문구가 있다', () => {
    expect(moveFailureReason(new ApiError({ status: 0, code: 'NETWORK_ERROR' }))).not.toBe('');
    expect(moveFailureReason(new Error('x'))).not.toBe('');
  });
});

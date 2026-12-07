// EP-41~EP-45 엔드포인트 함수(DEP-09). 서버 호출은 shared/api 클라이언트로만 한다.
import { apiClient, type components } from '@/shared/api';

export type ScheduleInput = components['schemas']['ScheduleInput'];
export type ScheduleDetail = components['schemas']['ScheduleDetail'];
export type Recurrence = components['schemas']['Recurrence'];
export type ValidationResult = components['schemas']['ValidationResult'];
export type ScheduleCompletion = components['schemas']['ScheduleCompletion'];
export type OccurrenceCompletion = components['schemas']['OccurrenceCompletion'];

/** EP-41 일정 등록. 시각은 요청한 회원 시간대의 현지 값이다. 자동 재전송하지 않는다(Q-215). */
export function createSchedule(body: ScheduleInput): Promise<ScheduleDetail> {
  return apiClient.request<ScheduleDetail>('POST', '/schedules', { body });
}

/** EP-43 일정 상세. 반복 일정은 `occurrenceStartDate`로 회차를 지정한다(없으면 서버가 기본 회차를 연다, Q-217). */
export function getSchedule(id: string, occurrenceStartDate?: string): Promise<ScheduleDetail> {
  return apiClient.request<ScheduleDetail>('GET', `/schedules/${id}`, {
    ...(occurrenceStartDate ? { query: { occurrenceStartDate } } : {}),
  });
}

/** EP-46 일정 삭제(반복은 모든 회차) */
export function deleteSchedule(id: string): Promise<void> {
  return apiClient.request<void>('DELETE', `/schedules/${id}`);
}

/** EP-48 단일 일정 완료 표시·해제(멱등) */
export function setScheduleCompletion(id: string, completed: boolean): Promise<ScheduleCompletion> {
  return apiClient.request<ScheduleCompletion>('PUT', `/schedules/${id}/completion`, {
    body: { completed },
  });
}

/** EP-49 반복 회차 완료 표시·해제(멱등) */
export function setOccurrenceCompletion(
  id: string,
  occurrenceStartDate: string,
  completed: boolean,
): Promise<OccurrenceCompletion> {
  return apiClient.request<OccurrenceCompletion>(
    'PUT',
    `/schedules/${id}/occurrences/${occurrenceStartDate}/completion`,
    { body: { completed } },
  );
}

/** EP-44 일정 수정(전체 교체, 반복은 전체 단위) */
export function updateSchedule(id: string, body: ScheduleInput): Promise<ScheduleDetail> {
  return apiClient.request<ScheduleDetail>('PUT', `/schedules/${id}`, { body });
}

/**
 * EP-42(등록, `id` 없음) / EP-45(수정) 검증 전용. 저장하지 않고 DST로 정해질 기간·규칙 위반·
 * 지워질 완료 기록 수를 계산한다. 위반이 있어도 200이다(Q-112, Q-206).
 */
export function validateSchedule(
  id: string | undefined,
  body: ScheduleInput,
): Promise<ValidationResult> {
  return apiClient.request<ValidationResult>(
    'POST',
    id ? `/schedules/${id}/validations` : '/schedules/validations',
    { body },
  );
}

export type ScheduleFilterOptions = components['schemas']['ScheduleFilters'];
export type SharerOption = components['schemas']['SharerOption'];
export type CategoryOption = components['schemas']['CategoryOption'];

/** EP-51 공유자·카테고리 필터 선택지(나누지 않음). 진행 상태 4종은 고정이라 주지 않는다. */
export function getScheduleFilters(): Promise<ScheduleFilterOptions> {
  return apiClient.request<ScheduleFilterOptions>('GET', '/schedule-filters');
}

export type ScheduleSummary = components['schemas']['ScheduleSummary'];
export type ScheduleList = components['schemas']['ScheduleList'];
export type ScheduleSort = components['schemas']['ScheduleSort'];

/**
 * EP-40 일정 목록 한 쪽(100건). `query`는 필터(`filterQuery`)와 `sort`이고 `cursor`는 이전 응답의 `nextCursor`다.
 * 조건이 바뀌었거나 손상된 커서는 400 `INVALID_CURSOR`다(API 설계 2.5절).
 */
export function listSchedules(
  query: Record<string, string[] | string>,
  cursor?: string,
): Promise<ScheduleList> {
  return apiClient.request<ScheduleList>('GET', '/schedules', {
    query: { ...query, ...(cursor ? { cursor } : {}) },
  });
}

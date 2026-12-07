// EP-47 드래그 이동(DEP-09). 서버 호출은 shared/api 클라이언트로만 한다.
import { apiClient, type components } from '@/shared/api';

export type RescheduleRequest = components['schemas']['RescheduleRequest'];
export type RescheduledSchedule = components['schemas']['ScheduleSummary'];

/**
 * EP-47: 새 현지 시작만 보낸다. 종료·기간 길이·일광 절약 시간 처리는 서버가 정한다(BR-23, BR-61).
 * 종일 일정은 `startTime`이 null이다(종류 변경 불가, Q-87). 자동 재전송하지 않는다.
 */
export function rescheduleSchedule(
  id: string,
  body: RescheduleRequest,
): Promise<RescheduledSchedule> {
  return apiClient.request<RescheduledSchedule>('POST', `/schedules/${id}/reschedule`, { body });
}

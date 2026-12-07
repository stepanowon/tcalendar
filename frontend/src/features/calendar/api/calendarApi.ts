// EP-50 캘린더 회차 조회(DEP-09). 서버 호출은 shared/api 클라이언트로만 한다.
import { apiClient, type components } from '@/shared/api';

export type OccurrenceList = components['schemas']['OccurrenceList'];

export type OccurrenceQuery = {
  /** 보이는 첫날(포함) */
  from: string;
  /** 보이는 마지막 날(포함, from부터 최대 42일) */
  to: string;
  sharer: readonly string[];
  category: readonly string[];
  status: readonly string[];
};

/** 필터 값은 같은 이름을 반복해 보낸다. 비어 있으면 그 종류는 보내지 않는다(전체). */
export function occurrenceQuery(q: OccurrenceQuery): Record<string, string | string[]> {
  return {
    from: q.from,
    to: q.to,
    ...(q.sharer.length ? { sharer: [...q.sharer] } : {}),
    ...(q.category.length ? { category: [...q.category] } : {}),
    ...(q.status.length ? { status: [...q.status] } : {}),
  };
}

/** EP-50: 조회 기간의 회차를 펼쳐 받는다(나누지 않음, 시작 오름차순). */
export function listOccurrences(q: OccurrenceQuery): Promise<OccurrenceList> {
  return apiClient.request<OccurrenceList>('GET', '/calendar/occurrences', {
    query: occurrenceQuery(q),
  });
}

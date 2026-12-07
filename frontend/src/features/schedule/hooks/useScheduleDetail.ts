'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  deleteSchedule,
  getSchedule,
  setOccurrenceCompletion,
  setScheduleCompletion,
  type ScheduleDetail,
} from '../api/scheduleApi';
import { scheduleKeys } from '../api/queryKeys';

/** EP-43 일정 상세(SCR-09). 반복 일정은 `occurrence`(회차 시작 일자)로 회차를 정한다. */
export function useScheduleDetail(id: string, occurrence: string | undefined) {
  return useQuery({
    queryKey: scheduleKeys.view(id, occurrence),
    queryFn: () => getSchedule(id, occurrence),
    retry: false,
  });
}

/**
 * EP-48(단일) / EP-49(반복 회차) 완료 표시·해제. 응답의 완료 여부와 진행 상태를 보고 있는 상세에
 * 바로 반영하고, 목록·캘린더 등 다른 조회는 무효화한다(와이어프레임 5.10절 ⑬).
 */
export function useSetCompletion(id: string, occurrence: string | undefined) {
  const queryClient = useQueryClient();
  const viewKey = scheduleKeys.view(id, occurrence);
  return useMutation({
    /** `occurrenceStartDate`는 반복 일정에서 보고 있는 회차(없으면 단일 일정) */
    mutationFn: ({
      completed,
      occurrenceStartDate,
    }: {
      completed: boolean;
      occurrenceStartDate?: string;
    }) =>
      occurrenceStartDate
        ? setOccurrenceCompletion(id, occurrenceStartDate, completed)
        : setScheduleCompletion(id, completed),
    onSuccess: (result) => {
      queryClient.setQueryData<ScheduleDetail>(viewKey, (old) =>
        old ? { ...old, completed: result.completed, progressStatus: result.progressStatus } : old,
      );
      const current = queryClient.getQueryCache().find({ queryKey: viewKey });
      return queryClient.invalidateQueries({
        predicate: (q) => q.queryKey[0] !== 'member' && q !== current,
      });
    },
  });
}

/** EP-46 일정 삭제. 성공하면 일정·카테고리(일정 수) 등 조회를 무효화한다. */
export function useDeleteSchedule(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => deleteSchedule(id),
    onSuccess: () => {
      // 삭제한 일정의 상세는 다시 불러오지 않는다(404가 되므로)
      const gone = scheduleKeys.detail(id);
      return queryClient.invalidateQueries({
        predicate: (q) =>
          q.queryKey[0] !== 'member' &&
          !(q.queryKey.length >= gone.length && gone.every((k, i) => q.queryKey[i] === k)),
      });
    },
  });
}

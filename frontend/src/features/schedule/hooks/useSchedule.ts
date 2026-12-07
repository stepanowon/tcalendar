'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  createSchedule,
  getSchedule,
  updateSchedule,
  type ScheduleDetail,
  type ScheduleInput,
} from '../api/scheduleApi';
import { scheduleKeys } from '../api/queryKeys';

/** EP-43 일정 상세(수정 모드 값 불러오기). 수정 중 값이 바뀌지 않도록 다시 불러오지 않는다. */
export function useSchedule(id: string | undefined) {
  return useQuery({
    queryKey: scheduleKeys.detail(id ?? ''),
    queryFn: () => getSchedule(id as string),
    enabled: id !== undefined,
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
}

/**
 * EP-41(`id` 없음) / EP-44(`id` 있음) 저장. 성공하면 일정·카테고리(일정 수) 등 회원 정보 밖의 조회를
 * 무효화해 SCR-07·SCR-08이 다시 그려진다(와이어프레임 5.10절 ⑬).
 */
export function useSaveSchedule(id: string | undefined) {
  const queryClient = useQueryClient();
  return useMutation<ScheduleDetail, unknown, ScheduleInput>({
    mutationFn: (body) => (id ? updateSchedule(id, body) : createSchedule(body)),
    onSuccess: () =>
      queryClient.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'member' }),
  });
}

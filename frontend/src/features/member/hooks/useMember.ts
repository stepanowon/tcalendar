'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { getSession, setSession } from '@/shared/api';
import {
  getMe,
  listTimeZones,
  updateMe,
  type Member,
  type UpdateMeRequest,
} from '../api/memberApi';

export const memberKeys = {
  me: ['member', 'me'] as const,
  timeZones: ['member', 'time-zones'] as const,
};

/** EP-20 내 정보 */
export function useMe() {
  return useQuery({ queryKey: memberKeys.me, queryFn: getMe });
}

/** EP-25 시간대 목록(정적 자료라 다시 불러오지 않는다) */
export function useTimeZones() {
  return useQuery({ queryKey: memberKeys.timeZones, queryFn: listTimeZones, staleTime: Infinity });
}

/**
 * EP-21 표시 이름·시간대 수정. 성공하면 내 정보와 메모리 세션의 회원 정보를 바꾸고,
 * 시간대가 바뀌었으면 일정 조회가 새 시간대로 다시 그려지도록 다른 조회를 무효화한다.
 */
export function useUpdateMe() {
  const queryClient = useQueryClient();
  return useMutation<Member, unknown, UpdateMeRequest>({
    mutationFn: updateMe,
    onSuccess: (member, body) => {
      queryClient.setQueryData(memberKeys.me, member);
      const session = getSession();
      if (session) setSession({ ...session, member });
      if (body.timeZone !== undefined) {
        void queryClient.invalidateQueries({
          predicate: (q) => q.queryKey[0] !== 'member',
        });
      }
    },
  });
}

'use client';

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  approveShareRequest,
  cancelShare,
  cancelShareRequest,
  countReceivedShareRequests,
  createShareRequest,
  findShareTarget,
  listReceivedShareRequests,
  listSentShareRequests,
  listShares,
  rejectShareRequest,
  releaseShare,
  type ShareRequestCreateRequest,
} from '../api/sharingApi';
import { sharingKeys } from '../api/queryKeys';

/** EP-60 대상 찾기. 눌렀을 때만 부르는 동작이라 변경 훅으로 둔다(캐시하지 않는다) */
export function useFindShareTarget() {
  return useMutation({ mutationFn: (loginId: string) => findShareTarget(loginId) });
}

/** EP-61 공유 요청. 성공하면 보낸 요청 목록을 다시 불러온다 */
export function useCreateShareRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: ShareRequestCreateRequest) => createShareRequest(body),
    onSuccess: () => qc.invalidateQueries({ queryKey: sharingKeys.sent() }),
  });
}

/** EP-62 보낸 요청 목록(커서 이어 붙이기, `[ 더 보기 ]`) */
export function useSentShareRequests() {
  return useInfiniteQuery({
    queryKey: sharingKeys.sent(),
    queryFn: ({ pageParam }) => listSentShareRequests(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

/** EP-67 대기 요청 취소. 이미 처리됐어도(409) 목록이 바뀌었을 수 있어 성공·실패 모두 다시 불러온다 */
export function useCancelShareRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cancelShareRequest(id),
    onSettled: () => qc.invalidateQueries({ queryKey: sharingKeys.sent() }),
  });
}

/** EP-70 공유 관계와 철회 기록 */
export function useShares() {
  return useQuery({ queryKey: sharingKeys.shares(), queryFn: listShares });
}

/** EP-71 공유 취소(공유자). 이미 철회됐어도(409, 404) 목록이 바뀌었을 수 있어 성공·실패 모두 다시 불러온다 */
export function useCancelShare() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (shareId: string) => cancelShare(shareId),
    onSettled: () => qc.invalidateQueries({ queryKey: sharingKeys.shares() }),
  });
}

/** EP-72 공유 해제(요청자). 성공·실패 모두 목록을 다시 불러온다 */
export function useReleaseShare() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (shareId: string) => releaseShare(shareId),
    onSettled: () => qc.invalidateQueries({ queryKey: sharingKeys.shares() }),
  });
}

/** EP-63 받은 대기 요청 목록(커서 이어 붙이기, `[ 더 보기 ]`) */
export function useReceivedShareRequests() {
  return useInfiniteQuery({
    queryKey: sharingKeys.receivedList(),
    queryFn: ({ pageParam }) => listReceivedShareRequests(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

/** EP-64 받은 대기 요청 전체 건수(SCR-13 ① 헤더) */
export function useReceivedCount() {
  return useQuery({ queryKey: sharingKeys.receivedCount(), queryFn: countReceivedShareRequests });
}

/** EP-65 승인. 성공·실패(이미 처리됨, 만료) 모두 목록과 건수를 다시 불러오고, 성공하면 공유 관계도 무효화한다 */
export function useApproveShareRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, categoryIds }: { id: string; categoryIds: string[] }) =>
      approveShareRequest(id, categoryIds),
    onSuccess: () => qc.invalidateQueries({ queryKey: sharingKeys.shares() }),
    onSettled: () => qc.invalidateQueries({ queryKey: sharingKeys.received() }),
  });
}

/** EP-66 거절. 이미 처리됐어도(409) 목록이 바뀌었을 수 있어 성공·실패 모두 목록과 건수를 다시 불러온다 */
export function useRejectShareRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => rejectShareRequest(id),
    onSettled: () => qc.invalidateQueries({ queryKey: sharingKeys.received() }),
  });
}

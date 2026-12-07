'use client';

import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';
import { scheduleKeys } from '@/features/schedule';
import { ApiError } from '@/shared/api';
import { moveFailedMessage, movedMessage } from '@/shared/messages';
import { useToast } from '@/shared/ui';
import { rescheduleSchedule, type RescheduleRequest } from '../api/moveApi';
import { moveFailureReason } from '../model/move';
import { periodTextOf } from '../model/occurrence';

/**
 * 드래그 이동(FR-25, UC-10). 놓으면 새 현지 시작만 EP-47로 보낸다.
 * 성공하면 캘린더·목록·상세를 다시 불러오고 토스트로 새 기간을 알리며, 실패하면 `revert`로 원위치하고
 * 토스트로 사유를 알린다(NFR-53). 이미 없어졌거나 다른 곳에서 바뀐 경우(404·409)는 화면도 다시 불러온다.
 */
export function useMoveSchedule() {
  const client = useQueryClient();
  const toast = useToast();
  return useCallback(
    async (id: string, body: RescheduleRequest, revert: () => void): Promise<void> => {
      const refresh = () => client.invalidateQueries({ queryKey: scheduleKeys.all });
      try {
        const moved = await rescheduleSchedule(id, body);
        toast.success(movedMessage(periodTextOf(moved.period)));
        await refresh();
      } catch (err) {
        revert();
        toast.error(moveFailedMessage(moveFailureReason(err)));
        if (err instanceof ApiError && (err.status === 404 || err.status === 409)) await refresh();
      }
    },
    [client, toast],
  );
}

'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  createCategory,
  deleteCategory,
  getDeletionImpact,
  listCategories,
  renameCategory,
} from '../api/categoryApi';
import { categoryKeys } from '../api/queryKeys';

/** 내 카테고리 목록(EP-30). 일정·공유 기능이 선택지로 쓰는 공개 훅이다. */
export function useCategories() {
  return useQuery({ queryKey: categoryKeys.list(), queryFn: listCategories });
}

/** 카테고리 추가(EP-31). 끝나면 목록을 다시 불러온다. */
export function useCreateCategory() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => createCategory(name),
    onSuccess: () => qc.invalidateQueries({ queryKey: categoryKeys.all }),
  });
}

/** 카테고리 이름 수정(EP-32) */
export function useRenameCategory() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => renameCategory(id, name),
    onSuccess: () => qc.invalidateQueries({ queryKey: categoryKeys.all }),
  });
}

/** 삭제 영향 조회(EP-33). 대화상자를 연 동안만(`enabled`) 부르고 캐시하지 않는다(조회 시점 값). */
export function useDeletionImpact(id: string, enabled: boolean) {
  return useQuery({
    queryKey: categoryKeys.deletionImpact(id),
    queryFn: () => getDeletionImpact(id),
    enabled,
    gcTime: 0,
  });
}

/** 카테고리 삭제(EP-34). 실패(예: 이미 삭제됨 404)해도 목록을 다시 불러온다. */
export function useDeleteCategory() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteCategory(id),
    onSettled: () => qc.invalidateQueries({ queryKey: categoryKeys.all }),
  });
}

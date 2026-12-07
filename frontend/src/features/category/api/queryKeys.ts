/** 카테고리 쿼리 키. 변경 후에는 `all`을 무효화한다. */
export const categoryKeys = {
  all: ['categories'] as const,
  list: () => [...categoryKeys.all, 'list'] as const,
  deletionImpact: (id: string) => [...categoryKeys.all, 'deletion-impact', id] as const,
};

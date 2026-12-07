// EP-30~EP-34 엔드포인트 함수(DEP-09). 서버 호출은 shared/api 클라이언트로만 한다.
import { apiClient, type components } from '@/shared/api';

export type Category = components['schemas']['Category'];
export type CategoryDeletionImpact = components['schemas']['CategoryDeletionImpact'];
export type CategoryShareImpact = components['schemas']['CategoryShareImpact'];

/** EP-30 내 카테고리 목록. '기본'이 맨 앞, 나머지는 만든 순서다. */
export async function listCategories(): Promise<Category[]> {
  const res = await apiClient.request<components['schemas']['CategoryList']>('GET', '/categories');
  return res.items;
}

/** EP-31 카테고리 추가 */
export function createCategory(name: string): Promise<Category> {
  return apiClient.request<Category>('POST', '/categories', { body: { name } });
}

/** EP-32 카테고리 이름 수정 */
export function renameCategory(id: string, name: string): Promise<Category> {
  return apiClient.request<Category>('PATCH', `/categories/${encodeURIComponent(id)}`, {
    body: { name },
  });
}

/** EP-33 삭제 영향 조회 */
export function getDeletionImpact(id: string): Promise<CategoryDeletionImpact> {
  return apiClient.request<CategoryDeletionImpact>(
    'GET',
    `/categories/${encodeURIComponent(id)}/deletion-impact`,
  );
}

/** EP-34 카테고리 삭제 */
export function deleteCategory(id: string): Promise<void> {
  return apiClient.request<void>('DELETE', `/categories/${encodeURIComponent(id)}`);
}

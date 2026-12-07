// EP-60~EP-67, EP-70~EP-72 엔드포인트 함수(DEP-09). 서버 호출은 shared/api 클라이언트로만 한다.
import { apiClient, type components } from '@/shared/api';

export type ShareTarget = components['schemas']['ShareTarget'];
export type SentShareRequest = components['schemas']['SentShareRequest'];
export type SentShareRequestList = components['schemas']['SentShareRequestList'];
export type ShareRequestStatus = components['schemas']['ShareRequestStatus'];
export type ReceivedShareRequest = components['schemas']['ReceivedShareRequest'];
export type ReceivedShareRequestList = components['schemas']['ReceivedShareRequestList'];
export type PendingShareRequestCount = components['schemas']['PendingShareRequestCount'];
export type ShareApproval = components['schemas']['ShareApproval'];
export type ShareOverview = components['schemas']['ShareOverview'];
export type ReceivingShare = components['schemas']['ReceivingShare'];
export type GivingShare = components['schemas']['GivingShare'];
export type RevokedShare = components['schemas']['RevokedShare'];
export type RevokeReason = components['schemas']['RevokeReason'];
export type ShareRequestCreateRequest = components['schemas']['ShareRequestCreateRequest'];

/** EP-60 공유 대상 찾기(정확 일치). 표시 이름만 돌아온다 */
export function findShareTarget(loginId: string): Promise<ShareTarget> {
  return apiClient.request<ShareTarget>('GET', `/share-targets/${encodeURIComponent(loginId)}`);
}

/** EP-61 공유 요청 */
export function createShareRequest(body: ShareRequestCreateRequest): Promise<SentShareRequest> {
  return apiClient.request<SentShareRequest>('POST', '/share-requests', { body });
}

/** EP-62 보낸 요청 목록 한 쪽(요청 시각 최신순, 100건) */
export function listSentShareRequests(cursor?: string): Promise<SentShareRequestList> {
  return apiClient.request<SentShareRequestList>('GET', '/share-requests/sent', {
    ...(cursor ? { query: { cursor } } : {}),
  });
}

/** EP-63 받은 대기 요청 목록 한 쪽(요청 시각 오름차순, 100건) */
export function listReceivedShareRequests(cursor?: string): Promise<ReceivedShareRequestList> {
  return apiClient.request<ReceivedShareRequestList>('GET', '/share-requests/received', {
    ...(cursor ? { query: { cursor } } : {}),
  });
}

/** EP-64 받은 대기 요청 건수(기한 전) */
export function countReceivedShareRequests(): Promise<PendingShareRequestCount> {
  return apiClient.request<PendingShareRequestCount>('GET', '/share-requests/received/count');
}

/** EP-65 공유 요청 승인(내 카테고리 1개 이상). 기존 ACTIVE 관계면 범위를 교체한다 */
export function approveShareRequest(id: string, categoryIds: string[]): Promise<ShareApproval> {
  return apiClient.request<ShareApproval>(
    'POST',
    `/share-requests/${encodeURIComponent(id)}/approval`,
    { body: { categoryIds } },
  );
}

/** EP-66 공유 요청 거절. 본문·사유 없음, 204 */
export function rejectShareRequest(id: string): Promise<void> {
  return apiClient.request<void>('POST', `/share-requests/${encodeURIComponent(id)}/rejection`);
}

/** EP-67 대기 요청 취소(요청자). 본문 없음 */
export function cancelShareRequest(id: string): Promise<SentShareRequest> {
  return apiClient.request<SentShareRequest>(
    'POST',
    `/share-requests/${encodeURIComponent(id)}/cancellation`,
  );
}

/** EP-70 공유 관계와 철회 기록(공유받는 중, 공유 중, 철회 기록을 한 번에) */
export function listShares(): Promise<ShareOverview> {
  return apiClient.request<ShareOverview>('GET', '/shares');
}

/** EP-71 공유 취소(공유자). 본문 없음, 204 */
export function cancelShare(shareId: string): Promise<void> {
  return apiClient.request<void>('POST', `/shares/${encodeURIComponent(shareId)}/cancellation`);
}

/** EP-72 공유 해제(요청자). 본문 없음, 204 */
export function releaseShare(shareId: string): Promise<void> {
  return apiClient.request<void>('POST', `/shares/${encodeURIComponent(shareId)}/release`);
}

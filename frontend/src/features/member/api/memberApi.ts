// EP-03, EP-20~EP-25 엔드포인트 함수(DEP-09). 서버 호출은 shared/api 클라이언트로만 한다.
import { apiClient, type components } from '@/shared/api';

export type Member = components['schemas']['Member'];
export type UpdateMeRequest = components['schemas']['UpdateMeRequest'];

/** EP-03 로그아웃(현재 세션의 Refresh Token 폐기). 204 */
export function logoutRequest(): Promise<void> {
  return apiClient.request<void>('DELETE', '/auth/sessions/current');
}

/** EP-20 내 정보 조회 */
export function getMe(): Promise<Member> {
  return apiClient.request<Member>('GET', '/me');
}

/** EP-21 표시 이름·시간대 수정. 보낸 필드만 바뀐다 */
export function updateMe(body: UpdateMeRequest): Promise<Member> {
  return apiClient.request<Member>('PATCH', '/me', { body });
}

/** EP-25 지원 시간대 목록 */
export async function listTimeZones(): Promise<string[]> {
  const res = await apiClient.request<components['schemas']['TimeZoneList']>('GET', '/time-zones');
  return res.items;
}

export type ChangePasswordRequest = components['schemas']['ChangePasswordRequest'];
export type EmailChangeRequest = components['schemas']['EmailChangeRequest'];
export type WithdrawalRequest = components['schemas']['WithdrawalRequest'];
export type TokenResponse = components['schemas']['TokenResponse'];

/** EP-22 비밀번호 변경. 성공하면 새 Access Token과 회원 정보를 준다(다른 세션은 서버가 폐기) */
export function changePassword(body: ChangePasswordRequest): Promise<TokenResponse> {
  return apiClient.request<TokenResponse>('PUT', '/me/password', { body });
}

/** EP-23 이메일 변경 요청. 202, 본문 없음. 새 주소의 사용 여부와 관계없이 응답이 같다 */
export function requestEmailChange(body: EmailChangeRequest): Promise<void> {
  return apiClient.request<void>('POST', '/me/email-changes', { body });
}

/** EP-24 회원 탈퇴. 204 */
export function withdraw(body: WithdrawalRequest): Promise<void> {
  return apiClient.request<void>('POST', '/me/withdrawal', { body });
}

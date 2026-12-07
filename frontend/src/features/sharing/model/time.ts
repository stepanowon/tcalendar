import { formatDate, formatTime } from '@/shared/lib';

/**
 * 서버가 보는 회원 시간대 오프셋으로 준 RFC 3339 시각을 `YYYY-MM-DD HH:mm`로 바꾼다(NFR-43).
 * 시간대 계산은 하지 않고 적힌 현지 값을 그대로 읽는다(API 2.3절).
 */
export function formatDateTime(iso: string): string {
  return `${formatDate(iso)} ${formatTime(iso)}`;
}

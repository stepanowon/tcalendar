// 로그아웃 진행 표시. 세션이 비워질 때 로그인 후 레이아웃이 "로그인이 필요합니다" 이동을 하지 않게 한다.
import { getSession, subscribe } from '@/shared/api';

let loggingOut = false;

export function beginLogout(): void {
  loggingOut = true;
}

export function isLoggingOut(): boolean {
  return loggingOut;
}

// 새 세션이 생기면(다음 로그인) 표시를 푼다
subscribe(() => {
  if (getSession()) loggingOut = false;
});

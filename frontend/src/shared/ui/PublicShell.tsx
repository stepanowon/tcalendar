import type { ReactNode } from 'react';
import { messages } from '@/shared/messages';
import { shellLabels } from './nav';

/** 로그인 전 화면(SCR-01~SCR-06)의 단순 틀: 상단에 서비스 이름만, 본문은 가운데(와이어프레임 4.1절, 스타일 가이드 5.2절). */
export function PublicShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-bg-surface lg:bg-bg-page">
      <header className="flex h-(--size-topbar) items-center border-b border-border-subtle bg-bg-surface px-4 md:px-6">
        <span className="text-lg font-bold text-text-primary">{shellLabels.brand}</span>
      </header>
      <main
        id="main"
        className="mx-auto w-full max-w-100 min-w-0 flex-1 p-4 lg:my-10 lg:flex-none lg:rounded-lg lg:border lg:border-border-default lg:bg-bg-surface lg:p-6"
      >
        {children}
      </main>
    </div>
  );
}

/** 세션 확인 중, 이동 중 화면(6.8절 "불러오는 중"). */
export function LoadingScreen() {
  return (
    <div
      role="status"
      className="grid min-h-dvh place-items-center bg-bg-page text-md text-text-muted"
    >
      {messages.loading}
    </div>
  );
}

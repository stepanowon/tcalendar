'use client';

import { useId, useState, type ReactNode } from 'react';
import { messages } from '@/shared/messages';
import { Button } from '../form/Button';
import { Icon } from '../icons';
import { uiLabels } from '../labels';

/**
 * 불러오는 중(와이어프레임 6.8절). 자리 표시 줄과 "불러오는 중" 글자, `aria-busy`.
 * 회전은 `prefers-reduced-motion`이면 멈춘다.
 */
export function Loading({
  lines = 3,
  label = messages.loading,
}: {
  lines?: number;
  label?: string;
}) {
  return (
    <div role="status" aria-busy="true" className="space-y-2 p-3">
      <div aria-hidden="true" className="space-y-2">
        {Array.from({ length: lines }, (_, i) => (
          <div key={i} className="h-5 rounded-sm bg-bg-subtle" />
        ))}
      </div>
      <p className="flex items-center gap-1 text-xs text-text-muted">
        <Icon name="spinner" />
        <span>{label}</span>
      </p>
    </div>
  );
}

/** 빈 상태: 왜 비었는지 한 문장과 이어서 할 행동 하나(`action`, 버튼). 그림은 없다. */
export function EmptyState({ message, action }: { message: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-4 py-8 text-center">
      <p className="text-body text-text-secondary">{message}</p>
      {action}
    </div>
  );
}

/** 불러오기 실패: "… 불러오지 못했습니다. [다시 시도]". 보이던 입력·필터는 이 컴포넌트 밖이라 그대로 남는다. */
export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center gap-2 rounded-md border border-error-fg bg-error-bg p-3 text-sm"
    >
      <Icon name="alert" className="text-error-fg" />
      <p className="min-w-0 flex-1 text-error-fg">{message}</p>
      {onRetry ? <Button onClick={onRetry}>{messages.retry}</Button> : null}
    </div>
  );
}

/**
 * 권한 없음. 다른 회원의 자원과 없는 자원을 구별하지 않는 같은 화면 "…을 찾을 수 없습니다. [닫기]"(Q-94).
 * 문구는 호출 쪽이 `messages`에서 고른다(예: `messages.scheduleNotFound`).
 */
export function ForbiddenState({ message, onClose }: { message: string; onClose?: () => void }) {
  return (
    <div className="flex flex-col items-center gap-3 px-4 py-8 text-center">
      <p className="text-body text-text-secondary">{message}</p>
      {onClose ? <Button onClick={onClose}>{messages.closeAction}</Button> : null}
    </div>
  );
}

/** 읽기 전용 라벨: 자물쇠 + "읽기 전용" 글자. 변경 수단은 숨기고(비활성으로 남기지 않는다) 이 라벨로 알린다. */
export function ReadOnlyLabel() {
  return (
    <span className="inline-flex items-center gap-1 text-xs font-medium text-text-secondary">
      <Icon name="lock" size="xs" />
      {messages.readOnly}
    </span>
  );
}

/** 칩·카드 한 줄 요약용. 말줄임하고 전체는 `title`로도 보인다. */
export function TruncatedText({ children }: { children: string }) {
  return (
    <span title={children} className="block min-w-0 truncate">
      {children}
    </span>
  );
}

/**
 * 긴 내용: 줄 수만 보이고 말줄임, `[전체 보기]`로 펼친다(`aria-expanded`).
 * 글자 수(코드 포인트)가 `collapseAt` 이하이면 펼침 버튼 없이 전체를 보인다.
 */
export function ExpandableText({
  text,
  lines = 3,
  collapseAt = 120,
}: {
  text: string;
  lines?: number;
  collapseAt?: number;
}) {
  const [expanded, setExpanded] = useState(false);
  const id = useId();
  const long = Array.from(text).length > collapseAt;
  return (
    <div>
      <p
        id={id}
        className="wrap-anywhere whitespace-pre-line"
        style={
          long && !expanded
            ? {
                display: '-webkit-box',
                WebkitBoxOrient: 'vertical',
                WebkitLineClamp: lines,
                overflow: 'hidden',
              }
            : undefined
        }
      >
        {text}
      </p>
      {long ? (
        <Button
          variant="text"
          size="sm"
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => setExpanded((v) => !v)}
        >
          {expanded ? uiLabels.collapse : uiLabels.expand}
        </Button>
      ) : null}
    </div>
  );
}

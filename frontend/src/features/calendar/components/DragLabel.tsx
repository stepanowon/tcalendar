'use client';

export type DragHint = { blocked: boolean; text: string };

/**
 * 끌기 중 안내(와이어프레임 6.6절 ①④⑤, 스타일 가이드 7.7절). 새 기간을 글자로 보이고(색에 기대지 않는다),
 * 놓을 수 없는 곳은 금지 표시와 글자로 알린다. 낭독기에는 `role="status"`로 읽힌다.
 */
export function DragLabel({ hint }: { hint: DragHint | null }) {
  return (
    <div role="status" aria-live="polite" className="min-h-0">
      {hint ? (
        <p
          data-blocked={hint.blocked ? '' : undefined}
          className={`tabular sticky top-0 z-20 inline-flex items-center gap-1 rounded-md px-3 py-1 text-xs shadow-raised ${
            hint.blocked
              ? 'border-2 border-dashed border-error-fg bg-error-bg text-error-fg'
              : 'bg-bg-inverse text-text-inverse'
          }`}
        >
          {hint.blocked ? <span aria-hidden="true">{'<!>'}</span> : null}
          {hint.text}
        </p>
      ) : null}
    </div>
  );
}

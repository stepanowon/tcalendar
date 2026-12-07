'use client';

import { useId, type ReactNode } from 'react';

type Props = {
  title: string;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
};

/**
 * SCR-17의 접고 펼치는 섹션. 한 번에 한 섹션만 펼친다(부모가 관리).
 * 접어도 본문은 DOM에 남겨(`hidden`) 입력한 값이 유지된다(NFR-04).
 */
export function SecuritySection({ title, open, onToggle, children }: Props) {
  const panelId = useId();
  return (
    <section className="rounded-lg border border-border-subtle bg-bg-surface">
      <h2 className="text-base font-semibold text-text-primary">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={panelId}
          onClick={onToggle}
          className="flex min-h-(--size-control-lg) w-full items-center justify-between gap-2 rounded-lg px-4 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
        >
          <span>{title}</span>
          <span aria-hidden="true" className="text-text-secondary">
            {open ? '\u25BE' : '\u25B8'}
          </span>
        </button>
      </h2>
      <div
        id={panelId}
        role="region"
        aria-label={title}
        hidden={!open}
        className="space-y-4 border-t border-border-subtle p-4"
      >
        {children}
      </div>
    </section>
  );
}

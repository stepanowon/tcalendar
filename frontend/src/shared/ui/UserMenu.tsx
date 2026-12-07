'use client';

import Link from 'next/link';
import { useEffect, useId, useRef, useState, type FocusEvent, type KeyboardEvent } from 'react';
import { shellLabels } from './nav';

export type UserMenuProps = {
  memberName: string;
  /** 없으면 로그아웃 항목을 그리지 않는다 */
  onLogout?: () => void;
};

const itemClass =
  'flex h-(--size-control-md) w-full items-center rounded-md px-3 text-left text-sm font-medium text-text-primary hover:bg-bg-subtle active:bg-bg-muted';

/** 사용자 메뉴(와이어프레임 4.1절 ④, 데스크톱 상단 바). 항목: 회원 정보, 로그아웃. */
export function UserMenu({ memberName, onLogout }: UserMenuProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const panelId = useId();

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      if (e.target instanceof Node && !rootRef.current?.contains(e.target)) setOpen(false);
    };
    document.addEventListener('pointerdown', onPointerDown);
    return () => document.removeEventListener('pointerdown', onPointerDown);
  }, [open]);

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape' && open) {
      e.stopPropagation();
      setOpen(false);
      buttonRef.current?.focus();
    }
  };

  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (open && !rootRef.current?.contains(e.relatedTarget)) setOpen(false);
  };

  return (
    <div ref={rootRef} className="relative" onKeyDown={onKeyDown} onBlur={onBlur}>
      <button
        ref={buttonRef}
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        aria-label={`${shellLabels.userMenu}, ${memberName}`}
        onClick={() => setOpen((v) => !v)}
        className="inline-flex h-(--size-control-md) max-w-56 items-center gap-1 rounded-md px-2 text-sm font-medium text-text-primary hover:bg-bg-subtle active:bg-bg-muted"
      >
        <span className="truncate">{memberName}</span>
        <svg
          aria-hidden="true"
          viewBox="0 0 16 16"
          className="size-(--size-icon-sm) shrink-0"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M4 6l4 4 4-4" />
        </svg>
      </button>
      <div
        id={panelId}
        hidden={!open}
        className="absolute top-full right-0 z-30 mt-1 w-44 rounded-lg border border-border-default bg-bg-surface p-1 shadow-raised"
      >
        <Link href="/account" className={itemClass} onClick={() => setOpen(false)}>
          {shellLabels.profile}
        </Link>
        {onLogout ? (
          <button
            type="button"
            className={itemClass}
            onClick={() => {
              setOpen(false);
              onLogout();
            }}
          >
            {shellLabels.logout}
          </button>
        ) : null}
      </div>
    </div>
  );
}

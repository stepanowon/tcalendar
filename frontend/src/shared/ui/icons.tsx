import type { ReactNode } from 'react';

// 선 아이콘(획 1.5px, 둥근 끝, currentColor). 스타일 가이드 5.6절의 Lucide 가정(A-134)을 쓰지 않고
// 필요한 열 가지만 직접 그린 SVG로 두어 의존을 늘리지 않는다(Q-295 대체안).

export type IconName =
  'info' | 'success' | 'alert' | 'close' | 'lock' | 'circle' | 'play' | 'check' | 'spinner';

export type IconSize = 'xs' | 'sm' | 'md';

const sizeClass: Record<IconSize, string> = {
  xs: 'size-(--size-icon-xs)',
  sm: 'size-(--size-icon-sm)',
  md: 'size-(--size-icon-md)',
};

const shapes: Record<IconName, ReactNode> = {
  info: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v5M12 8h.01" />
    </>
  ),
  success: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M8 12.5l2.7 2.7L16 9.5" />
    </>
  ),
  alert: (
    <>
      <path d="M10.3 3.9L2.4 17.5a2 2 0 0 0 1.7 3h15.8a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" />
      <path d="M12 9v4M12 17h.01" />
    </>
  ),
  close: <path d="M6 6l12 12M18 6L6 18" />,
  lock: (
    <>
      <rect x="5" y="11" width="14" height="9" rx="2" />
      <path d="M8 11V8a4 4 0 0 1 8 0v3" />
    </>
  ),
  circle: <circle cx="12" cy="12" r="8" />,
  play: <path d="M8 5.5v13l10-6.5z" />,
  check: <path d="M5 12.5l4.5 4.5L19 7.5" />,
  spinner: <path d="M21 12a9 9 0 1 1-6.2-8.55" />,
};

/** 장식용 아이콘. 의미는 항상 곁의 글자가 전하므로 보조기기에서는 숨긴다. */
export function Icon({
  name,
  size = 'sm',
  className = '',
}: {
  name: IconName;
  size?: IconSize;
  className?: string;
}) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      data-icon={name}
      className={`shrink-0 ${sizeClass[size]} ${name === 'spinner' ? 'animate-spin motion-reduce:animate-none' : ''} ${className}`}
    >
      {shapes[name]}
    </svg>
  );
}

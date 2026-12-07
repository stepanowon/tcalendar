'use client';

import { useEffect, useId, useRef, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { messages } from '@/shared/messages';
import { Icon } from '../icons';

const FOCUSABLE =
  'a[href],button:not([disabled]),input:not([disabled]):not([type="hidden"]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])';

function focusables(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
    (el) => !el.hasAttribute('hidden') && el.getAttribute('aria-hidden') !== 'true',
  );
}

// 열린 순서. 맨 위 층만 포커스를 가두고 Esc를 받는다(대화상자 위에 확인 대화상자가 열리는 경우).
const stack: object[] = [];

// 배경 스크롤 잠금(스타일 가이드 6.8절). 여러 층이 겹쳐도 처음 값을 한 번만 저장·복원한다.
let lockCount = 0;
let savedOverflow = '';
function lockScroll() {
  if (lockCount === 0) {
    savedOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
  }
  lockCount += 1;
}
function unlockScroll() {
  lockCount -= 1;
  if (lockCount === 0) document.body.style.overflow = savedOverflow;
}

/** 배치. 스타일 가이드 6.8절: 데스크톱(lg, 1024px 이상)과 모바일·태블릿의 모양이 다르다. */
export type ModalLayout =
  /** 항상 가운데 */
  | 'center'
  /** lg 미만은 아래서 올라오는 시트, 이상은 가운데(확인 대화상자) */
  | 'sheet'
  /** lg 미만은 전체 화면 시트, 이상은 가운데(등록·수정) */
  | 'fullSheet'
  /** lg 미만은 전체 화면 시트, 이상은 오른쪽 패널(상세) */
  | 'panel';

const backdropClass: Record<ModalLayout, string> = {
  center: 'items-center justify-center p-4',
  sheet: 'items-end justify-center lg:items-center lg:p-4',
  fullSheet: 'items-stretch justify-center lg:items-center lg:p-4',
  panel: 'items-stretch justify-end',
};

const surfaceClass: Record<ModalLayout, string> = {
  center: 'max-h-full rounded-lg p-6',
  sheet:
    'max-h-[85dvh] rounded-t-lg p-4 pb-[calc(1rem+env(safe-area-inset-bottom))] lg:max-h-full lg:rounded-lg lg:p-6',
  fullSheet: 'h-dvh rounded-none p-4 lg:h-auto lg:max-h-full lg:rounded-lg lg:p-6',
  panel: 'h-dvh rounded-none p-4 lg:w-[26rem] lg:max-w-full lg:p-6',
};

const widthClass = { sm: 'max-w-[25rem]', md: 'max-w-[35rem]' } as const;
// Tailwind가 클래스 이름을 문자열 그대로 찾으므로 접두사를 이어 붙이지 않고 따로 적는다
const widthClassLg = { sm: 'lg:max-w-[25rem]', md: 'lg:max-w-[35rem]' } as const;

export type ModalLayerProps = {
  open: boolean;
  /** Esc, 바깥 영역 누르기, 닫기 `<x>`가 부른다. 취소와 같다(와이어프레임 4.5절) */
  onClose: () => void;
  /** 제목 줄(`aria-labelledby`가 가리킨다) */
  title: ReactNode;
  children: ReactNode;
  /** 아래줄(버튼 줄). 본문이 길어도 고정된다 */
  footer?: ReactNode;
  layout: ModalLayout;
  /** 가운데일 때의 너비: sm 400px, md 560px */
  size?: 'sm' | 'md';
  /** 처음 포커스를 받을 요소. 없으면 `data-autofocus`, 그것도 없으면 첫 포커스 가능 요소 */
  initialFocusRef?: RefObject<HTMLElement | null>;
  /** 바깥 영역 누르기로 닫을지(기본 true) */
  closeOnBackdrop?: boolean;
};

function ModalContent({
  onClose,
  title,
  children,
  footer,
  layout,
  size = 'sm',
  initialFocusRef,
  closeOnBackdrop = true,
}: Omit<ModalLayerProps, 'open'>) {
  const titleId = useId();
  const rootRef = useRef<HTMLDivElement>(null);
  const downOnBackdrop = useRef(false);
  const onCloseRef = useRef(onClose);
  useEffect(() => {
    onCloseRef.current = onClose;
  });

  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    // 연 요소: 포커스를 옮기기 전에 기억해 두었다가 닫을 때 돌려준다(NFR-31)
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const token = {};
    stack.push(token);
    lockScroll();

    const target =
      initialFocusRef?.current ??
      root.querySelector<HTMLElement>('[data-autofocus]') ??
      focusables(root)[0] ??
      root;
    target.focus();

    // 포커스가 밖으로 나가면 되돌린다(맨 위 층만)
    const onFocusIn = (e: FocusEvent) => {
      if (stack[stack.length - 1] !== token) return;
      if (e.target instanceof Node && !root.contains(e.target)) {
        (focusables(root)[0] ?? root).focus();
      }
    };
    document.addEventListener('focusin', onFocusIn);

    return () => {
      document.removeEventListener('focusin', onFocusIn);
      stack.splice(stack.indexOf(token), 1);
      unlockScroll();
      if (opener?.isConnected) opener.focus();
    };
  }, [initialFocusRef]);

  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    // React 이벤트는 포털의 부모로도 올라온다. 이 층 안에서 일어난 키만 처리한다
    if (!(e.target instanceof Node) || !e.currentTarget.contains(e.target)) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      onCloseRef.current();
      return;
    }
    if (e.key !== 'Tab') return;
    const items = focusables(e.currentTarget);
    if (items.length === 0) {
      e.preventDefault();
      e.currentTarget.focus();
      return;
    }
    const first = items[0]!;
    const last = items[items.length - 1]!;
    const active = document.activeElement;
    if (e.shiftKey && (active === first || active === e.currentTarget)) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && active === last) {
      e.preventDefault();
      first.focus();
    }
  };

  const widthLimit = layout === 'panel' ? '' : widthClassLg[size];

  return (
    <div
      data-modal-backdrop=""
      className={`fixed inset-0 z-50 flex bg-bg-scrim ${backdropClass[layout]}`}
      // 누르기와 떼기가 모두 바깥 영역일 때만 닫는다. 누를 때 닫으면 브라우저의 기본 포커스 이동이 복귀 포커스를 덮어쓴다
      onMouseDown={(e) => {
        downOnBackdrop.current = e.target === e.currentTarget;
      }}
      onClick={(e) => {
        if (closeOnBackdrop && downOnBackdrop.current && e.target === e.currentTarget) {
          onCloseRef.current();
        }
        downOnBackdrop.current = false;
      }}
    >
      <div
        ref={rootRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        onKeyDown={onKeyDown}
        className={`flex w-full flex-col bg-bg-surface text-text-primary shadow-overlay outline-none ${
          layout === 'center' ? widthClass[size] : widthLimit
        } ${surfaceClass[layout]}`}
      >
        <div className="mb-3 flex items-start justify-between gap-2">
          <h2 id={titleId} className="min-w-0 text-lg font-bold">
            {title}
          </h2>
          <button
            type="button"
            aria-label={messages.closeAction}
            onClick={() => onCloseRef.current()}
            className="-mt-1 -mr-1 inline-flex size-(--size-control-md) shrink-0 items-center justify-center rounded-md text-text-secondary hover:bg-bg-subtle active:bg-bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            <Icon name="close" />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
        {footer ? (
          <div className="mt-4 border-t border-border-subtle pt-3 lg:border-t-0 lg:pt-0">
            {footer}
          </div>
        ) : null}
      </div>
    </div>
  );
}

/** 모달 층의 공통 구현. `Dialog`·`Sheet`·`Panel`이 배치만 달리해 쓴다. 닫혀 있으면 아무것도 그리지 않는다. */
export function ModalLayer({ open, ...rest }: ModalLayerProps) {
  if (!open || typeof document === 'undefined') return null;
  return createPortal(<ModalContent {...rest} />, document.body);
}

'use client';

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { messages } from '@/shared/messages';
import { Icon } from '../icons';
import { uiLabels } from '../labels';
import { kindStyle } from './InlineMessage';

export type ToastKind = 'success' | 'error' | 'info';

/** 성공 토스트가 사라지기까지(와이어프레임 6.4절, Q-171). 오류는 닫을 때까지 남는다 */
export const SUCCESS_TOAST_MS = 5000;

type ToastItem = { id: number; kind: ToastKind; message: string };

export type ToastApi = {
  /** 토스트를 띄우고 id를 돌려준다 */
  show: (kind: ToastKind, message: string) => number;
  success: (message: string) => number;
  error: (message: string) => number;
  info: (message: string) => number;
  dismiss: (id: number) => void;
};

const ToastContext = createContext<{ api: ToastApi; items: ToastItem[] } | null>(null);

/**
 * 토스트 상태. `MemberShell`의 `toasts` 슬롯에는 `<ToastList />`를 넘긴다(슬롯 영역은 항상 있어 낭독기가 변화를 알린다).
 * 예: `<ToastProvider><MemberShell toasts={<ToastList />}>…</MemberShell></ToastProvider>`
 */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const nextId = useRef(1);

  const dismiss = useCallback((id: number) => {
    setItems((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const api = useMemo<ToastApi>(() => {
    const show = (kind: ToastKind, message: string) => {
      const id = nextId.current++;
      setItems((prev) => [...prev, { id, kind, message }]);
      return id;
    };
    return {
      show,
      success: (m) => show('success', m),
      error: (m) => show('error', m),
      info: (m) => show('info', m),
      dismiss,
    };
  }, [dismiss]);

  const value = useMemo(() => ({ api, items }), [api, items]);
  return <ToastContext.Provider value={value}>{children}</ToastContext.Provider>;
}

function useToastContext() {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error('ToastProvider 안에서만 쓸 수 있습니다.');
  return ctx;
}

/** 토스트를 띄우는 훅. 포커스를 가져가지 않는다. */
export function useToast(): ToastApi {
  return useToastContext().api;
}

function ToastView({ toast, onDismiss }: { toast: ToastItem; onDismiss: (id: number) => void }) {
  const [held, setHeld] = useState(false);
  const auto = toast.kind === 'success';

  // 마우스·포커스가 올라가 있으면 시간을 멈추고, 벗어나면 처음부터 다시 센다
  useEffect(() => {
    if (!auto || held) return;
    const timer = setTimeout(() => onDismiss(toast.id), SUCCESS_TOAST_MS);
    return () => clearTimeout(timer);
  }, [auto, held, onDismiss, toast.id]);

  const style = kindStyle[toast.kind];
  return (
    <div
      role={toast.kind === 'error' ? 'alert' : 'status'}
      data-kind={toast.kind}
      onMouseEnter={() => setHeld(true)}
      onMouseLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={() => setHeld(false)}
      className={`flex w-[min(22.5rem,calc(100%-2rem))] items-start gap-2 rounded-md border px-4 py-3 text-sm shadow-raised ${style.box}`}
    >
      <Icon name={style.icon} className="mt-0.5" />
      <p className="min-w-0 flex-1 text-text-primary">
        <span className="sr-only">{uiLabels.messageKind[toast.kind]}: </span>
        {toast.message}
      </p>
      <button
        type="button"
        aria-label={messages.closeAction}
        onClick={() => onDismiss(toast.id)}
        className="-my-1 -mr-2 inline-flex size-(--size-control-md) shrink-0 items-center justify-center rounded-md hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
      >
        <Icon name="close" />
      </button>
    </div>
  );
}

/** 쌓인 토스트. `MemberShell`의 `toasts` 슬롯에 넣는다. */
export function ToastList() {
  const { api, items } = useToastContext();
  return (
    <>
      {items.map((t) => (
        <ToastView key={t.id} toast={t} onDismiss={api.dismiss} />
      ))}
    </>
  );
}

import Link from 'next/link';
import { sharingLabels } from '../labels';

export type SharingTab = 'received' | 'sent' | 'shares';

const tabs: { id: SharingTab; href: string; label: string; short: string }[] = [
  {
    id: 'received',
    href: '/sharing/received',
    label: sharingLabels.tabReceived,
    short: sharingLabels.tabReceivedShort,
  },
  {
    id: 'sent',
    href: '/sharing/sent',
    label: sharingLabels.tabSent,
    short: sharingLabels.tabSentShort,
  },
  {
    id: 'shares',
    href: '/sharing/shares',
    label: sharingLabels.tabShares,
    short: sharingLabels.tabSharesShort,
  },
];

const base = 'inline-flex h-(--size-control-md) items-center rounded-md px-3 text-sm';
const currentClass = `${base} border-b-2 border-accent font-bold text-text-primary`;
const otherClass = `${base} font-medium text-text-secondary hover:bg-bg-subtle`;

/**
 * 공유 탭 머리(받은 요청 / 보낸 요청 / 공유 관계, 와이어프레임 5.12~5.15절).
 * 현재 탭은 `aria-current`와 굵은 글자·밑줄로 구분한다. 좁은 화면에서는 짧은 이름을 보이고 낭독기에는 전체 이름을 읽어 준다.
 */
export function SharingTabs({ current }: { current: SharingTab }) {
  return (
    <nav aria-label={sharingLabels.tabsLabel}>
      <ul className="flex gap-1 sm:gap-2">
        {tabs.map((t) => (
          <li key={t.id}>
            <Link
              href={t.href}
              aria-current={current === t.id ? 'page' : undefined}
              className={current === t.id ? currentClass : otherClass}
            >
              <span aria-hidden="true" className="sm:hidden">
                {t.short}
              </span>
              <span className="sr-only sm:not-sr-only">{t.label}</span>
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

import Link from 'next/link';
import { memberLabels } from '../labels';

const base = 'inline-flex h-(--size-control-md) items-center rounded-md px-3 text-sm';
const currentClass = `${base} border-b-2 border-accent font-bold text-text-primary`;
const otherClass = `${base} font-medium text-text-secondary hover:bg-bg-subtle`;

/** 계정 하위 탭(SCR-16 "회원 정보" / SCR-17 "계정 보안"). 현재 탭은 `aria-current`와 굵은 글자·밑줄로 구분한다 */
export function AccountTabs({ current }: { current: 'profile' | 'security' }) {
  return (
    <nav aria-label={memberLabels.tabsLabel}>
      <ul className="flex gap-2">
        <li>
          <Link
            href="/account"
            aria-current={current === 'profile' ? 'page' : undefined}
            className={current === 'profile' ? currentClass : otherClass}
          >
            {memberLabels.tabProfile}
          </Link>
        </li>
        <li>
          <Link
            href="/account/security"
            aria-current={current === 'security' ? 'page' : undefined}
            className={current === 'security' ? currentClass : otherClass}
          >
            {memberLabels.tabSecurity}
          </Link>
        </li>
      </ul>
    </nav>
  );
}

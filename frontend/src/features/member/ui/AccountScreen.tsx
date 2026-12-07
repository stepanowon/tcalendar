'use client';

import Link from 'next/link';
import { messages } from '@/shared/messages';
import { Button, ErrorState, Loading } from '@/shared/ui';
import { useLogout } from '../hooks/useLogout';
import { useMe, useTimeZones } from '../hooks/useMember';
import { memberLabels } from '../labels';
import { AccountTabs } from './AccountTabs';
import { ProfileForm } from './ProfileForm';

/** SCR-16 회원 정보와 로그아웃(와이어프레임 5.16절). 식별자는 읽기 전용 글자이고 수정 수단이 없다. */
export function AccountScreen() {
  const me = useMe();
  const timeZones = useTimeZones();
  const { logout, pending } = useLogout();
  const member = me.data;

  return (
    <div className="mx-auto w-full max-w-2xl space-y-6">
      <h1 className="text-xl font-semibold text-text-primary">{memberLabels.heading}</h1>

      <AccountTabs current="profile" />

      {me.isPending ? <Loading lines={4} /> : null}
      {me.isError ? (
        <ErrorState message={messages.profileLoadFailed} onRetry={() => void me.refetch()} />
      ) : null}

      {member ? (
        <>
          <dl className="space-y-4">
            <div>
              <dt className="text-sm font-medium text-text-primary">{memberLabels.loginId}</dt>
              <dd className="mt-1 flex flex-wrap items-center gap-2 text-body text-text-primary">
                <span className="break-all">{member.loginId}</span>
                <span className="text-xs text-text-muted">{memberLabels.loginIdLocked}</span>
              </dd>
            </div>
            <div>
              <dt className="text-sm font-medium text-text-primary">
                {memberLabels.email}{' '}
                <span className="text-xs font-normal text-text-muted">
                  {memberLabels.emailPrivate}
                </span>
              </dt>
              <dd className="mt-1 flex flex-wrap items-center gap-2 text-body text-text-primary">
                <span className="break-all">{member.email}</span>
                <Link
                  href="/account/security"
                  className="inline-flex h-(--size-control-md) items-center rounded-md border border-border-input bg-bg-surface px-3 text-control font-medium text-text-primary hover:bg-bg-subtle"
                >
                  {memberLabels.changeEmail}
                </Link>
              </dd>
            </div>
          </dl>
          <ProfileForm member={member} timeZones={timeZones.data ?? []} />
        </>
      ) : null}

      <div className="flex justify-end border-t border-border-subtle pt-4">
        <Button
          onClick={() => void logout()}
          pending={pending}
          pendingLabel={memberLabels.loggingOut}
        >
          {memberLabels.logout}
        </Button>
      </div>
    </div>
  );
}

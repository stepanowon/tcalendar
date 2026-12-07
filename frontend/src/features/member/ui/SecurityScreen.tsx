'use client';

import { useState } from 'react';
import { memberLabels, securityLabels } from '../labels';
import { AccountTabs } from './AccountTabs';
import { EmailSection } from './EmailSection';
import { PasswordSection } from './PasswordSection';
import { SecuritySection } from './SecuritySection';
import { WithdrawalSection } from './WithdrawalSection';

type SectionKey = 'password' | 'email' | 'withdrawal';

/** SCR-17 계정 보안(와이어프레임 5.17절). 한 번에 한 섹션만 펼치고 처음에는 비밀번호 변경이 펼쳐져 있다 */
export function SecurityScreen() {
  const [open, setOpen] = useState<SectionKey | null>('password');
  const toggle = (key: SectionKey) => setOpen((cur) => (cur === key ? null : key));

  return (
    <div className="mx-auto w-full max-w-2xl space-y-6">
      <h1 className="text-xl font-semibold text-text-primary">{memberLabels.heading}</h1>
      <AccountTabs current="security" />
      <div className="space-y-3">
        <SecuritySection
          title={securityLabels.passwordSection}
          open={open === 'password'}
          onToggle={() => toggle('password')}
        >
          <PasswordSection open={open === 'password'} />
        </SecuritySection>
        <SecuritySection
          title={securityLabels.emailSection}
          open={open === 'email'}
          onToggle={() => toggle('email')}
        >
          <EmailSection open={open === 'email'} />
        </SecuritySection>
        <SecuritySection
          title={securityLabels.withdrawalSection}
          open={open === 'withdrawal'}
          onToggle={() => toggle('withdrawal')}
        >
          <WithdrawalSection />
        </SecuritySection>
      </div>
    </div>
  );
}

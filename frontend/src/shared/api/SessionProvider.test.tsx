import { act, render, screen } from '@testing-library/react';
import { useQuery } from '@tanstack/react-query';
import { afterEach, describe, expect, it } from 'vitest';
import { AppProviders } from './Providers';
import { clearSession, setSession, type Session } from './session';
import { useSession } from './SessionProvider';

const member = { id: 'm1', loginId: 'doyun_h' } as unknown as Session['member'];

function Probe() {
  const session = useSession();
  return <p>{session ? `in:${session.accessToken}` : 'out'}</p>;
}

function RetryProbe() {
  const q = useQuery({ queryKey: ['x'], queryFn: () => Promise.reject(new Error('x')) });
  return <p>{q.isError ? 'error' : 'pending'}</p>;
}

afterEach(() => clearSession());

describe('세션 Context', () => {
  it('NFR-24 6.3절 세션이 없으면 null, 세션이 바뀌면 구독자가 다시 그려진다', () => {
    render(
      <AppProviders>
        <Probe />
      </AppProviders>,
    );
    expect(screen.getByText('out')).toBeInTheDocument();
    act(() => setSession({ accessToken: 't1', member }));
    expect(screen.getByText('in:t1')).toBeInTheDocument();
    act(() => clearSession());
    expect(screen.getByText('out')).toBeInTheDocument();
  });

  it('Q-230 쿼리는 자동 재시도하지 않는다', async () => {
    render(
      <AppProviders>
        <RetryProbe />
      </AppProviders>,
    );
    expect(await screen.findByText('error', undefined, { timeout: 500 })).toBeInTheDocument();
  });
});

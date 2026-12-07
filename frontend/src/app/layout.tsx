import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import { AppProviders } from '@/shared/api';
import './globals.css';

export const metadata: Metadata = {
  title: 'TCalendar',
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="ko">
      <body>
        <AppProviders>{children}</AppProviders>
      </body>
    </html>
  );
}

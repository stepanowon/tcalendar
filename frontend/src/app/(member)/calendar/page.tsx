import { Suspense } from 'react';
import { CalendarScreen } from '@/features/calendar';
import { Loading } from '@/shared/ui';

// 뷰·날짜·필터를 `useSearchParams`로 읽으므로 정적 내보내기에서는 Suspense 경계가 필요하다
export default function Page() {
  return (
    <Suspense fallback={<Loading />}>
      <CalendarScreen />
    </Suspense>
  );
}

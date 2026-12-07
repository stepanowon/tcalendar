import { Suspense } from 'react';
import { ScheduleList } from '@/features/schedule';
import { Loading } from '@/shared/ui';

/** SCR-08 일정 목록. 검색 파라미터(필터·정렬)를 읽으므로 Suspense 경계 안에 둔다 */
export default function Page() {
  return (
    <Suspense fallback={<Loading />}>
      <ScheduleList />
    </Suspense>
  );
}

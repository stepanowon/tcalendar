import { RootRedirect } from '@/features/auth';

/** 루트(`/`): 로그인 상태면 캘린더, 아니면 로그인 화면으로 보낸다. */
export default function Page() {
  return <RootRedirect />;
}

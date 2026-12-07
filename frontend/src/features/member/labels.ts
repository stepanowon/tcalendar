// SCR-16 화면 문구(와이어프레임 5.16절, 4.1절 ⑥). 오류 코드 → 문구는 shared/messages가 맡는다.

export const memberLabels = {
  heading: '계정',
  tabsLabel: '계정 하위 탭',
  tabProfile: '회원 정보',
  tabSecurity: '계정 보안',
  loginId: '로그인 식별자',
  loginIdLocked: '변경할 수 없습니다',
  email: '이메일',
  emailPrivate: '(나에게만 보임)',
  changeEmail: '이메일 변경',
  displayName: '표시 이름',
  displayNameLength: '표시 이름은 1~30자로 입력해 주세요.',
  timeZone: '시간대',
  useDeviceTimeZone: '이 기기 시간대 선택',
  timeZoneNotice:
    '시간대를 바꾸면 일정의 절대 시각은 그대로이고 새 시간대 기준으로 다시 표시됩니다. 종일 일정의 날짜는 바뀌지 않습니다. 시각이 있는 반복 일정은 이후 회차를 새 시간대 기준으로 다시 계산하므로 회차의 요일과 시각이 달라질 수 있습니다. 이때 기존 완료 표시가 새 회차와 맞지 않으면 진행 상태에 반영되지 않을 수 있습니다.',
  save: '저장',
  saving: '저장 중',
  saved: '회원 정보를 저장했습니다.',
  nothingChanged: '변경한 내용이 없습니다.',
  logout: '로그아웃',
  loggingOut: '로그아웃 중',
  bannerLink: '회원 정보',
} as const;

// SCR-17 화면 문구(와이어프레임 5.17절, 6.1절 회원 탈퇴 확인). 고정 문구는 shared/messages가 맡는다.
export const securityLabels = {
  passwordSection: '비밀번호 변경',
  currentPassword: '현재 비밀번호',
  newPassword: '새 비밀번호',
  newPasswordHint: '8~64자, 영문자와 숫자 각 1자 이상',
  passwordImpact: '변경하면 다른 기기의 로그인은 모두 끝납니다. 이 기기는 유지됩니다.',
  changePassword: '비밀번호 변경',
  changingPassword: '변경 중',
  passwordChanged: '비밀번호를 변경했습니다.',
  emailSection: '이메일 변경',
  newEmail: '새 이메일 주소',
  sendVerification: '인증 메일 보내기',
  sendingVerification: '보내는 중',
  withdrawalSection: '회원 탈퇴',
  withdrawalImpactIntro: '탈퇴하면 다음과 같이 됩니다.',
  withdrawalImpacts: [
    '일정과 카테고리가 삭제됩니다.',
    '공유 관계가 모두 철회됩니다.',
    '대기 요청이 모두 취소됩니다.',
    '보낸 요청의 메시지가 지워집니다.',
    '이 로그인 식별자는 다시 쓸 수 없습니다.',
    '되돌릴 수 없습니다.',
  ],
  withdrawalStart: '회원 탈퇴',
  withdrawalDialogTitle: '회원 탈퇴',
  withdrawalPassword: '비밀번호 확인',
  withdrawalConfirm: '탈퇴하기',
  withdrawing: '탈퇴 중',
  emailInvalid: '이메일 형식을 확인해 주세요.',
  emailTooLong: '이메일은 254자 이하로 입력해 주세요.',
  passwordInvalid: '비밀번호는 8~64자, 영문자와 숫자를 각각 1자 이상 입력해 주세요.',
} as const;

/** 시간대 불일치 안내 띠 문구(4.1절 ⑥) */
export function timeZoneMismatchMessage(browserTimeZone: string): string {
  return `이 브라우저의 시간대(${browserTimeZone})가 회원 시간대와 다릅니다.`;
}

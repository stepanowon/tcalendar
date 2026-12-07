// 고정 문구(와이어프레임 6.5~6.8절, Q-158). 계정 존재·상태를 드러내지 않도록 사유와 무관하게 같은 문구를 쓴다(BR-52, BR-54, NFR-29).
// 문구 원본은 와이어프레임이다. 여기서 문구를 바꾸면 문서와 함께 바꾼다.

export const messages = {
  // --- 6.7절 고정 문구 ---
  loginFailed: '로그인 식별자 또는 비밀번호가 올바르지 않습니다.',
  loginLocked: '로그인 시도가 너무 많습니다. 15분 뒤에 다시 시도하거나 비밀번호를 재설정해 주세요.',
  emailVerificationRequired: '이메일 인증이 필요합니다.',
  verificationMailSent: '인증 메일을 보냈습니다.',
  loginIdUnavailable: '사용할 수 없는 로그인 식별자입니다.',
  passwordResetRequested:
    '입력하신 정보와 일치하는 계정이 있으면 재설정 링크를 이메일로 보냈습니다. 링크는 30분 동안 유효합니다.',
  emailChangeRequested:
    '인증 메일을 보냈습니다. 새 주소로 간 링크를 24시간 안에 열면 이메일이 바뀌고, 그 전까지는 현재 이메일이 쓰입니다.',
  verificationMailResent: '인증 메일을 다시 보냈습니다. 이전 링크는 쓸 수 없습니다.',
  emailRequestLimited: '잠시 뒤 다시 시도해 주세요.',
  rateLimited: '잠시 뒤 다시 시도해 주세요.',
  withdrawnSender: '탈퇴한 회원',
  deletedMessage: '(삭제된 메시지)',
  linkInvalid: '유효하지 않은 링크입니다.',
  shareTargetNotFound: '찾을 수 없습니다. 로그인 식별자를 정확히 입력해 주세요.',
  scheduleNotFound: '일정을 찾을 수 없습니다.',

  // --- 로그인 결과 안내 띠(SCR-01 ⑧) ---
  signupVerified: '이메일 인증이 완료되었습니다. 로그인해 주세요.',
  passwordResetDone: '비밀번호가 변경되었습니다. 새 비밀번호로 로그인해 주세요.',
  withdrawalDone: '탈퇴가 완료되었습니다.',
  loginRequired: '로그인이 필요합니다.',

  // --- 일반 오류(코드 매핑에 없는 경우와 네트워크 실패). 문구는 문서에 없어 [결정] 후보다 ---
  genericError: '요청을 처리하지 못했습니다. 잠시 뒤 다시 시도해 주세요.',
  networkError: '네트워크 연결을 확인한 뒤 잠시 뒤 다시 시도해 주세요.',
  signupNetworkError: '가입하지 못했습니다. 잠시 뒤 다시 시도해 주세요.',
  passwordResetNetworkError: '요청하지 못했습니다. 잠시 뒤 다시 시도해 주세요.',
  profileLoadFailed: '회원 정보를 불러오지 못했습니다.',

  // --- 6.8절 상태 ---
  loading: '불러오는 중',
  retry: '다시 시도',
  closeAction: '닫기',
  readOnly: '읽기 전용',
  filterEmpty: '조건에 맞는 일정이 없습니다.',
  filterReset: '필터 초기화',
  periodEmpty: '이 기간에 일정이 없습니다.',
  scheduleListEmpty: '등록된 일정이 없습니다.',
  receivedRequestsEmpty:
    '기다리는 받은 요청이 없습니다. 새 요청은 이 화면과 탐색의 공유 배지로 알려 드립니다. 앱 밖 알림(푸시, 이메일)은 보내지 않습니다.',
  sentRequestsEmpty: '보낸 요청이 없습니다.',
  sharesEmpty: '공유 관계가 없습니다.',
  sharingOutEmpty: '공유 중인 관계가 없습니다.',
  sharingInEmpty: '공유받는 관계가 없습니다.',
  revokedEmpty: '철회된 관계가 없습니다.',

  // --- 6.5절 입력 검증 오류 ---
  validationSummary: '입력 내용을 확인해 주세요',
  loginIdRequired: '로그인 식별자를 입력해 주세요.',
  required: '입력해 주세요.',
  titleRequired: '제목을 입력해 주세요.',
  categoryNameRequired: '이름을 입력해 주세요.',
  shareMessageRequired: '요청 메시지를 입력해 주세요.',
  endBeforeStart: '종료가 시작보다 앞설 수 없습니다.',
  recurringEditNotice: '반복 일정은 전체 단위로만 수정합니다. 특정 회차만 바꿀 수 없습니다.',

  // --- 공유 관련 오류(7.1절 화면 처리 문구) ---
  selfShareRequest: '자기 자신에게는 요청할 수 없습니다.',
  shareRequestAlreadyPending:
    '이 사용자에게 보낸 요청이 아직 응답을 기다리고 있습니다. 응답이 오거나 만료된 뒤 다시 요청할 수 있습니다.',
  shareRequestNotPending: '이미 처리된 요청입니다.',
  shareRequestExpired: '만료된 요청입니다.',
  shareCategoryUnavailable: '선택한 카테고리가 삭제되었습니다. 다시 선택해 주세요.',
  shareAlreadyRevoked: '이미 철회된 공유입니다.',
  alreadyVerified: '이미 인증된 계정입니다. 로그인해 주세요.',

  // --- 일정 드래그(6.6절) ---
  dragNotAllowed: '여기에는 놓을 수 없습니다',
  dragMoveFailedSuffix: '일정 수정에서 날짜를 바꿀 수 있습니다.',
} as const;

export type MessageKey = keyof typeof messages;

/** 현재 비밀번호 재확인 잠금 문구(6.7절, Q-180). minutes는 올림한 남은 분. */
export function currentPasswordLockedMessage(minutes: number): string {
  return `현재 비밀번호를 5번 틀려 잠시 막았습니다. 지금은 올바른 비밀번호도 받지 않습니다. ${minutes}분 뒤에 다시 시도해 주세요. 로그인 상태는 그대로 유지됩니다. 비밀번호를 잊으셨다면 로그아웃한 뒤 로그인 화면에서 재설정할 수 있으며, 재설정하면 이 제한도 풀립니다.`;
}

/** 드래그 이동 성공 토스트(6.6절). period 예: "2027-03-09 10:00 ~ 11:00" */
export function movedMessage(period: string): string {
  return `일정을 옮겼습니다. ${period}`;
}

/** 드래그 이동 실패 토스트(6.6절) */
export function moveFailedMessage(reason: string): string {
  return `옮기지 못했습니다. (${reason}) ${messages.dragMoveFailedSuffix}`;
}

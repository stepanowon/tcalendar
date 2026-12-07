package postgres

import "tcalendar/backend/internal/member/domain"

// 업무 의미가 있는 제약 이름(데이터 모델 4.4절, 00001_member.sql).
const (
	constraintLoginID    = "uq_members_login_id"
	constraintActiveMail = "uq_members_active_email_key"
)

// ConstraintErrors는 회원 컨텍스트의 제약 이름 → 도메인 오류 표다(CODE-06, Q-239).
// 조립 루트가 platform/db의 ErrorMapper에 등록한다.
//
// 업무 규칙이 직접 막는 경쟁만 넣는다. CHECK 제약과 그 밖의 유일·외래 키 제약(uq_member_links_current,
// uq_refresh_tokens_current, fk_* 등)은 호출 코드나 마이그레이션의 결함이라 넣지 않는다.
// 표에 없는 제약 위반은 db.ErrUnmappedConstraint로 올라가 500이 된다.
func ConstraintErrors() map[string]error {
	return map[string]error{
		// 같은 로그인 식별자의 동시 가입 중 하나만 성공한다. 진 쪽은 사전 조회로 못 거르므로 제약이 최후 방어선이다(BR-02, NFR-14).
		constraintLoginID: domain.ErrLoginIDUnavailable,
		// 같은 이메일을 가진 두 인증 대기 가입이 동시에 인증하거나(활성화), 두 회원이 같은 새 주소로 동시에 변경 인증하면
		// 늦은 쪽의 UPDATE가 이 부분 유일 인덱스에 걸린다. 요청 시점의 중복은 BR-54로 처리돼 제약에 닿지 않으므로
		// 여기 닿는 경우는 "인증 실패"뿐이다. 존재 비노출을 위해 만료·사용된 링크와 같은 LINK_INVALID로 응답한다(BR-08, Q-99, 데이터 모델 4.4절).
		constraintActiveMail: domain.ErrLinkInvalid,
	}
}

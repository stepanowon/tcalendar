-- 회원 컨텍스트 쿼리(DB-05). 소유 테이블 7개만 참조한다(DEP-04, 데이터 모델 2.1절):
-- members, member_links, mail_send_records, login_failures, auth_sessions, refresh_tokens, password_recheck_failures.
-- 업무 시각은 모두 애플리케이션 시계 값 sqlc.arg(now)로 받는다. DB 시계 함수를 쓰지 않는다(Q-185).
-- 기간은 시간 단위 interval 상수로 쓴다(일 단위는 세션 시간대 DST의 영향을 받음, Q-185).
-- 상태 전이는 기대 상태를 WHERE에 둔 조건부 갱신이며 바뀐 행 0건은 "이미 처리됨"이다(데이터 모델 6.2절, AC-60).

-- ---------------------------------------------------------------------
-- members: 삽입·조회·잠금
-- ---------------------------------------------------------------------

-- name: CreateMember :one
-- UC-01, BR-01, BR-02, Q-93: 인증 대기 가입 삽입. 같은 식별자 동시 가입은 uq_members_login_id로 1건만 성공(데이터 모델 9.2절).
INSERT INTO members (
    id, login_id, status, email, display_name, password_hash, time_zone, registered_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(login_id), 'PENDING_VERIFICATION', sqlc.arg(email)::text, sqlc.arg(display_name)::text,
    sqlc.arg(password_hash)::text, sqlc.arg(time_zone)::text, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: GetMemberByID :one
-- 아키텍처 7.1절, 데이터 모델 7.2절: 매 요청 회원 상태 확인(탈퇴 회원 거부)과 단건 조회.
SELECT * FROM members
WHERE id = sqlc.arg(id);

-- name: GetMemberByLoginID :one
-- UC-01, UC-02(로그인), UC-24, BR-02: 로그인 식별자로 조회. 기한 지난 인증 대기 판정은 애플리케이션(BR-50, 데이터 모델 6.3절).
SELECT * FROM members
WHERE login_id = sqlc.arg(login_id);

-- name: FindActiveMemberByEmailKey :one
-- BR-08, BR-54, Q-104, Q-181: 활성 회원의 이메일 키 조회. 키 계산은 members.email_key 생성식과 같다.
SELECT * FROM members
WHERE email_key = translate(sqlc.arg(email)::text, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')
  AND status = 'ACTIVE';

-- name: LockActiveMemberByEmailKeyForUpdate :one
-- 데이터 모델 7.4절·9.2절(가입·이메일 변경 요청의 받는 계정, 재설정 요청 대상): 활성 회원을 이메일 키로 찾아 FOR UPDATE.
SELECT * FROM members
WHERE email_key = translate(sqlc.arg(email)::text, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')
  AND status = 'ACTIVE'
FOR UPDATE;

-- name: LockMemberForUpdate :one
-- 데이터 모델 7.4절·9.1절·9.2절(탈퇴, 다시 보내기, 이메일 변경 요청, 재설정 요청, 시간대 변경), Q-186: 자기 회원 행 FOR UPDATE.
SELECT * FROM members
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: LockMemberForShare :one
-- 데이터 모델 9.1절(상대 회원 ACTIVE 확인), BR-07, BR-30: 다른 컨텍스트 쓰기 전 회원 행 FOR SHARE.
SELECT * FROM members
WHERE id = sqlc.arg(id)
FOR SHARE;

-- ---------------------------------------------------------------------
-- members: 상태 전이·갱신
-- ---------------------------------------------------------------------

-- name: DeleteExpiredPendingMemberByLoginID :execrows
-- UC-01, BR-50, 데이터 모델 9.2절(가입): 같은 식별자의 기한(168시간) 지난 인증 대기 가입 삭제. 링크·발송 기록은 CASCADE.
DELETE FROM members
WHERE login_id = sqlc.arg(login_id)
  AND status = 'PENDING_VERIFICATION'
  AND registered_at <= sqlc.arg(now)::timestamptz - interval '168 hours';

-- name: ActivateMember :execrows
-- UC-21, BR-09, BR-50, AC-69, 데이터 모델 6.2절: 인증 대기 → ACTIVE 조건부 갱신. 활성 이메일 중복은 uq_members_active_email_key 위반(BR-08).
UPDATE members
SET status = 'ACTIVE',
    activated_at = sqlc.arg(now)::timestamptz,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'PENDING_VERIFICATION'
  AND registered_at > sqlc.arg(now)::timestamptz - interval '168 hours';

-- name: UpdateMemberEmail :execrows
-- UC-23, BR-51, 데이터 모델 9.2절(이메일 변경 인증): 활성 회원 이메일 변경. 중복은 uq_members_active_email_key 위반(BR-08).
UPDATE members
SET email = sqlc.arg(email)::text,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- name: UpdateMemberPasswordHash :execrows
-- UC-24, NFR-21, ADR-11, 데이터 모델 7.1절: 비밀번호 변경·재설정 완료·로그인 시 재해시.
UPDATE members
SET password_hash = sqlc.arg(password_hash)::text,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- name: UpdateMemberDisplayName :execrows
-- BR-03, Q-85: 활성 회원 표시 이름 변경.
UPDATE members
SET display_name = sqlc.arg(display_name)::text,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- name: UpdateMemberTimeZone :execrows
-- UC-03, BR-04, Q-83, 데이터 모델 9.2절(시간대 변경): 활성 회원 시간대 변경. 호출 전 LockMemberForUpdate.
UPDATE members
SET time_zone = sqlc.arg(time_zone)::text,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- name: WithdrawMember :execrows
-- UC-04, BR-07, Q-183, 데이터 모델 6.2절·6.4절: ACTIVE → WITHDRAWN 조건부 갱신과 개인 정보 NULL 처리. 탈퇴 순서의 마지막 단계(Q-188).
UPDATE members
SET status = 'WITHDRAWN',
    email = NULL,
    display_name = NULL,
    password_hash = NULL,
    time_zone = NULL,
    registered_at = NULL,
    activated_at = NULL,
    withdrawn_at = sqlc.arg(now)::timestamptz,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- ---------------------------------------------------------------------
-- member_links: 인증·재설정 링크
-- ---------------------------------------------------------------------

-- name: CreateMemberLink :one
-- BR-09, BR-51, BR-53, ADR-07, 데이터 모델 7.3절: 값 없는 링크 레코드 생성. 만료는 ck_member_links_lifetime과 같은 식(재설정 30분, 그 밖 24시간).
INSERT INTO member_links (
    id, member_id, purpose, target_email, issued_at, expires_at
) VALUES (
    sqlc.arg(id), sqlc.arg(member_id), sqlc.arg(purpose)::text, sqlc.narg(target_email),
    sqlc.arg(now)::timestamptz,
    sqlc.arg(now)::timestamptz + CASE sqlc.arg(purpose)::text
                                     WHEN 'PASSWORD_RESET' THEN interval '30 minutes'
                                     ELSE interval '24 hours'
                                 END
)
RETURNING *;

-- name: SupersedeCurrentMemberLink :execrows
-- Q-101, Q-108, Q-109, 데이터 모델 7.3절: 같은 회원·용도의 살아 있는 링크를 새 요청으로 무효화.
UPDATE member_links
SET superseded_at = sqlc.arg(now)::timestamptz
WHERE member_id = sqlc.arg(member_id)
  AND purpose = sqlc.arg(purpose)
  AND used_at IS NULL
  AND superseded_at IS NULL;

-- name: RecordMemberLinkTokenHash :one
-- NFR-28, Q-131, ADR-07, 데이터 모델 7.3절: 워커가 발송 직전에 살아 있고 만료 전인 레코드에만 해시를 기록(재시도마다 덮어씀). 0행이면 발송하지 않는다.
UPDATE member_links
SET token_hash = sqlc.arg(token_hash)
WHERE id = sqlc.arg(id)
  AND used_at IS NULL
  AND superseded_at IS NULL
  AND expires_at > sqlc.arg(now)::timestamptz
RETURNING *;

-- name: GetValidMemberLinkByTokenHash :one
-- Q-90, Q-222, 데이터 모델 3.2절: 링크 유효 판정(사용하지 않고 확인만, 예 재설정 화면 진입).
SELECT * FROM member_links
WHERE token_hash = sqlc.arg(token_hash)
  AND purpose = sqlc.arg(purpose)
  AND used_at IS NULL
  AND superseded_at IS NULL
  AND expires_at > sqlc.arg(now)::timestamptz;

-- name: UseMemberLink :one
-- BR-09, BR-53, Q-107, AC-04, AC-05, 데이터 모델 7.3절: 1회용 링크 사용 조건부 갱신. 0행(pgx.ErrNoRows)이면 무효·만료·사용됨.
UPDATE member_links
SET used_at = sqlc.arg(now)::timestamptz
WHERE token_hash = sqlc.arg(token_hash)
  AND purpose = sqlc.arg(purpose)
  AND used_at IS NULL
  AND superseded_at IS NULL
  AND expires_at > sqlc.arg(now)::timestamptz
RETURNING *;

-- name: ListMemberLinkIDsByMember :many
-- UC-04, 데이터 모델 6.4절: 탈퇴 때 그 회원의 대기 메일 작업(args.record_id가 링크 레코드 ID)을 찾기 위한 링크 레코드 ID 목록. 링크 삭제 전에 읽는다.
SELECT id FROM member_links
WHERE member_id = sqlc.arg(member_id)
ORDER BY id;

-- name: DeleteMemberLinksByMember :execrows
-- UC-04, NFR-25, NFR-27, 데이터 모델 6.4절: 탈퇴 시 그 회원의 링크 삭제.
DELETE FROM member_links
WHERE member_id = sqlc.arg(member_id);

-- name: DeleteExpiredMemberLinks :execrows
-- ADR-04, 데이터 모델 7.7절: 매일 만료 링크 정리.
DELETE FROM member_links
WHERE expires_at < sqlc.arg(now)::timestamptz;

-- ---------------------------------------------------------------------
-- mail_send_records: 메일 요청 제한(최근 60분)
-- ---------------------------------------------------------------------

-- name: CountRecentMailSendRecords :one
-- Q-106, Q-110, Q-133, AC-76, 데이터 모델 7.4절: 기준 계정·종류별 최근 60분 기록 수. 호출 전 기준 회원 행 FOR UPDATE.
SELECT count(*) FROM mail_send_records
WHERE member_id = sqlc.arg(member_id)
  AND kind = sqlc.arg(kind)
  AND recorded_at > sqlc.arg(now)::timestamptz - interval '60 minutes';

-- name: GetOldestRecentMailSendRecord :one
-- Q-110, API 설계 2.9절: 최근 60분 창 안 가장 오래된 기록 시각. 429 Retry-After(창을 벗어나는 시각까지 남은 시간) 계산용. 없으면 행 없음.
SELECT recorded_at FROM mail_send_records
WHERE member_id = sqlc.arg(member_id)
  AND kind = sqlc.arg(kind)
  AND recorded_at > sqlc.arg(now)::timestamptz - interval '60 minutes'
ORDER BY recorded_at ASC
LIMIT 1;

-- name: CreateMailSendRecord :exec
-- Q-133, Q-184, NFR-29, 데이터 모델 7.4절: 발송 작업 등록과 같은 트랜잭션에서 기록 삽입.
INSERT INTO mail_send_records (member_id, kind, recorded_at)
VALUES (sqlc.arg(member_id), sqlc.arg(kind), sqlc.arg(now)::timestamptz);

-- name: DeleteMailSendRecordsByMember :execrows
-- UC-04, NFR-27, 데이터 모델 6.4절: 탈퇴 시 그 회원의 발송 기록 삭제.
DELETE FROM mail_send_records
WHERE member_id = sqlc.arg(member_id);

-- name: DeleteOldMailSendRecords :execrows
-- 데이터 모델 7.7절: 매일 60분 지난 발송 기록 정리.
DELETE FROM mail_send_records
WHERE recorded_at < sqlc.arg(now)::timestamptz - interval '60 minutes';

-- ---------------------------------------------------------------------
-- login_failures: 로그인 실패 잠금
-- ---------------------------------------------------------------------

-- name: GetLoginFailure :one
-- NFR-22, Q-81, 데이터 모델 7.5절: 잠금 판정용 조회(failure_count >= 5 AND $now < last_failed_at + 15분은 애플리케이션 판정).
SELECT * FROM login_failures
WHERE login_id = sqlc.arg(login_id);

-- name: UpsertLoginFailure :one
-- NFR-22, Q-81, Q-190, 데이터 모델 7.5절: 실패 1회를 한 문장으로 원자적으로 센다. 15분 지난 뒤의 실패는 1부터.
INSERT INTO login_failures (login_id, failure_count, last_failed_at)
VALUES (sqlc.arg(login_id), 1, sqlc.arg(now)::timestamptz)
ON CONFLICT (login_id) DO UPDATE
SET failure_count = CASE
        WHEN login_failures.last_failed_at <= sqlc.arg(now)::timestamptz - interval '15 minutes' THEN 1
        ELSE login_failures.failure_count + 1
    END,
    last_failed_at = sqlc.arg(now)::timestamptz
RETURNING *;

-- name: DeleteLoginFailure :execrows
-- Q-81, Q-97, 데이터 모델 6.4절·7.5절: 로그인 성공, 비밀번호 재설정 완료, 탈퇴 때 그 식별자의 실패 행 삭제.
DELETE FROM login_failures
WHERE login_id = sqlc.arg(login_id);

-- name: DeleteStaleLoginFailures :execrows
-- 데이터 모델 7.7절: 매일 마지막 실패 후 15분 지난 행 정리.
DELETE FROM login_failures
WHERE last_failed_at < sqlc.arg(now)::timestamptz - interval '15 minutes';

-- ---------------------------------------------------------------------
-- password_recheck_failures: 현재 비밀번호 재확인 실패 잠금
-- ---------------------------------------------------------------------

-- name: GetPasswordRecheckFailure :one
-- Q-192, Q-223, 데이터 모델 7.8절: 잠금 판정용 조회. 행이 없으면 실패 수 0.
SELECT * FROM password_recheck_failures
WHERE member_id = sqlc.arg(member_id);

-- name: UpsertPasswordRecheckFailure :one
-- Q-192, Q-223, 데이터 모델 7.8절: 재확인 실패 1회를 한 문장으로 센다. 15분 지난 뒤의 실패는 1부터.
INSERT INTO password_recheck_failures (member_id, failure_count, last_failed_at)
VALUES (sqlc.arg(member_id), 1, sqlc.arg(now)::timestamptz)
ON CONFLICT (member_id) DO UPDATE
SET failure_count = CASE
        WHEN password_recheck_failures.last_failed_at <= sqlc.arg(now)::timestamptz - interval '15 minutes' THEN 1
        ELSE password_recheck_failures.failure_count + 1
    END,
    last_failed_at = sqlc.arg(now)::timestamptz
RETURNING *;

-- name: DeletePasswordRecheckFailure :execrows
-- Q-192, Q-223, 데이터 모델 7.8절: 올바른 비밀번호, 재설정 완료, 탈퇴 때 행 삭제.
DELETE FROM password_recheck_failures
WHERE member_id = sqlc.arg(member_id);

-- name: DeleteStalePasswordRecheckFailures :execrows
-- Q-192, 데이터 모델 7.7절: 매일 마지막 실패 후 15분 지난 행 정리.
DELETE FROM password_recheck_failures
WHERE last_failed_at < sqlc.arg(now)::timestamptz - interval '15 minutes';

-- ---------------------------------------------------------------------
-- auth_sessions, refresh_tokens: 세션과 Refresh Token 회전
-- ---------------------------------------------------------------------

-- name: CreateAuthSession :one
-- ADR-10, Q-184, 데이터 모델 7.2절: 로그인 1회 = 세션 1개.
INSERT INTO auth_sessions (id, member_id, created_at)
VALUES (sqlc.arg(id), sqlc.arg(member_id), sqlc.arg(now)::timestamptz)
RETURNING *;

-- name: CreateRefreshToken :one
-- NFR-23, Q-78, 데이터 모델 7.2절: 현재 토큰 행 삽입(해시만). 만료는 ck_refresh_tokens_lifetime과 같은 식(336시간).
INSERT INTO refresh_tokens (session_id, token_hash, issued_at, expires_at)
VALUES (
    sqlc.arg(session_id), sqlc.arg(token_hash), sqlc.arg(now)::timestamptz,
    sqlc.arg(now)::timestamptz + interval '336 hours'
)
RETURNING *;

-- name: LockRefreshTokenByHashForUpdate :one
-- NFR-23, Q-78, 데이터 모델 7.2절: 갱신 시 토큰 행 FOR UPDATE(동시 갱신 직렬화). 현재·만료·재사용 판정은 애플리케이션.
SELECT rt.id, rt.session_id, s.member_id, rt.token_hash, rt.issued_at, rt.expires_at, rt.rotated_at
FROM refresh_tokens rt
JOIN auth_sessions s ON s.id = rt.session_id
WHERE rt.token_hash = sqlc.arg(token_hash)
FOR UPDATE OF rt;

-- name: RotateRefreshToken :execrows
-- NFR-23, Q-78, 데이터 모델 7.2절: 현재이고 만료 전인 토큰만 회전 표시. 이어서 CreateRefreshToken으로 새 토큰 삽입.
UPDATE refresh_tokens
SET rotated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND rotated_at IS NULL
  AND expires_at > sqlc.arg(now)::timestamptz;

-- name: RotateCurrentRefreshTokenOfSession :execrows
-- Q-79, 비밀번호 변경: 회원 세션의 현재(회전 전) 토큰을 회전 표시. 쿠키가 닿지 않는 경로라 해시 대신 세션으로 찾고 소유(회원)를 확인한다.
UPDATE refresh_tokens rt
SET rotated_at = sqlc.arg(now)::timestamptz
FROM auth_sessions s
WHERE rt.session_id = s.id
  AND s.id = sqlc.arg(session_id)
  AND s.member_id = sqlc.arg(member_id)
  AND rt.rotated_at IS NULL;

-- name: DeleteAuthSession :execrows
-- Q-78, Q-79, NFR-25, 데이터 모델 7.2절: 로그아웃·재사용 감지 시 세션 삭제(토큰은 CASCADE).
DELETE FROM auth_sessions
WHERE id = sqlc.arg(id)
  AND member_id = sqlc.arg(member_id);

-- name: DeleteOtherAuthSessions :execrows
-- Q-79, 데이터 모델 7.2절: 비밀번호 변경 시 현재 세션 외 그 회원의 세션 삭제.
DELETE FROM auth_sessions
WHERE member_id = sqlc.arg(member_id)
  AND id <> sqlc.arg(current_session_id);

-- name: DeleteAuthSessionsByMember :execrows
-- Q-79, UC-04, UC-24, NFR-25, 데이터 모델 6.4절·7.2절: 비밀번호 재설정·탈퇴 시 그 회원의 세션 모두 삭제.
DELETE FROM auth_sessions
WHERE member_id = sqlc.arg(member_id);

-- name: DeleteExpiredRefreshTokens :execrows
-- 데이터 모델 7.7절: 매일 만료 토큰 정리(ix_refresh_tokens_expires_at).
DELETE FROM refresh_tokens
WHERE expires_at < sqlc.arg(now)::timestamptz;

-- name: DeleteAuthSessionsWithoutTokens :execrows
-- 데이터 모델 7.7절: 만료 토큰 정리 뒤 토큰이 남지 않은 세션 삭제(DeleteExpiredRefreshTokens 다음에 실행).
DELETE FROM auth_sessions s
WHERE NOT EXISTS (
    SELECT 1 FROM refresh_tokens rt WHERE rt.session_id = s.id
);

-- ---------------------------------------------------------------------
-- 정리 작업: 미인증 가입
-- ---------------------------------------------------------------------

-- name: DeleteExpiredPendingMembers :execrows
-- UC-22, BR-50, ADR-04, AC-68, AC-69, 데이터 모델 6.3절: 15분 주기로 168시간 지난 인증 대기 가입 삭제(ix_members_pending_registered_at).
DELETE FROM members
WHERE status = 'PENDING_VERIFICATION'
  AND registered_at <= sqlc.arg(now)::timestamptz - interval '168 hours';

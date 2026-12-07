-- 공유 컨텍스트 쿼리(DB-09). 소유 테이블 3개만 참조한다(DEP-04, 데이터 모델 2.1절):
-- share_requests, shares, share_scope_categories.
-- 회원 표시 이름·로그인 식별자·회원 상태, 카테고리 이름·소유 확인은 백엔드가 회원·일정 컨텍스트 api로 얻는다(DEP-04).
-- 업무 시각은 애플리케이션 시계 값 sqlc.arg(now)로 받는다. DB 시계 함수를 쓰지 않는다(Q-185).
-- 상태 전이는 기대 상태를 WHERE에 둔 조건부 갱신이며 바뀐 행 0건은 "이미 처리됨"이다(데이터 모델 6.2절, AC-60).
-- 잠금 순서는 members → share_requests → categories → shares → share_scope_categories이고, 같은 테이블 여러 행은
-- id 오름차순으로 잠근다(Q-186, 데이터 모델 9.1절). 여러 행 갱신은 id 순으로 잠그는 하위 질의를 거친다.

-- =====================================================================
-- 공유 요청(share_requests)
-- =====================================================================

-- ---------------------------------------------------------------------
-- 생성(UC-14, 데이터 모델 9.2절 "공유 요청 생성"): 상대 회원 FOR SHARE(회원 컨텍스트) → 같은 쌍 기한 지난 대기 요청 만료 → 삽입
-- ---------------------------------------------------------------------

-- name: ExpireOverduePendingShareRequestOfPair :execrows
-- UC-14, UC-18, BR-33, BR-35, Q-134, EP-61, 데이터 모델 6.2절·9.2절: 같은 방향 쌍의 기한 지난 대기 요청을 EXPIRED로(처리 시각 = 기한).
-- 삽입 전에 실행해 uq_share_requests_pending_pair가 기한 지난 요청 때문에 새 요청을 막지 않게 한다. 쌍당 대기 요청은 최대 1건이다.
UPDATE share_requests
SET status = 'EXPIRED',
    processed_at = expires_at
WHERE requester_id = sqlc.arg(requester_id)
  AND sharer_id = sqlc.arg(sharer_id)
  AND status = 'PENDING'
  AND expires_at <= sqlc.arg(now)::timestamptz;

-- name: CreateShareRequest :one
-- UC-14, FR-50, BR-30~BR-33, BR-35, Q-46, Q-188, EP-61: 대기 요청 삽입. 메시지는 앞뒤 공백을 제거해 넘긴다(BR-31, ck_share_requests_message_length).
-- 기한은 요청 시각 + 168시간(일 단위가 아닌 시간 단위, ck_share_requests_expires_at). 자기 자신은 ck_share_requests_not_self(BR-32),
-- 같은 쌍 대기 요청은 uq_share_requests_pending_pair 위반(23505, SHARE_REQUEST_ALREADY_PENDING, BR-33).
-- 요청자 상태 사본은 ACTIVE로 넣으므로 요청자가 그사이 탈퇴했으면 fk_share_requests_requester 위반(23503)이다.
INSERT INTO share_requests (
    id, requester_id, requester_status, sharer_id, message, status, requested_at, expires_at
) VALUES (
    sqlc.arg(id), sqlc.arg(requester_id), 'ACTIVE', sqlc.arg(sharer_id), sqlc.arg(message)::text, 'PENDING',
    sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz + interval '168 hours'
)
RETURNING *;

-- ---------------------------------------------------------------------
-- 조회·잠금
-- ---------------------------------------------------------------------

-- name: GetSentShareRequest :one
-- UC-17, BR-34, Q-94, EP-67: 요청자 조건 단건 조회. 조건부 취소가 0행일 때 없음(404)·기한 지남·처리됨(409)을 가른다. 남의 요청은 0행.
SELECT * FROM share_requests
WHERE id = sqlc.arg(id)
  AND requester_id = sqlc.arg(requester_id);

-- name: GetReceivedShareRequest :one
-- UC-15, UC-16, Q-94, EP-65·EP-66: 공유자 조건 단건 조회. 조건부 거절·승인이 0행일 때 오류를 가른다. 내가 공유자가 아니면 0행.
SELECT * FROM share_requests
WHERE id = sqlc.arg(id)
  AND sharer_id = sqlc.arg(sharer_id);

-- name: LockReceivedShareRequestForUpdate :one
-- UC-16, BR-35, BR-36, AC-60, AC-62, 데이터 모델 9.2절(승인): 요청자 회원 FOR SHARE 뒤 요청 행 FOR UPDATE(공유자 조건).
-- 상태(PENDING)·기한(expires_at > $now)은 반환 행으로 확인하고, 마지막에 MarkShareRequestApproved로 조건부 갱신한다.
SELECT * FROM share_requests
WHERE id = sqlc.arg(id)
  AND sharer_id = sqlc.arg(sharer_id)
FOR UPDATE;

-- ---------------------------------------------------------------------
-- 상태 조건부 갱신(데이터 모델 6.2절). 승인·거절·취소는 status = 'PENDING' AND expires_at > $now 조건이다
-- (BR-35, BR-36, AC-62). 기한 뒤에는 ck_share_requests_processed_before_expiry도 막는다.
-- ---------------------------------------------------------------------

-- name: MarkShareRequestApproved :execrows
-- UC-16, FR-53, BR-36, BR-37, AC-57, AC-60, AC-62, EP-65: 승인(PENDING → APPROVED). 관계 생성 또는 범위 교체 뒤 같은 트랜잭션에서 실행한다.
-- 0행이면 이미 처리됨·기한 지남·내가 공유자가 아님(GetReceivedShareRequest로 구분).
UPDATE share_requests
SET status = 'APPROVED',
    processed_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND sharer_id = sqlc.arg(sharer_id)
  AND status = 'PENDING'
  AND expires_at > sqlc.arg(now)::timestamptz;

-- name: MarkShareRequestRejected :execrows
-- UC-15, FR-54, BR-36, AC-61, AC-62, EP-66: 거절(PENDING → REJECTED, 사유 없음). 공유자 조건. 0행 구분은 승인과 같다.
UPDATE share_requests
SET status = 'REJECTED',
    processed_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND sharer_id = sqlc.arg(sharer_id)
  AND status = 'PENDING'
  AND expires_at > sqlc.arg(now)::timestamptz;

-- name: CancelShareRequest :one
-- UC-17, FR-55, BR-34, BR-36, AC-56, AC-60, AC-62, EP-67: 요청자의 취소(PENDING → CANCELED). 응답 SentShareRequest용으로 행을 돌려준다.
-- 0행(pgx.ErrNoRows)이면 이미 처리됨(승인된 요청 포함)·기한 지남·내가 요청자가 아님(GetSentShareRequest로 구분).
UPDATE share_requests
SET status = 'CANCELED',
    processed_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND requester_id = sqlc.arg(requester_id)
  AND status = 'PENDING'
  AND expires_at > sqlc.arg(now)::timestamptz
RETURNING *;

-- name: ExpireShareRequest :execrows
-- UC-18, BR-35, BR-36, Q-90, Q-134, 데이터 모델 6.2절: 한 요청의 만료(PENDING → EXPIRED, 처리 시각 = 기한, ck_share_requests_expired_at_deadline).
-- 처리하려던 요청이 기한을 넘긴 것을 발견했을 때 저장 상태를 맞춘다(실패 응답과 별도 트랜잭션). 기한 전이면 0행.
UPDATE share_requests
SET status = 'EXPIRED',
    processed_at = expires_at
WHERE id = sqlc.arg(id)
  AND status = 'PENDING'
  AND expires_at <= sqlc.arg(now)::timestamptz;

-- name: ExpireOverduePendingShareRequests :execrows
-- UC-18, BR-35, Q-134, Q-185, 데이터 모델 6.3절·9.2절(만료 작업): 5분 주기 작업의 일괄 만료(처리 시각 = 기한이라 작업이 늦어도 결과가 같다).
-- ix_share_requests_pending_expires로 대상을 찾고 id 오름차순으로 잠근다(Q-186). 잠금을 기다린 행은 조건을 다시 확인한다
-- (READ COMMITTED 재검사, 그사이 승인·취소된 행은 빠진다).
UPDATE share_requests r
SET status = 'EXPIRED',
    processed_at = r.expires_at
FROM (
    SELECT x.id FROM share_requests x
    WHERE x.status = 'PENDING'
      AND x.expires_at <= sqlc.arg(now)::timestamptz
    ORDER BY x.id ASC
    FOR UPDATE
) t
WHERE r.id = t.id
  AND r.status = 'PENDING';

-- ---------------------------------------------------------------------
-- 목록·건수(데이터 모델 8.4절, API 설계 2.5절, Q-205). 한 페이지 100건 + 다음 페이지 유무 확인 1건 = LIMIT 101.
-- 커서(cursor_*)는 앞 페이지 마지막 행의 정렬 키와 id다. cursor_id가 NULL이면 첫 페이지. now는 커서의 asOf(첫 페이지 시각)다.
-- ---------------------------------------------------------------------

-- name: ListSentShareRequests :many
-- UC-14, UC-17, FR-52, Q-89, Q-90, Q-167, EP-62: 보낸 요청 목록(처리된 요청 포함). 정렬은 요청 시각 최신순, 동점은 id 내림차순(SCR-14).
-- ix_share_requests_requester_requested(requester_id, requested_at DESC, id DESC)를 순서대로 읽는다.
-- display_status는 기한 지난 PENDING을 저장 상태와 관계없이 EXPIRED로 보인 값이다(Q-90, 만료 작업 전의 지연을 가린다).
SELECT r.id, r.requester_id, r.requester_status, r.sharer_id, r.message, r.status, r.requested_at, r.expires_at, r.processed_at,
       (CASE WHEN r.status = 'PENDING' AND r.expires_at <= sqlc.arg(now)::timestamptz THEN 'EXPIRED'
             ELSE r.status END)::text AS display_status
FROM share_requests r
WHERE r.requester_id = sqlc.arg(requester_id)
  AND (sqlc.narg(cursor_id)::uuid IS NULL
       OR (r.requested_at, r.id) < (sqlc.narg(cursor_requested_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY r.requested_at DESC, r.id DESC
LIMIT 101;

-- name: ListReceivedPendingShareRequests :many
-- UC-15, UC-16, FR-52, Q-151, Q-218, AC-55, AC-58, AC-62, EP-63: 받은 대기 요청 중 기한 전인 것. 요청 시각 오름차순(만료가 가까운 것 먼저),
-- 동점은 id 오름차순. expires_at = requested_at + 168시간(ck_share_requests_expires_at)이라 expires_at 순서가 요청 시각 순서와 같아
-- ix_share_requests_sharer_status(sharer_id, status, expires_at)를 순서대로 읽는다. 커서 키도 expires_at, id다.
-- 대기 요청은 메시지가 있고 요청자가 ACTIVE다(ck_share_requests_pending_message, ck_share_requests_pending_requester_active).
SELECT r.*
FROM share_requests r
WHERE r.sharer_id = sqlc.arg(sharer_id)
  AND r.status = 'PENDING'
  AND r.expires_at > sqlc.arg(now)::timestamptz
  AND (sqlc.narg(cursor_id)::uuid IS NULL
       OR (r.expires_at, r.id) > (sqlc.narg(cursor_expires_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY r.expires_at ASC, r.id ASC
LIMIT 101;

-- name: CountReceivedPendingShareRequests :one
-- UC-15, Q-151, Q-212, AC-55, EP-64: 받은 대기 요청 건수(기한 전만). ix_share_requests_sharer_status를 쓴다.
SELECT count(*) AS pending_count
FROM share_requests
WHERE sharer_id = sqlc.arg(sharer_id)
  AND status = 'PENDING'
  AND expires_at > sqlc.arg(now)::timestamptz;

-- =====================================================================
-- 공유 관계(shares)
-- =====================================================================

-- name: CreateShare :one
-- UC-16, BR-42, BR-43, Q-34, EP-65(outcome CREATED), 데이터 모델 6.2절: ACTIVE 관계 생성. 같은 쌍 ACTIVE가 있으면 uq_shares_active_pair 위반(23505).
-- 범위 행은 이어서 InsertShareScopeCategories로 넣는다(범위 1개 이상은 백엔드가 확인, BR-37).
INSERT INTO shares (
    id, requester_id, sharer_id, status, started_at, updated_at
) VALUES (
    sqlc.arg(id), sqlc.arg(requester_id), sqlc.arg(sharer_id), 'ACTIVE', sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz
)
RETURNING *;

-- name: LockActiveShareOfPairForUpdate :one
-- UC-16, BR-42, BR-43, 데이터 모델 9.2절(승인): 같은 방향 쌍의 ACTIVE 관계 FOR UPDATE(uq_shares_active_pair).
-- 있으면 범위 교체(SCOPE_REPLACED), 없으면(0행) CreateShare(CREATED).
SELECT * FROM shares
WHERE requester_id = sqlc.arg(requester_id)
  AND sharer_id = sqlc.arg(sharer_id)
  AND status = 'ACTIVE'
FOR UPDATE;

-- name: LockShareAsSharerForUpdate :one
-- UC-19, BR-44, Q-94, EP-71, 데이터 모델 9.2절(공유 취소): 공유자 조건 관계 FOR UPDATE. 상태는 반환 행으로 확인한다
-- (REVOKED면 SHARE_ALREADY_REVOKED). 내가 공유자가 아니면 0행(SHARE_NOT_FOUND).
SELECT * FROM shares
WHERE id = sqlc.arg(id)
  AND sharer_id = sqlc.arg(sharer_id)
FOR UPDATE;

-- name: LockShareAsRequesterForUpdate :one
-- UC-20, BR-45, Q-94, EP-72, 데이터 모델 9.2절(공유 해제): 요청자 조건 관계 FOR UPDATE. 내가 요청자가 아니면 0행.
SELECT * FROM shares
WHERE id = sqlc.arg(id)
  AND requester_id = sqlc.arg(requester_id)
FOR UPDATE;

-- name: TouchShare :execrows
-- UC-16, BR-43, 데이터 모델 6.2절(범위 교체): 범위 교체 뒤 ACTIVE 관계의 updated_at 갱신. 관계 행을 FOR UPDATE로 잠근 뒤 실행한다.
UPDATE shares
SET updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- name: RevokeShare :execrows
-- UC-19, UC-20, BR-44~BR-46, Q-45, Q-270, EP-71·EP-72, 데이터 모델 6.2절: 철회(ACTIVE → REVOKED). revoke_reason은
-- SHARER_CANCELED·REQUESTER_RELEASED·SCOPE_EMPTIED·MEMBER_WITHDRAWN(ck_shares_revoke_reason). 범위 행을 먼저 지워야 한다
-- (fk_share_scope_categories_share ON UPDATE NO ACTION, Q-183). 0행이면 이미 철회됨.
UPDATE shares
SET status = 'REVOKED',
    revoked_at = sqlc.arg(now)::timestamptz,
    revoke_reason = sqlc.arg(revoke_reason)::text,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE';

-- name: ListActiveSharesByRequester :many
-- UC-20, BR-49, FR-57, EP-70 receiving[]: 내가 요청자인 ACTIVE 관계. 관계 생성 최신순, 동점은 id 내림차순.
-- uq_shares_active_pair(requester_id, sharer_id) WHERE ACTIVE를 쓴다. 범위는 ListShareScopeCategoriesByShareIDs로 읽는다.
SELECT * FROM shares
WHERE requester_id = sqlc.arg(requester_id)
  AND status = 'ACTIVE'
ORDER BY started_at DESC, id DESC;

-- name: ListActiveSharesBySharer :many
-- UC-19, FR-57, FR-54, EP-70 giving[], EP-63 currentScope: 내가 공유자인 ACTIVE 관계. 관계 생성 최신순, 동점은 id 내림차순.
-- ix_shares_sharer_status를 쓴다.
SELECT * FROM shares
WHERE sharer_id = sqlc.arg(sharer_id)
  AND status = 'ACTIVE'
ORDER BY started_at DESC, id DESC;

-- name: ListRevokedSharesByRequester :many
-- BR-46, FR-57, Q-89, Q-174, AC-10, AC-63, EP-70 revoked[]: 내가 요청자인 철회 기록. revoked_at 최신순, 동점은 id 내림차순.
-- ix_shares_requester_status(requester_id, status, revoked_at DESC)를 쓴다. 공유자에게는 철회 기록을 보이지 않는다(Q-89).
SELECT * FROM shares
WHERE requester_id = sqlc.arg(requester_id)
  AND status = 'REVOKED'
ORDER BY revoked_at DESC, id DESC;

-- =====================================================================
-- 공유 범위(share_scope_categories). 행은 ACTIVE 관계에만 있다(ck_share_scope_categories_active, Q-183).
-- 범위 교체(BR-43, 데이터 모델 6.2절) = 관계 행 FOR UPDATE → DeleteShareScopeCategories → InsertShareScopeCategories → TouchShare.
-- =====================================================================

-- name: InsertShareScopeCategories :execrows
-- UC-16, BR-37, BR-41, BR-43, Q-183, EP-65: 관계의 범위 행 삽입. 카테고리는 승인 트랜잭션에서 일정 컨텍스트가 FOR SHARE로
-- 소유·존재를 확인한 것이다. 공유자의 카테고리가 아니거나 없으면 fk_share_scope_categories_category 위반(23503, BR-37).
-- 관계가 ACTIVE가 아니거나 공유자가 다르면 fk_share_scope_categories_share 위반. 중복 ID는 한 번만 넣는다(반환 = 고유 ID 수).
INSERT INTO share_scope_categories (share_id, sharer_id, share_status, category_id)
SELECT sqlc.arg(share_id)::uuid, sqlc.arg(sharer_id)::uuid, 'ACTIVE', c.category_id
FROM (SELECT DISTINCT unnest(sqlc.arg(category_ids)::uuid[]) AS category_id) c
ORDER BY c.category_id ASC;

-- name: DeleteShareScopeCategories :execrows
-- UC-16, UC-19, UC-20, BR-43, BR-46, Q-183, 데이터 모델 6.2절: 관계의 범위 행 전체 삭제(범위 교체 또는 철회 전). pk_share_scope_categories를 쓴다.
DELETE FROM share_scope_categories
WHERE share_id = sqlc.arg(share_id);

-- name: ListShareScopeCategoriesByShareIDs :many
-- FR-54, FR-57, EP-63 currentScope, EP-65 scope, EP-70 scope: 여러 관계의 범위 카테고리 ID. 카테고리 이름·표시 순서는
-- 백엔드가 일정 컨텍스트 api로 얻는다(DEP-04). pk_share_scope_categories를 쓴다.
SELECT share_id, sharer_id, category_id
FROM share_scope_categories
WHERE share_id = ANY(sqlc.arg(share_ids)::uuid[])
ORDER BY share_id ASC, category_id ASC;

-- name: ListActiveShareScopesByRequester :many
-- UC-12, UC-13, BR-18, BR-20, BR-40, BR-41, BR-49, Q-42, 데이터 모델 8.4절: 보는 회원이 공유받는 ACTIVE 범위(공유자별 카테고리 ID).
-- 일정 컨텍스트의 목록·캘린더·필터 선택지 쿼리에 category_ids로 넘기는 값이다(내 카테고리와 합쳐 권한 범위가 된다).
-- uq_shares_active_pair(requester_id 앞 열) → pk_share_scope_categories(share_id 앞 열)로 읽는다.
SELECT s.id AS share_id, s.sharer_id, sc.category_id
FROM shares s
JOIN share_scope_categories sc ON sc.share_id = s.id
WHERE s.requester_id = sqlc.arg(requester_id)
  AND s.status = 'ACTIVE'
ORDER BY s.sharer_id ASC, sc.category_id ASC;

-- ---------------------------------------------------------------------
-- 카테고리 삭제 연쇄(UC-07, BR-16, BR-47, 데이터 모델 8.4절·9.2절 "카테고리 삭제"):
-- 대상 카테고리 FOR UPDATE(일정 컨텍스트) → 그 카테고리를 범위에 가진 ACTIVE 관계 FOR UPDATE(id 순) → 일정 이동 →
-- 범위 행 삭제 → 남은 범위 0인 관계 철회(SCOPE_EMPTIED) → 카테고리 삭제
-- ---------------------------------------------------------------------

-- name: LockActiveSharesByScopeCategoryForUpdate :many
-- UC-07, BR-16, BR-47, AC-16, AC-17: 삭제할 카테고리를 범위에 가진 ACTIVE 관계 FOR UPDATE, id 오름차순(Q-186).
-- ix_share_scope_categories_category(category_id, sharer_id)로 범위 행을 찾는다.
SELECT s.*
FROM shares s
WHERE s.sharer_id = sqlc.arg(sharer_id)
  AND s.status = 'ACTIVE'
  AND EXISTS (
      SELECT 1 FROM share_scope_categories sc
      WHERE sc.share_id = s.id
        AND sc.category_id = sqlc.arg(category_id)
        AND sc.sharer_id = sqlc.arg(sharer_id)
  )
ORDER BY s.id ASC
FOR UPDATE;

-- name: DeleteShareScopeCategoryFromAllShares :execrows
-- UC-07, BR-16, AC-16: 삭제할 카테고리를 모든 관계의 범위에서 뺀다. LockActiveSharesByScopeCategoryForUpdate 뒤에 실행한다.
-- 이 삭제가 끝나야 categories 삭제가 fk_share_scope_categories_category(NO ACTION)에 걸리지 않는다. ix_share_scope_categories_category를 쓴다.
DELETE FROM share_scope_categories
WHERE category_id = sqlc.arg(category_id)
  AND sharer_id = sqlc.arg(sharer_id);

-- name: RevokeSharesWithEmptyScope :many
-- UC-07, BR-16, BR-46, BR-47, Q-270, AC-17: 위에서 잠근 관계 중 남은 범위가 0인 것을 SCOPE_EMPTIED로 철회하고 철회한 관계를 돌려준다
-- (요청자 화면의 철회 기록, 도메인 이벤트용). 범위가 남은 관계는 그대로 ACTIVE다.
UPDATE shares s
SET status = 'REVOKED',
    revoked_at = sqlc.arg(now)::timestamptz,
    revoke_reason = 'SCOPE_EMPTIED',
    updated_at = sqlc.arg(now)::timestamptz
WHERE s.id = ANY(sqlc.arg(share_ids)::uuid[])
  AND s.status = 'ACTIVE'
  AND NOT EXISTS (
      SELECT 1 FROM share_scope_categories sc
      WHERE sc.share_id = s.id
  )
RETURNING s.*;

-- ---------------------------------------------------------------------
-- 탈퇴(UC-04, BR-07, Q-183, Q-188, 데이터 모델 6.4절·9.2절 "탈퇴"). 아래 순서를 지켜야 한다:
--   자기 회원 FOR UPDATE(회원 컨텍스트) → CancelPendingShareRequestsOfMember → EraseSentShareRequestMessages →
--   자기 카테고리 FOR UPDATE(일정 컨텍스트) → LockActiveSharesOfMemberForUpdate → DeleteShareScopeCategoriesOfMember →
--   RevokeActiveSharesOfMember → 일정·카테고리 삭제 → … → 회원 행 WITHDRAWN(requester_status 연쇄 갱신).
-- 대기 요청 취소 전에 메시지를 지우면 ck_share_requests_pending_message, 메시지를 남긴 채 회원 상태를 바꾸면
-- ck_share_requests_withdrawn_message_erased, 대기 요청을 남기면 ck_share_requests_pending_requester_active에 걸려 전체가 실패한다.
-- ---------------------------------------------------------------------

-- name: CancelPendingShareRequestsOfMember :execrows
-- UC-04, BR-07, 데이터 모델 6.2절 "탈퇴에 따른 요청 취소": 탈퇴 회원이 보내거나 받은 대기 요청 전체를 기한 전이면 CANCELED(처리 시각 $now),
-- 기한이 지났으면 EXPIRED(처리 시각 = 기한)로. id 오름차순으로 잠근다(Q-186). ix_share_requests_requester_requested·ix_share_requests_sharer_status를 쓴다.
UPDATE share_requests r
SET status = CASE WHEN r.expires_at > sqlc.arg(now)::timestamptz THEN 'CANCELED' ELSE 'EXPIRED' END,
    processed_at = CASE WHEN r.expires_at > sqlc.arg(now)::timestamptz THEN sqlc.arg(now)::timestamptz ELSE r.expires_at END
FROM (
    SELECT x.id FROM share_requests x
    WHERE (x.requester_id = sqlc.arg(member_id) OR x.sharer_id = sqlc.arg(member_id))
      AND x.status = 'PENDING'
    ORDER BY x.id ASC
    FOR UPDATE
) t
WHERE r.id = t.id
  AND r.status = 'PENDING';

-- name: EraseSentShareRequestMessages :execrows
-- UC-04, BR-07, BR-31, Q-188, Q-226, 데이터 모델 6.2절·6.4절: 탈퇴 회원이 보낸 요청(모든 상태)의 메시지를 NULL로. 받은 요청의 메시지는 남긴다.
-- CancelPendingShareRequestsOfMember 뒤에 실행한다(대기 요청이 남아 있으면 ck_share_requests_pending_message 위반).
-- 이 갱신이 보낸 요청 행을 잠가, 뒤의 회원 상태 연쇄 갱신이 잠금 순서(9.1절)를 어기지 않는다. id 오름차순으로 잠근다(Q-186).
UPDATE share_requests r
SET message = NULL
FROM (
    SELECT x.id FROM share_requests x
    WHERE x.requester_id = sqlc.arg(requester_id)
    ORDER BY x.id ASC
    FOR UPDATE
) t
WHERE r.id = t.id;

-- name: LockActiveSharesOfMemberForUpdate :many
-- UC-04, BR-07, 데이터 모델 9.2절(탈퇴): 탈퇴 회원이 요청자 또는 공유자인 ACTIVE 관계 FOR UPDATE, id 오름차순(Q-186).
-- 자기 카테고리 FOR UPDATE 뒤에 실행한다(categories → shares 순서).
SELECT * FROM shares
WHERE (requester_id = sqlc.arg(member_id) OR sharer_id = sqlc.arg(member_id))
  AND status = 'ACTIVE'
ORDER BY id ASC
FOR UPDATE;

-- name: DeleteShareScopeCategoriesOfMember :execrows
-- UC-04, BR-07, Q-183, 데이터 모델 6.4절: 탈퇴 회원이 요청자 또는 공유자인 관계의 범위 행 전체 삭제. 범위 행은 ACTIVE 관계에만 있다.
-- 관계 철회(fk_share_scope_categories_share ON UPDATE NO ACTION)와 카테고리 삭제(fk_share_scope_categories_category) 전에 실행한다.
DELETE FROM share_scope_categories sc
USING shares s
WHERE sc.share_id = s.id
  AND (s.requester_id = sqlc.arg(member_id) OR s.sharer_id = sqlc.arg(member_id));

-- name: RevokeActiveSharesOfMember :many
-- UC-04, BR-07, BR-46, Q-45, Q-270, AC-10, 데이터 모델 6.4절: 탈퇴 회원의 ACTIVE 관계를 MEMBER_WITHDRAWN으로 철회하고 철회한 관계를 돌려준다.
-- 범위 행 삭제 뒤에 실행한다. 이미 REVOKED인 기록은 그대로 둔다. 일정·카테고리 삭제보다 먼저 해 종료 사유가 범위 소멸이 아니라
-- 회원 탈퇴로 남는다(아키텍처 5.5절).
UPDATE shares
SET status = 'REVOKED',
    revoked_at = sqlc.arg(now)::timestamptz,
    revoke_reason = 'MEMBER_WITHDRAWN',
    updated_at = sqlc.arg(now)::timestamptz
WHERE (requester_id = sqlc.arg(member_id) OR sharer_id = sqlc.arg(member_id))
  AND status = 'ACTIVE'
RETURNING *;

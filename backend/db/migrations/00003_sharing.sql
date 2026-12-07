-- 공유 컨텍스트(데이터 모델 3.10~3.12절, 4.1~4.3절, 6.2절, 8.5절, 부록 A)

-- +goose Up
-- BR-07, BR-30~BR-33, BR-35, BR-36, Q-44, Q-46, Q-89, Q-185, Q-188
CREATE TABLE share_requests (
    id                uuid        NOT NULL DEFAULT uuidv7(),
    requester_id      uuid        NOT NULL,
    -- Q-188: 요청자 회원 상태의 사본. members(id, status) 복합 FK(ON UPDATE CASCADE)로 따라간다
    requester_status  text        NOT NULL DEFAULT 'ACTIVE',
    sharer_id         uuid        NOT NULL,
    message           text,                    -- 요청자가 탈퇴하면 NULL(BR-07, Q-188)
    status            text        NOT NULL,
    requested_at      timestamptz NOT NULL,
    expires_at        timestamptz NOT NULL,
    processed_at      timestamptz,
    CONSTRAINT pk_share_requests PRIMARY KEY (id),
    -- Q-188: 회원 상태 변경이 요청자 상태 사본으로 연쇄되어 메시지 CHECK가 다시 검사된다. 삭제는 NO ACTION
    CONSTRAINT fk_share_requests_requester FOREIGN KEY (requester_id, requester_status)
        REFERENCES members (id, status) ON UPDATE CASCADE,
    CONSTRAINT fk_share_requests_sharer FOREIGN KEY (sharer_id) REFERENCES members (id), -- NO ACTION
    CONSTRAINT ck_share_requests_not_self CHECK (requester_id <> sharer_id),               -- BR-32
    CONSTRAINT ck_share_requests_message_length CHECK (char_length(message) BETWEEN 1 AND 200), -- BR-31
    -- BR-07, BR-30, BR-31, Q-188: 메시지와 요청자 상태
    CONSTRAINT ck_share_requests_requester_status CHECK (requester_status IN ('ACTIVE', 'WITHDRAWN')),
    CONSTRAINT ck_share_requests_withdrawn_message_erased CHECK (requester_status <> 'WITHDRAWN' OR message IS NULL),
    CONSTRAINT ck_share_requests_pending_message CHECK (status <> 'PENDING' OR message IS NOT NULL),
    CONSTRAINT ck_share_requests_pending_requester_active CHECK (status <> 'PENDING' OR requester_status = 'ACTIVE'),
    -- 도메인 4.4절 ShareRequestStatus
    CONSTRAINT ck_share_requests_status CHECK (
        status IN ('PENDING', 'APPROVED', 'REJECTED', 'CANCELED', 'EXPIRED')
    ),
    -- BR-35, Q-46, Q-185: 일(day)이 아닌 시간 단위(DST 영향 없음)
    CONSTRAINT ck_share_requests_expires_at CHECK (expires_at = requested_at + interval '168 hours'),
    -- BR-35, BR-36, AC-62: 처리 시각은 PENDING이 아닐 때만, 승인·거절·취소는 기한 전, 만료는 기한 시각
    CONSTRAINT ck_share_requests_processed_presence CHECK ((status = 'PENDING') = (processed_at IS NULL)),
    CONSTRAINT ck_share_requests_processed_before_expiry CHECK (
        status IN ('PENDING', 'EXPIRED') OR processed_at < expires_at
    ),
    CONSTRAINT ck_share_requests_expired_at_deadline CHECK (status <> 'EXPIRED' OR processed_at = expires_at)
);
-- BR-33, Q-44: 쌍당 대기 요청 1건
CREATE UNIQUE INDEX uq_share_requests_pending_pair ON share_requests (requester_id, sharer_id)
    WHERE status = 'PENDING';
-- 받은 요청 건수·목록, 공유자 회원 FK 검사(8.4절, 8.5절)
CREATE INDEX ix_share_requests_sharer_status ON share_requests (sharer_id, status, expires_at);
-- 보낸 요청 목록(커서), 요청자 회원 FK 검사·연쇄 갱신(8.4절, 8.5절)
CREATE INDEX ix_share_requests_requester_requested ON share_requests (requester_id, requested_at DESC, id DESC);
-- 만료 작업(6.3절)
CREATE INDEX ix_share_requests_pending_expires ON share_requests (expires_at) WHERE status = 'PENDING';

-- BR-42, BR-43, BR-46, Q-34, Q-45, Q-174, Q-270
CREATE TABLE shares (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    requester_id   uuid        NOT NULL,
    sharer_id      uuid        NOT NULL,
    status         text        NOT NULL,
    started_at     timestamptz NOT NULL,
    revoked_at     timestamptz,
    revoke_reason  text,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_shares PRIMARY KEY (id),
    CONSTRAINT uq_shares_id_sharer_status UNIQUE (id, sharer_id, status),     -- 복합 FK 대상(Q-183)
    CONSTRAINT fk_shares_requester FOREIGN KEY (requester_id) REFERENCES members (id), -- NO ACTION
    CONSTRAINT fk_shares_sharer FOREIGN KEY (sharer_id) REFERENCES members (id),       -- NO ACTION
    CONSTRAINT ck_shares_not_self CHECK (requester_id <> sharer_id),          -- BR-32
    -- 도메인 4.4절 ShareStatus
    CONSTRAINT ck_shares_status CHECK (status IN ('ACTIVE', 'REVOKED')),
    -- 도메인 4.4절 RevokeReason(Q-270)
    CONSTRAINT ck_shares_revoke_reason CHECK (
        revoke_reason IN ('SHARER_CANCELED', 'REQUESTER_RELEASED', 'SCOPE_EMPTIED', 'MEMBER_WITHDRAWN')
    ),
    -- BR-46, Q-45: 철회 시각·사유는 REVOKED일 때만, 둘 다
    CONSTRAINT ck_shares_revocation_fields CHECK (
        (status = 'REVOKED') = (revoked_at IS NOT NULL)
        AND (status = 'REVOKED') = (revoke_reason IS NOT NULL)
    ),
    CONSTRAINT ck_shares_revoked_after_start CHECK (revoked_at >= started_at)
);
-- BR-42, Q-34: 쌍당 ACTIVE 관계 1건
CREATE UNIQUE INDEX uq_shares_active_pair ON shares (requester_id, sharer_id) WHERE status = 'ACTIVE';
-- 관계 화면, 철회 기록, 요청자 회원 FK 검사(8.5절)
CREATE INDEX ix_shares_requester_status ON shares (requester_id, status, revoked_at DESC);
-- 관계 화면, 공유자 회원 FK 검사(8.5절)
CREATE INDEX ix_shares_sharer_status ON shares (sharer_id, status);

-- BR-16, BR-37, BR-41, BR-43, Q-183
CREATE TABLE share_scope_categories (
    share_id      uuid NOT NULL,
    sharer_id     uuid NOT NULL,
    share_status  text NOT NULL DEFAULT 'ACTIVE',
    category_id   uuid NOT NULL,
    CONSTRAINT pk_share_scope_categories PRIMARY KEY (share_id, category_id),
    -- Q-183: 관계 삭제 시 함께 삭제. REVOKED로 바꾸려면 범위 행을 먼저 지워야 한다(ON UPDATE NO ACTION)
    CONSTRAINT fk_share_scope_categories_share FOREIGN KEY (share_id, sharer_id, share_status)
        REFERENCES shares (id, sharer_id, status) ON DELETE CASCADE,
    -- BR-37: 공유자 자신의 카테고리만. BR-16: 카테고리 삭제 전에 범위를 먼저 빼야 한다(NO ACTION)
    CONSTRAINT fk_share_scope_categories_category FOREIGN KEY (category_id, sharer_id)
        REFERENCES categories (id, owner_id),
    CONSTRAINT ck_share_scope_categories_active CHECK (share_status = 'ACTIVE') -- Q-183
);
-- 카테고리 삭제의 범위 처리, 카테고리 FK 검사(8.4절, 8.5절)
CREATE INDEX ix_share_scope_categories_category ON share_scope_categories (category_id, sharer_id);

-- +goose Down
DROP TABLE share_scope_categories;
DROP TABLE shares;
DROP TABLE share_requests;

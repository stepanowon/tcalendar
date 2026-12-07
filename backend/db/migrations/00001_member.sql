-- 회원 컨텍스트(데이터 모델 3.1~3.6절, 3.14절, 4.1~4.3절, 8.5절, 부록 A)

-- +goose Up
-- BR-01, BR-02, BR-07~BR-09, BR-50, Q-93, Q-181, Q-183, Q-188
CREATE TABLE members (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    login_id       text        NOT NULL,
    status         text        NOT NULL,
    email          text,
    -- Q-181: ASCII A~Z만 소문자로 접은 비교 키
    email_key      text        GENERATED ALWAYS AS (
                       translate(email, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz')
                   ) STORED,
    display_name   text,
    password_hash  text,
    time_zone      text,
    registered_at  timestamptz,
    activated_at   timestamptz,
    withdrawn_at   timestamptz,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_members PRIMARY KEY (id),
    CONSTRAINT uq_members_login_id UNIQUE (login_id),                          -- BR-02, Q-93
    CONSTRAINT uq_members_id_status UNIQUE (id, status),                       -- Q-188
    CONSTRAINT ck_members_login_id_format CHECK (login_id ~ '^[a-z0-9_]{4,20}$'), -- Q-82
    CONSTRAINT ck_members_status CHECK (status IN ('PENDING_VERIFICATION', 'ACTIVE', 'WITHDRAWN')),
    CONSTRAINT ck_members_email_length CHECK (char_length(email) BETWEEN 3 AND 254),          -- Q-104
    CONSTRAINT ck_members_display_name_length CHECK (char_length(display_name) BETWEEN 1 AND 30), -- BR-03
    CONSTRAINT ck_members_password_hash_format CHECK (password_hash LIKE '$argon2id$%'),      -- NFR-21
    CONSTRAINT ck_members_time_zone_length CHECK (char_length(time_zone) BETWEEN 1 AND 64),   -- Q-85
    -- BR-07, BR-09, Q-183
    CONSTRAINT ck_members_status_fields CHECK (
        CASE status
            WHEN 'WITHDRAWN' THEN
                email IS NULL AND display_name IS NULL AND password_hash IS NULL
                AND time_zone IS NULL AND registered_at IS NULL AND activated_at IS NULL
                AND withdrawn_at IS NOT NULL
            ELSE
                email IS NOT NULL AND display_name IS NOT NULL AND password_hash IS NOT NULL
                AND time_zone IS NOT NULL AND registered_at IS NOT NULL AND withdrawn_at IS NULL
                AND (status = 'ACTIVE') = (activated_at IS NOT NULL)
        END
    )
);
-- BR-08, Q-99, Q-104
CREATE UNIQUE INDEX uq_members_active_email_key ON members (email_key) WHERE status = 'ACTIVE';
-- BR-50
CREATE INDEX ix_members_pending_registered_at ON members (registered_at) WHERE status = 'PENDING_VERIFICATION';

-- BR-09, BR-51, BR-53, NFR-28, Q-101, Q-271
CREATE TABLE member_links (
    id             uuid        NOT NULL DEFAULT uuidv7(),
    member_id      uuid        NOT NULL,
    purpose        text        NOT NULL,
    target_email   text,
    token_hash     bytea,
    issued_at      timestamptz NOT NULL,
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz,
    superseded_at  timestamptz,
    CONSTRAINT pk_member_links PRIMARY KEY (id),
    CONSTRAINT fk_member_links_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE, -- BR-50
    CONSTRAINT uq_member_links_token_hash UNIQUE (token_hash),
    CONSTRAINT ck_member_links_purpose CHECK (purpose IN ('SIGNUP_VERIFICATION', 'EMAIL_CHANGE', 'PASSWORD_RESET')),
    CONSTRAINT ck_member_links_target_email CHECK ((purpose = 'EMAIL_CHANGE') = (target_email IS NOT NULL)),
    CONSTRAINT ck_member_links_target_email_length CHECK (char_length(target_email) BETWEEN 3 AND 254),
    CONSTRAINT ck_member_links_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT ck_member_links_lifetime CHECK (
        expires_at = issued_at + CASE purpose WHEN 'PASSWORD_RESET' THEN interval '30 minutes'
                                              ELSE interval '24 hours' END
    ),
    CONSTRAINT ck_member_links_single_end CHECK (used_at IS NULL OR superseded_at IS NULL)
);
CREATE UNIQUE INDEX uq_member_links_current ON member_links (member_id, purpose)
    WHERE used_at IS NULL AND superseded_at IS NULL;
CREATE INDEX ix_member_links_member ON member_links (member_id);

-- Q-106, Q-110, Q-133, Q-184
CREATE TABLE mail_send_records (
    id           uuid        NOT NULL DEFAULT uuidv7(),
    member_id    uuid        NOT NULL,
    kind         text        NOT NULL,
    recorded_at  timestamptz NOT NULL,
    CONSTRAINT pk_mail_send_records PRIMARY KEY (id),
    CONSTRAINT fk_mail_send_records_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE,
    CONSTRAINT ck_mail_send_records_kind CHECK (kind IN (
        'SIGNUP_VERIFICATION', 'SIGNUP_RESEND', 'EMAIL_CHANGE_REQUEST', 'PASSWORD_RESET', 'EMAIL_IN_USE_NOTICE'))
);
CREATE INDEX ix_mail_send_records_member_kind_time ON mail_send_records (member_id, kind, recorded_at);

-- NFR-22, Q-81, Q-190
CREATE TABLE login_failures (
    login_id        text        NOT NULL,
    failure_count   integer     NOT NULL,
    last_failed_at  timestamptz NOT NULL,
    CONSTRAINT pk_login_failures PRIMARY KEY (login_id),
    CONSTRAINT ck_login_failures_login_id_format CHECK (login_id ~ '^[a-z0-9_]{4,20}$'),
    CONSTRAINT ck_login_failures_count CHECK (failure_count >= 1)
);

-- ADR-10, Q-184
CREATE TABLE auth_sessions (
    id          uuid        NOT NULL DEFAULT uuidv7(),
    member_id   uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pk_auth_sessions PRIMARY KEY (id),
    CONSTRAINT fk_auth_sessions_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE
);
CREATE INDEX ix_auth_sessions_member ON auth_sessions (member_id);

-- NFR-23, Q-78, Q-185
CREATE TABLE refresh_tokens (
    id          uuid        NOT NULL DEFAULT uuidv7(),
    session_id  uuid        NOT NULL,
    token_hash  bytea       NOT NULL,
    issued_at   timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    rotated_at  timestamptz,
    CONSTRAINT pk_refresh_tokens PRIMARY KEY (id),
    CONSTRAINT fk_refresh_tokens_session FOREIGN KEY (session_id) REFERENCES auth_sessions (id) ON DELETE CASCADE,
    CONSTRAINT uq_refresh_tokens_token_hash UNIQUE (token_hash),
    CONSTRAINT ck_refresh_tokens_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT ck_refresh_tokens_lifetime CHECK (expires_at = issued_at + interval '336 hours'),
    CONSTRAINT ck_refresh_tokens_rotated_order CHECK (rotated_at >= issued_at)
);
CREATE UNIQUE INDEX uq_refresh_tokens_current ON refresh_tokens (session_id) WHERE rotated_at IS NULL;
CREATE INDEX ix_refresh_tokens_session ON refresh_tokens (session_id);
CREATE INDEX ix_refresh_tokens_expires_at ON refresh_tokens (expires_at);

-- Q-192, Q-223
CREATE TABLE password_recheck_failures (
    member_id       uuid        NOT NULL,
    failure_count   integer     NOT NULL,
    last_failed_at  timestamptz NOT NULL,
    CONSTRAINT pk_password_recheck_failures PRIMARY KEY (member_id),
    CONSTRAINT fk_password_recheck_failures_member FOREIGN KEY (member_id) REFERENCES members (id) ON DELETE CASCADE,
    CONSTRAINT ck_password_recheck_failures_count CHECK (failure_count >= 1)
);

-- +goose Down
DROP TABLE password_recheck_failures;
DROP TABLE refresh_tokens;
DROP TABLE auth_sessions;
DROP TABLE login_failures;
DROP TABLE mail_send_records;
DROP TABLE member_links;
DROP TABLE members;

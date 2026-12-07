package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tcalendar/backend/internal/member/adapter/postgres/sqlc"
	"tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/db"
)

// Repositories는 member 포트 구현 묶음이다. 조립 루트가 app 서비스에 영역별로 주입한다(DEP-02).
type Repositories struct {
	Members         *MemberRepository
	Links           *LinkRepository
	MailRecords     *MailRecordRepository
	LoginFailures   *LoginFailureRepository
	RecheckFailures *RecheckFailureRepository
	Sessions        *SessionRepository
	MailJobs        *MailJobRepository
}

// NewRepositories는 모든 영역 저장소를 같은 트랜잭션 관리자로 만든다.
func NewRepositories(tx *db.TxManager) *Repositories {
	return &Repositories{
		Members:         NewMemberRepository(tx),
		Links:           NewLinkRepository(tx),
		MailRecords:     NewMailRecordRepository(tx),
		LoginFailures:   NewLoginFailureRepository(tx),
		RecheckFailures: NewRecheckFailureRepository(tx),
		Sessions:        NewSessionRepository(tx),
		MailJobs:        NewMailJobRepository(tx),
	}
}

// 컴파일 시점에 포트 구현을 확인한다.
var (
	_ app.Members             = (*MemberRepository)(nil)
	_ app.Links               = (*LinkRepository)(nil)
	_ app.MailRecords         = (*MailRecordRepository)(nil)
	_ app.LoginFailures       = (*LoginFailureRepository)(nil)
	_ app.RecheckFailures     = (*RecheckFailureRepository)(nil)
	_ app.Sessions            = (*SessionRepository)(nil)
	_ app.PendingMailCanceler = (*MailJobRepository)(nil)
	_ app.LinkRecordLister    = (*LinkRepository)(nil)
)

// queries는 ctx의 트랜잭션으로 sqlc 쿼리 묶음을 만든다. 트랜잭션이 없으면 db.ErrNoTransaction이다(DEP-05).
func queries(ctx context.Context, tx *db.TxManager) (*sqlc.Queries, error) {
	dbtx, err := tx.DB(ctx)
	if err != nil {
		return nil, err
	}
	return sqlc.New(dbtx), nil
}

// wrap은 pgx 오류를 문맥과 함께 감싼다. 행 없음은 app.ErrNotFound다.
// 제약 위반(*pgconn.PgError)은 errors.As로 찾을 수 있게 %w로 두고, 도메인 오류로의 변환은 트랜잭션 경계가 한다(CODE-06).
func wrap(op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// expectOne은 조건부 갱신이 1행에 닿았는지 본다. 0행이면 app.ErrNotUpdated다.
func expectOne(op string, rows int64, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if rows == 0 {
		return fmt.Errorf("%s: %w", op, app.ErrNotUpdated)
	}
	return nil
}

func optTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func textOrNull(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

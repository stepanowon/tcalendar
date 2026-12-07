package app

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"tcalendar/backend/internal/member/domain"
)

// ErrLinkNotSendable은 링크 레코드가 없거나 대체·사용·만료되어 메일을 보내지 않는다는 뜻이다(BR-09, Q-101, Q-131).
// 워커는 이 오류를 실패가 아닌 정상 종료로 처리한다(재시도하지 않는다).
var ErrLinkNotSendable = errors.New("member: link is not sendable")

// SecretGenerator는 링크 값 같은 128비트 이상 무작위 비밀 값 생성 포트다(NFR-28). 구현은 platform/auth.NewSecret이다.
type SecretGenerator interface {
	New() (string, error)
}

// MailJobsDeps는 MailJobs의 의존이다.
type MailJobsDeps struct {
	Tx    TxRunner
	Links Links
	// Secrets는 링크 값 해시 포트, Generator는 링크 값 생성 포트다.
	Secrets   SecretHasher
	Generator SecretGenerator
	Clock     Clock

	// 주기 정리에 쓰는 저장소.
	Members         Members
	MailRecords     MailRecords
	LoginFailures   LoginFailures
	RecheckFailures RecheckFailures
	Sessions        Sessions
}

// MailJobs는 작업 워커가 쓰는 유스케이스 묶음이다. 링크 값 발급(메일 발송 직전)과 주기 정리(UC-22, ADR-04)를 맡는다.
type MailJobs struct{ d MailJobsDeps }

// NewMailJobs는 워커용 유스케이스를 만든다.
func NewMailJobs(deps MailJobsDeps) *MailJobs { return &MailJobs{d: deps} }

// LinkIssue는 발송할 링크 값과 그 링크 레코드의 정보다. 값은 메일 본문에만 쓰고 저장·로그에 남기지 않는다(NFR-28).
type LinkIssue struct {
	// Value는 평문 링크 값이다. DB에는 해시만 있다.
	Value   string
	Purpose domain.LinkPurpose
	// TargetEmail은 이메일 변경 링크의 새 주소다. 그 밖에는 빈 문자열이다.
	TargetEmail string
}

// IssueLinkValue는 링크 레코드가 최신이고 유효할 때만 링크 값을 만들어 해시를 기록하고 값을 돌려준다(ADR-07, Q-131).
// 대체되었거나 사용·만료되었거나 지워진 레코드는 ErrLinkNotSendable이다. 재시도마다 새 값을 만들어 이전 해시를 덮어쓴다.
// 값 생성은 트랜잭션 밖에서, 해시 기록은 트랜잭션 1개에서 한다.
func (j *MailJobs) IssueLinkValue(ctx context.Context, recordID uuid.UUID) (LinkIssue, error) {
	value, err := j.d.Generator.New()
	if err != nil {
		return LinkIssue{}, fmt.Errorf("generate link value: %w", err)
	}
	hash := j.d.Secrets.Hash(value)

	var rec LinkRecord
	err = j.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		rec, err = j.d.Links.RecordTokenHash(ctx, recordID, hash, j.d.Clock.Now())
		return err
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return LinkIssue{}, ErrLinkNotSendable
	case err != nil:
		return LinkIssue{}, fmt.Errorf("record link token hash: %w", err)
	}
	return LinkIssue{Value: value, Purpose: rec.Purpose, TargetEmail: rec.TargetEmail.String()}, nil
}

// PurgeExpiredPending은 기한(168시간)이 지난 인증 대기 가입을 지운다. 링크와 발송 기록은 FK 연쇄로 함께 지워진다(UC-22, BR-50, Q-134).
// 지운 가입 수를 돌려준다.
func (j *MailJobs) PurgeExpiredPending(ctx context.Context) (int64, error) {
	var n int64
	err := j.d.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		n, err = j.d.Members.DeleteExpiredPending(ctx, j.d.Clock.Now())
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("purge expired pending signups: %w", err)
	}
	return n, nil
}

// DailyPurgeResult는 매일 정리가 지운 행 수다.
type DailyPurgeResult struct {
	Links, Tokens, Sessions, MailRecords, LoginFailures, RecheckFailures int64
}

// PurgeStale은 만료 링크, 만료 Refresh Token(과 토큰이 남지 않은 세션), 60분 지난 발송 기록,
// 15분 지난 로그인·재확인 실패 행을 한 트랜잭션에서 지운다(ADR-04, 데이터 모델 7.7절).
func (j *MailJobs) PurgeStale(ctx context.Context) (DailyPurgeResult, error) {
	var res DailyPurgeResult
	err := j.d.Tx.InTx(ctx, func(ctx context.Context) error {
		now := j.d.Clock.Now()
		steps := []struct {
			name string
			out  *int64
			run  func() (int64, error)
		}{
			{"links", &res.Links, func() (int64, error) { return j.d.Links.DeleteExpired(ctx, now) }},
			{"refresh tokens", &res.Tokens, func() (int64, error) { return j.d.Sessions.DeleteExpiredTokens(ctx, now) }},
			{"sessions without tokens", &res.Sessions, func() (int64, error) { return j.d.Sessions.DeleteSessionsWithoutTokens(ctx) }},
			{"mail records", &res.MailRecords, func() (int64, error) { return j.d.MailRecords.DeleteOld(ctx, now) }},
			{"login failures", &res.LoginFailures, func() (int64, error) { return j.d.LoginFailures.DeleteStale(ctx, now) }},
			{"recheck failures", &res.RecheckFailures, func() (int64, error) { return j.d.RecheckFailures.DeleteStale(ctx, now) }},
		}
		for _, s := range steps {
			n, err := s.run()
			if err != nil {
				return fmt.Errorf("delete stale %s: %w", s.name, err)
			}
			*s.out = n
		}
		return nil
	})
	if err != nil {
		return DailyPurgeResult{}, err
	}
	return res, nil
}

package db

import (
	"errors"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	codeUniqueViolation     = "23505"
	codeForeignKeyViolation = "23503"
	codeCheckViolation      = "23514"
	codeSerializationFail   = "40001"
	codeDeadlockDetected    = "40P01"
)

// concurrentModification은 동시 수정 충돌 오류다. httpx는 Code()·Kind()만 보고 409로 바꾼다.
type concurrentModification struct{}

func (concurrentModification) Error() string { return "concurrent modification" }
func (concurrentModification) Code() string  { return "CONCURRENT_MODIFICATION" }
func (concurrentModification) Kind() string  { return "conflict" }

var (
	// ErrConcurrentModification은 40001·40P01 재시도 뒤에도 충돌했을 때의 오류다(409 CONCURRENT_MODIFICATION).
	ErrConcurrentModification error = concurrentModification{}
	// ErrUnmappedConstraint는 등록되지 않은 제약 위반이다. Code()가 없어 500 INTERNAL_ERROR가 된다(CODE-06, Q-239).
	ErrUnmappedConstraint = errors.New("db: unmapped constraint violation")
	// ErrNoTransaction은 트랜잭션 밖에서 DB에 접근했을 때의 오류다(DEP-05).
	ErrNoTransaction = errors.New("db: no transaction in context")
)

// ErrorMapper는 제약 이름을 도메인 오류로 바꾸는 표다. 조립 루트에서 등록하고 이후에는 읽기만 한다(Q-239).
type ErrorMapper struct {
	mu    sync.RWMutex
	table map[string]error
}

// NewErrorMapper는 빈 매퍼를 만든다.
func NewErrorMapper() *ErrorMapper {
	return &ErrorMapper{table: make(map[string]error)}
}

// Register는 제약 이름에 도메인 오류를 연결한다. 빈 이름, nil 오류, 중복 등록은 오류다.
func (m *ErrorMapper) Register(constraint string, domainErr error) error {
	if constraint == "" {
		return errors.New("db: empty constraint name")
	}
	if domainErr == nil {
		return fmt.Errorf("db: nil domain error for constraint %s", constraint)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, dup := m.table[constraint]; dup {
		return fmt.Errorf("db: constraint %s already registered", constraint)
	}
	m.table[constraint] = domainErr
	return nil
}

// Translate는 PostgreSQL 오류를 도메인 오류로 바꾼다.
func (m *ErrorMapper) Translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrConcurrentModification) || errors.Is(err, ErrUnmappedConstraint) {
		return err
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case codeUniqueViolation, codeForeignKeyViolation, codeCheckViolation:
		m.mu.RLock()
		domainErr, ok := m.table[pgErr.ConstraintName]
		m.mu.RUnlock()
		if ok {
			return fmt.Errorf("%w: %w", domainErr, err)
		}
		return fmt.Errorf("%w: %s: %w", ErrUnmappedConstraint, pgErr.ConstraintName, err)
	case codeSerializationFail, codeDeadlockDetected:
		return fmt.Errorf("%w: %w", ErrConcurrentModification, err)
	default:
		return err
	}
}

// isRetryable은 재시도 대상(40001·40P01)인지 본다.
func isRetryable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == codeSerializationFail || pgErr.Code == codeDeadlockDetected)
}

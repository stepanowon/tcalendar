package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tcalendar/backend/internal/member/domain"
	"tcalendar/backend/internal/platform/db"
)

func TestNewErrorMapper_Q239_RegistersMemberConstraints(t *testing.T) {
	mapper, err := newErrorMapper()
	if err != nil {
		t.Fatalf("newErrorMapper 실패: %v", err)
	}

	cases := []struct {
		constraint string
		want       error
	}{
		{"uq_members_login_id", domain.ErrLoginIDUnavailable},
		{"uq_members_active_email_key", domain.ErrLinkInvalid},
	}
	for _, c := range cases {
		t.Run("Q-239 "+c.constraint, func(t *testing.T) {
			pgErr := &pgconn.PgError{Code: "23505", ConstraintName: c.constraint}
			got := mapper.Translate(fmt.Errorf("insert: %w", pgErr))
			if !errors.Is(got, c.want) {
				t.Errorf("Translate = %v, 기대 %v", got, c.want)
			}
			if errors.Is(got, db.ErrUnmappedConstraint) {
				t.Errorf("매핑된 제약이 ErrUnmappedConstraint로 올라갔다: %v", got)
			}
		})
	}

	t.Run("CODE-06 등록하지 않은 제약은 ErrUnmappedConstraint", func(t *testing.T) {
		got := mapper.Translate(&pgconn.PgError{Code: "23505", ConstraintName: "uq_member_links_current"})
		if !errors.Is(got, db.ErrUnmappedConstraint) {
			t.Errorf("Translate = %v, 기대 ErrUnmappedConstraint", got)
		}
	})
}

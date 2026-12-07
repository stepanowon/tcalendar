package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/schedule/domain"
)

func TestNewErrorMapper_AC13_BR14_RegistersScheduleConstraints(t *testing.T) {
	mapper, err := newErrorMapper()
	if err != nil {
		t.Fatalf("newErrorMapper 실패: %v", err)
	}

	t.Run("AC-13 uq_categories_owner_name_key는 CATEGORY_NAME_DUPLICATE", func(t *testing.T) {
		pgErr := &pgconn.PgError{Code: "23505", ConstraintName: "uq_categories_owner_name_key"}
		got := mapper.Translate(fmt.Errorf("create category: %w", pgErr))
		if !errors.Is(got, domain.ErrCategoryNameDuplicate) {
			t.Errorf("Translate = %v, 기대 ErrCategoryNameDuplicate", got)
		}
		if errors.Is(got, db.ErrUnmappedConstraint) {
			t.Errorf("매핑된 제약이 ErrUnmappedConstraint로 올라갔다: %v", got)
		}
	})

	t.Run("CODE-06 등록하지 않은 일정 제약은 ErrUnmappedConstraint", func(t *testing.T) {
		for _, name := range []string{"uq_categories_owner_default", "ck_categories_default_name", "fk_schedules_category"} {
			got := mapper.Translate(&pgconn.PgError{Code: "23505", ConstraintName: name})
			if !errors.Is(got, db.ErrUnmappedConstraint) {
				t.Errorf("%s: Translate = %v, 기대 ErrUnmappedConstraint", name, got)
			}
		}
	})
}

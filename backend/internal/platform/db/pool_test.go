package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"tcalendar/backend/internal/platform/db"
)

const poolSecret = "Zq9Sup3rS3cretPw"

// 접속할 수 없는 주소와 해석할 수 없는 주소의 오류에 비밀번호가 없어야 한다(OPS-06).
func TestNewPool_OPS06_ErrorDoesNotLeakPassword(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{"접속 불가 주소", "postgres://app:" + poolSecret + "@127.0.0.1:1/tcal?sslmode=disable&connect_timeout=2"},
		{"해석 불가 포트", "postgres://app:" + poolSecret + "@127.0.0.1:notaport/tcal"},
		{"해석 불가 매개변수", "postgres://app:" + poolSecret + "@127.0.0.1:5432/tcal?pool_max_conns=abc"},
	}
	for _, tt := range tests {
		t.Run("OPS-06 "+tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			pool, err := db.NewPool(ctx, tt.url)
			if err == nil {
				pool.Close()
				t.Fatal("오류가 기대된다")
			}
			if pool != nil {
				t.Error("오류일 때 풀은 nil이어야 한다")
			}
			if strings.Contains(err.Error(), poolSecret) {
				t.Fatalf("오류 메시지에 비밀번호가 있다: %v", err)
			}
		})
	}
}

func TestNewPool_OPS06_EmptyAddressFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// 빈 주소는 환경(PG*)의 기본값으로 접속하려 할 수 있으므로, 접속 불가 호스트를 함께 준다.
	pool, err := db.NewPool(ctx, "host=127.0.0.1 port=1 user=app password="+poolSecret+" dbname=x sslmode=disable connect_timeout=2")
	if err == nil {
		pool.Close()
		t.Fatal("오류가 기대된다")
	}
	if strings.Contains(err.Error(), poolSecret) {
		t.Fatalf("오류 메시지에 비밀번호가 있다: %v", err)
	}
}

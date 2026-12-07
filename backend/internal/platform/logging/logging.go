// Package logging은 log/slog JSON 로거를 구성한다(Q-272, OPS-06, CODE-08).
// 개발은 표준 출력, 운영은 TC_LOG_DIR의 날짜별 파일에 쓴다.
package logging

import (
	"errors"
	"io"
	"log/slog"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/config"
)

// Options는 로거 구성 값이다.
type Options struct {
	Env           config.Env
	Dir           string
	RetentionDays int
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// New는 환경에 맞는 JSON 로거와, 종료 시 닫을 Closer를 만든다.
func New(opts Options, clk clock.Clock, stdout io.Writer) (*slog.Logger, io.Closer, error) {
	switch opts.Env {
	case config.EnvDevelopment:
		return slog.New(slog.NewJSONHandler(stdout, nil)), nopCloser{}, nil
	case config.EnvProduction:
		w, err := NewDailyFileWriter(opts.Dir, opts.RetentionDays, clk)
		if err != nil {
			return nil, nil, err
		}
		return slog.New(slog.NewJSONHandler(w, nil)), w, nil
	default:
		return nil, nil, errors.New("logging: unsupported env")
	}
}

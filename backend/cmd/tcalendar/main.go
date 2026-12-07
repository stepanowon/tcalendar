// 명령 tcalendar는 서버(serve)와 마이그레이션(migrate) 실행 모드를 가진다.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	_ "time/tzdata" // 시간대 데이터를 바이너리에 내장한다(ADR-06).

	migrations "tcalendar/backend/db"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/config"
	platformdb "tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/platform/logging"
)

const usage = "usage: tcalendar serve|migrate\n"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run은 종료 코드를 돌려준다(테스트 가능한 진입점). ctx가 끝나면 serve가 멈춘다.
func run(ctx context.Context, args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "serve" && args[0] != "migrate") {
		fmt.Fprint(stderr, usage)
		return 2
	}
	mode := args[0]

	cfg, err := config.Load(lookup)
	if err != nil {
		bootstrap := slog.New(slog.NewJSONHandler(stderr, nil))
		var ce *config.ConfigError
		if errors.As(err, &ce) {
			bootstrap.Error("config invalid", "missing_keys", ce.Missing, "invalid_keys", ce.Invalid)
		} else {
			bootstrap.Error("config invalid")
		}
		return 1
	}

	clk := clock.Real{}
	logger, closer, err := logging.New(logging.Options{
		Env: cfg.Env, Dir: cfg.LogDir, RetentionDays: cfg.LogRetentionDays,
	}, clk, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "logger init failed")
		return 1
	}
	defer closer.Close()

	app := newApp(cfg, clk, logger)
	app.Logger.Info("starting", "mode", mode, "env", string(cfg.Env))

	switch mode {
	case "serve":
		return runServe(ctx, app)
	default:
		return runMigrate(ctx, cfg.DatabaseURL, app.Logger)
	}
}

// runServe는 의존을 조립해 HTTP를 연다. 워커는 BE-12 이후에 붙는다.
// 오류 로그에는 설정 값·접속 주소를 남기지 않는다(OPS-06).
func runServe(ctx context.Context, a *App) int {
	s, err := newServer(ctx, a)
	if err != nil {
		var ce *config.ConfigError
		if errors.As(err, &ce) {
			a.Logger.Error("config invalid", "missing_keys", ce.Missing, "invalid_keys", ce.Invalid)
		} else {
			a.Logger.Error("serve failed", "step", "assemble", "error", err.Error())
		}
		return 1
	}
	if err := s.run(ctx, a.Logger); err != nil {
		a.Logger.Error("serve failed", "step", "run", "error", err.Error())
		return 1
	}
	a.Logger.Info("stopped")
	return 0
}

// runMigrate는 goose 마이그레이션 뒤에 River 마이그레이션을 적용한다(OPS-08). 다시 실행해도 변경이 없다.
// 오류 로그에는 접속 주소 같은 비밀을 남기지 않는다(OPS-06).
func runMigrate(ctx context.Context, databaseURL string, logger *slog.Logger) int {
	pool, err := platformdb.NewPool(ctx, databaseURL)
	if err != nil {
		logger.Error("migrate failed", "step", "connect", "error", err.Error())
		return 1
	}
	defer pool.Close()

	sub, err := fs.Sub(migrations.Migrations, "migrations")
	if err != nil {
		logger.Error("migrate failed", "step", "embed", "error", err.Error())
		return 1
	}
	if err := platformdb.Migrate(ctx, pool, sub, logger); err != nil {
		logger.Error("migrate failed", "step", "goose", "error", err.Error())
		return 1
	}
	if err := jobs.MigrateRiver(ctx, pool, logger); err != nil {
		logger.Error("migrate failed", "step", "river", "error", err.Error())
		return 1
	}
	logger.Info("migrate done")
	return 0
}

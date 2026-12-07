package db

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Migrate는 migrations(루트에 *.sql이 있는 FS)를 goose로 최신까지 적용한다(OPS-08).
// 이미 적용된 버전은 건너뛰므로 다시 실행해도 변경이 없다.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS, logger *slog.Logger) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations)
	if err != nil {
		return errors.New("db: create goose provider failed")
	}
	results, err := provider.Up(ctx)
	for _, r := range results {
		if r.Error != nil {
			continue
		}
		logger.Info("migration applied", "version", r.Source.Version, "path", r.Source.Path)
	}
	if err != nil {
		return err
	}
	if len(results) == 0 {
		logger.Info("migrations up to date")
	}
	return nil
}

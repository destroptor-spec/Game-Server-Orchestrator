package store

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/0001_init.sql
var initMigration string

//go:embed migrations/0002_channel_secret.sql
var channelSecretMigration string

var migrations = []struct {
	version string
	sql     string
}{
	{"0001_init", initMigration},
	{"0002_channel_secret", channelSecretMigration},
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, migration := range migrations {
		if _, err := tx.Exec(ctx, migration.sql); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", migration.version); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

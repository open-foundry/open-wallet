package migrations

import (
	"context"
	"embed"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var files embed.FS

func Run(ctx context.Context, db *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(672152); create table if not exists migrations(name text primary key)`); err != nil {
			return err
		}
		list, err := files.ReadDir(".")
		if err != nil {
			return err
		}
		for _, f := range list {
			var applied bool
			if err := tx.QueryRow(ctx, "select exists(select from migrations where name=$1)", f.Name()).Scan(&applied); err != nil {
				return err
			}
			if applied {
				continue
			}
			buf, err := files.ReadFile(f.Name())
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, string(buf)); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "insert into migrations values($1)", f.Name()); err != nil {
				return err
			}
		}
		return nil
	})
}

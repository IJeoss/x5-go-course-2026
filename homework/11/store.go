package usersdb

import (
	"context"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

var errTODO = errors.New("TODO: implement database storage")

type Store struct{ db *sqlx.DB }

func Open(ctx context.Context, dsn string) (*Store, error) {
	// TODO 1: sqlx.Open, limits 10/5, lifetime 30m, PingContext with 3s timeout.
	// Close the pool when Ping fails.
	return nil, errTODO
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) DB() *sqlx.DB { return s.db }
func (s *Store) Create(ctx context.Context, email, name string) (User, error) {
	// TODO 2: BeginTxx, deferred Rollback, INSERT RETURNING, StructScan, Commit.
	// Map PostgreSQL 23505 for users_email_key to ErrEmailTaken.
	return User{}, errTODO
}
func (s *Store) GetByID(ctx context.Context, id int64) (User, error) {
	// TODO 3: GetContext; sql.ErrNoRows -> ErrNotFound.
	return User{}, errTODO
}
func (s *Store) List(ctx context.Context, limit int) ([]User, error) {
	// TODO 4: initialize non-nil slice, default 50 for limit<=0 or limit>100.
	// SELECT explicit columns ORDER BY id LIMIT $1.
	return nil, errTODO
}

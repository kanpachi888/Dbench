// Package database holds the SQL differences shared by all workloads.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/sijms/go-ora/v2"
)

type Dialect string

const (
	MySQL     Dialect = "mysql"
	Postgres  Dialect = "pgx"
	SQLServer Dialect = "sqlserver"
	Oracle    Dialect = "oracle"
)

func Parse(name string) (Dialect, error) {
	switch strings.ToLower(name) {
	case "mysql":
		return MySQL, nil
	case "pg", "postgres", "postgresql", "pgx":
		return Postgres, nil
	case "mssql", "sqlserver":
		return SQLServer, nil
	case "oracle":
		return Oracle, nil
	}
	return "", fmt.Errorf("unknown -db %q (mysql, mssql, pg, oracle)", name)
}

func (d Dialect) Open(ctx context.Context, dsn string, workers int) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("missing connection settings")
	}
	db, err := sql.Open(string(d), dsn)
	if err != nil {
		return nil, errors.New("invalid database connection settings")
	}
	db.SetMaxOpenConns(workers)
	db.SetMaxIdleConns(workers)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		// Connection errors may contain credentials from the driver.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("cannot connect to %s (%T), check host, credentials and database", d, err)
	}
	return db, nil
}

func (d Dialect) Param(n int) string {
	switch d {
	case Postgres:
		return "$" + strconv.Itoa(n)
	case SQLServer:
		return "@p" + strconv.Itoa(n)
	case Oracle:
		return ":" + strconv.Itoa(n)
	default:
		return "?"
	}
}

// Bind is only for internal SQL with no literal question marks.
func (d Dialect) Bind(q string) string {
	if d == MySQL || !strings.Contains(q, "?") {
		return q
	}
	var b strings.Builder
	for i, part := range strings.Split(q, "?") {
		if i > 0 {
			b.WriteString(d.Param(i))
		}
		b.WriteString(part)
	}
	return b.String()
}

type Executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Read consumes all result sets and captures errors reported during streaming.
func Read(ctx context.Context, ex Executor, query string, args ...any) error {
	rows, err := ex.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for {
		for rows.Next() {
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if !rows.NextResultSet() {
			return rows.Err()
		}
	}
}

func Transaction(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		if undo := tx.Rollback(); undo != nil && !errors.Is(undo, sql.ErrTxDone) {
			return fmt.Errorf("%w (rollback failed: %v)", err, undo)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return tx.Commit()
}

func Create(ctx context.Context, db *sql.DB, d Dialect, ddl []string) error {
	for _, q := range ddl {
		if d == Oracle {
			q = strings.NewReplacer("BIGINT", "NUMBER(19)", "VARCHAR(", "VARCHAR2(").Replace(q)
		}
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("creating %s (use an empty test schema): %w", strings.Fields(q)[2], err)
		}
	}
	return nil
}

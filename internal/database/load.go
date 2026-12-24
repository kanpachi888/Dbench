package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Load streams one table at a time. Bound parameters never exceed SQL Server's
// 2100 parameter limit or Oracle's 999 combined INSERT ALL columns.
func Load(ctx context.Context, db *sql.DB, d Dialect, table string, columns int, generate func(add func(...any) error) error) error {
	batch := min(100, 2000/columns)
	if d == Oracle {
		batch = min(batch, 900/columns)
	}
	args := make([]any, 0, columns*batch)
	full := insert(d, table, columns, batch)
	flush := func() error {
		if len(args) == 0 {
			return nil
		}
		q := full
		if len(args) < cap(args) {
			q = insert(d, table, columns, len(args)/columns)
		}
		_, err := db.ExecContext(ctx, q, args...)
		args = args[:0]
		return err
	}
	err := generate(func(row ...any) error {
		if len(row) != columns {
			return fmt.Errorf("expected %d columns, got %d", columns, len(row))
		}
		args = append(args, row...)
		if len(args) == cap(args) {
			return flush()
		}
		return nil
	})
	if err == nil {
		err = flush()
	}
	if err != nil {
		return fmt.Errorf("loading %s: %w", table, err)
	}
	return nil
}

func insert(d Dialect, table string, columns, n int) string {
	var b strings.Builder
	if d == Oracle {
		b.WriteString("INSERT ALL")
	} else {
		b.WriteString("INSERT INTO " + table + " VALUES ")
	}
	for i := range n {
		if d == Oracle {
			b.WriteString(" INTO " + table + " VALUES ")
		} else if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('(')
		for j := range columns {
			if j > 0 {
				b.WriteByte(',')
			}
			b.WriteString(d.Param(i*columns + j + 1))
		}
		b.WriteByte(')')
	}
	if d == Oracle {
		b.WriteString(" SELECT 1 FROM dual")
	}
	return b.String()
}

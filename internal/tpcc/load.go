// Package tpcc implements a scaled, TPC-C-derived order-processing workload.
// Money is stored as integer cents. The data set is private to Dbench.
package tpcc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"

	"dbench/internal/database"
)

const districts = 10

type Size struct {
	Warehouses, Customers, Items int
}

func (s Size) Validate() error {
	if s.Warehouses < 1 || s.Warehouses > 10000 || s.Customers < 1 || s.Customers > 1_000_000 || s.Items < 15 || s.Items > 10_000_000 {
		return errors.New("need 1..10000 warehouses, 1..1000000 customers per district and 15..10000000 items")
	}
	return nil
}

var ddl = []string{
	"CREATE TABLE dbench_c_config (warehouses INT, customers INT, items INT)",
	"CREATE TABLE dbench_c_warehouse (w INT PRIMARY KEY, tax INT, ytd BIGINT)",
	"CREATE TABLE dbench_c_district (w INT, d INT, next_id INT, tax INT, ytd BIGINT, PRIMARY KEY(w,d))",
	"CREATE TABLE dbench_c_customer (w INT, d INT, c INT, discount INT, balance BIGINT, paid BIGINT, payments INT, deliveries INT, PRIMARY KEY(w,d,c))",
	"CREATE TABLE dbench_c_history (w INT, d INT, cw INT, cd INT, c INT, amount INT, paid_at BIGINT)",
	"CREATE TABLE dbench_c_item (i INT PRIMARY KEY, price INT)",
	"CREATE TABLE dbench_c_stock (w INT, i INT, qty INT, ytd BIGINT, orders_cnt INT, remote_cnt INT, PRIMARY KEY(w,i))",
	"CREATE TABLE dbench_c_orders (w INT, d INT, o INT, c INT, carrier INT, created_at BIGINT, PRIMARY KEY(w,d,o))",
	"CREATE INDEX dbench_c_customer_orders ON dbench_c_orders(w,d,c,o)",
	"CREATE TABLE dbench_c_pending (w INT, d INT, o INT, PRIMARY KEY(w,d,o))",
	"CREATE TABLE dbench_c_line (w INT, d INT, o INT, line_no INT, i INT, sw INT, qty INT, amount INT, delivered_at BIGINT, PRIMARY KEY(w,d,o,line_no))",
}

func Prepare(ctx context.Context, db *sql.DB, dialect database.Dialect, s Size) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if err := database.Create(ctx, db, dialect, ddl); err != nil {
		return err
	}
	r := rand.New(rand.NewPCG(42, 1))
	prices := make([]int, s.Items+1)
	// Keep one batch in memory at a time, even with a full-size warehouse.
	type table struct {
		name     string
		cols     int
		generate func(add func(...any) error) error
	}
	tables := []table{
		{"item", 2, func(add func(...any) error) error {
			for i := 1; i <= s.Items; i++ {
				prices[i] = 100 + r.IntN(9901)
				if err := add(i, prices[i]); err != nil {
					return err
				}
			}
			return nil
		}},
		{"warehouse", 3, func(add func(...any) error) error {
			for w := 1; w <= s.Warehouses; w++ {
				if err := add(w, r.IntN(2001), s.Customers*districts*1000); err != nil {
					return err
				}
			}
			return nil
		}},
		{"stock", 6, func(add func(...any) error) error {
			for w := 1; w <= s.Warehouses; w++ {
				for i := 1; i <= s.Items; i++ {
					if err := add(w, i, 10+r.IntN(91), 0, 0, 0); err != nil {
						return err
					}
				}
			}
			return nil
		}},
	}
	for _, t := range tables {
		if err := database.Load(ctx, db, dialect, "dbench_c_"+t.name, t.cols, t.generate); err != nil {
			return err
		}
	}

	type generator func(w, d, id int) []any
	load := func(name string, cols, count int, gen generator) error {
		return database.Load(ctx, db, dialect, "dbench_c_"+name, cols, func(add func(...any) error) error {
			for w := 1; w <= s.Warehouses; w++ {
				for d := 1; d <= districts; d++ {
					for id := 1; id <= count; id++ {
						if err := add(gen(w, d, id)...); err != nil {
							return err
						}
					}
				}
			}
			return nil
		})
	}
	delivered := s.Customers * 7 / 10
	const initial = 1704067200000
	if err := load("district", 5, 1, func(w, d, _ int) []any {
		return []any{w, d, s.Customers + 1, r.IntN(2001), s.Customers * 1000}
	}); err != nil {
		return err
	}
	if err := load("customer", 8, s.Customers, func(w, d, c int) []any {
		return []any{w, d, c, r.IntN(5001), -1000, 1000, 1, 0}
	}); err != nil {
		return err
	}
	if err := load("history", 7, s.Customers, func(w, d, c int) []any {
		return []any{w, d, w, d, c, 1000, initial}
	}); err != nil {
		return err
	}
	if err := load("orders", 6, s.Customers, func(w, d, o int) []any {
		carrier := 0
		if o <= delivered {
			carrier = r.IntN(10) + 1
		}
		return []any{w, d, o, o, carrier, initial}
	}); err != nil {
		return err
	}
	if err := load("pending", 3, s.Customers-delivered, func(w, d, n int) []any {
		return []any{w, d, n + delivered}
	}); err != nil {
		return err
	}
	if err := load("line", 9, s.Customers*10, func(w, d, n int) []any {
		o, line := (n-1)/10+1, (n-1)%10+1
		i := 1 + r.IntN(s.Items)
		amount, ts := 5*prices[i], int64(0)
		if o <= delivered {
			amount, ts = 0, initial
		}
		return []any{w, d, o, line, i, w, 5, amount, ts}
	}); err != nil {
		return err
	}
	// Write the completion marker last so a failed load cannot be benchmarked.
	_, err := db.ExecContext(ctx, dialect.Bind("INSERT INTO dbench_c_config VALUES (?,?,?)"), s.Warehouses, s.Customers, s.Items)
	return err
}

func ReadSize(ctx context.Context, db *sql.DB) (Size, error) {
	var s Size
	err := db.QueryRowContext(ctx, "SELECT warehouses,customers,items FROM dbench_c_config").Scan(&s.Warehouses, &s.Customers, &s.Items)
	if err != nil {
		return s, fmt.Errorf("run prepare -workload tpcc in an empty schema first: %w", err)
	}
	return s, s.Validate()
}

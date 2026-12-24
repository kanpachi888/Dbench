package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"dbench/internal/bench"
	"dbench/internal/database"
	"dbench/internal/tpch"
)

// Only run on a disposable database. scripts/integration.sh creates one.
func TestLive(t *testing.T) {
	engine := os.Getenv("DBENCH_TEST_DB")
	if engine == "" || os.Getenv("DBENCH_TEST_CONTAINER") == "" {
		t.Skip("use scripts/integration.sh")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	var connectionArgs []string
	execCLI := func(cmd string, args ...string) (string, error) {
		var out, log bytes.Buffer
		base := append([]string{cmd, "-db", engine}, connectionArgs...)
		err := run(ctx, append(base, args...), &out, &log)
		if err != nil {
			return out.String(), fmt.Errorf("%w: %s", err, log.String())
		}
		return out.String(), nil
	}
	prepare := func(t *testing.T, args ...string) {
		t.Helper()
		if _, err := execCLI("prepare", args...); err != nil {
			t.Fatal(err)
		}
	}
	measure := func(t *testing.T, count int, args ...string) bench.Report {
		t.Helper()
		base := []string{"-workers", "3", "-json", "-n", strconv.Itoa(count)}
		out, err := execCLI("run", append(base, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		var r bench.Report
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		if r.Total.Success+r.Total.Rollbacks != int64(count) || r.Total.Failed != 0 {
			t.Fatal(r.Total)
		}
		for _, op := range r.Operations {
			if op.Success == 0 {
				t.Errorf("%s never succeeded", op.Name)
			}
		}
		t.Logf("%s: %d succeeded, %d expected rollbacks, %d errors", args, r.Total.Success, r.Total.Rollbacks, r.Total.Failed)
		return r
	}
	d, err := database.Parse(engine)
	if err != nil {
		t.Fatal(err)
	}
	fields := database.Connection{
		Host: os.Getenv("DBENCH_HOST"), Port: os.Getenv("DBENCH_PORT"),
		User: os.Getenv("DBENCH_USER"), Password: os.Getenv("DBENCH_PASSWORD"),
		Database: os.Getenv("DBENCH_DATABASE"),
	}
	testDSN, err := fields.DSN(d)
	if err != nil {
		t.Fatal(err)
	}
	db, err := d.Open(ctx, testDSN, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	number := func(t *testing.T, query string) int64 {
		t.Helper()
		var n int64
		if err := db.QueryRowContext(ctx, query).Scan(&n); err != nil {
			t.Fatal(query, err)
		}
		return n
	}

	t.Run("orders", func(t *testing.T) {
		prepare(t, "-workload", "tpcc", "-warehouses", "2", "-customers", "10", "-items", "100")
		if _, err := execCLI("prepare", "-workload", "tpcc"); err == nil {
			t.Fatal("overwrote existing tables")
		}
		r := measure(t, 200, "-workload", "tpcc")
		if number(t, "SELECT COUNT(*) FROM dbench_c_orders") != 200+r.Operations[0].Success {
			t.Error("order count")
		}
		if number(t, "SELECT COUNT(*) FROM dbench_c_history") != 200+r.Operations[1].Success {
			t.Error("history count")
		}
		if number(t, "SELECT SUM(ytd) FROM dbench_c_warehouse") != number(t, "SELECT SUM(amount) FROM dbench_c_history") ||
			number(t, "SELECT SUM(ytd) FROM dbench_c_district") != number(t, "SELECT SUM(paid) FROM dbench_c_customer") {
			t.Error("payments out of balance")
		}
		if number(t, "SELECT COUNT(*) FROM dbench_c_district a WHERE a.next_id<>(SELECT MAX(b.o)+1 FROM dbench_c_orders b WHERE a.w=b.w AND a.d=b.d)") != 0 {
			t.Error("order sequence")
		}
		if number(t, "SELECT COUNT(*) FROM dbench_c_pending") != number(t, "SELECT COUNT(*) FROM dbench_c_orders WHERE carrier=0") {
			t.Error("pending deliveries")
		}
		for _, name := range []string{"mix.yaml", "stock.sql", "price.json"} {
			measure(t, 40, "-script", filepath.Join("..", "..", "examples", name))
		}
		path := filepath.Join(t.TempDir(), "atomic.yaml")
		body := `operations:
  - name: atomic
    transaction: true
    steps:
      - exec: UPDATE dbench_c_item SET price=price+1 WHERE i=1
      - query: SELECT x FROM dbench_c_missing
`
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		query := "SELECT price FROM dbench_c_item WHERE i=1"
		before := number(t, query)
		if _, err := execCLI("run", "-script", path, "-n", "1"); err == nil || before != number(t, query) {
			t.Fatal("failed step did not roll back")
		}
	})
	t.Run("warmup", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, "CREATE TABLE dbench_test_seq (id INT PRIMARY KEY, a INT, b INT)"); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "sequence.sql")
		body := "-- dbench:exec\nINSERT INTO dbench_test_seq VALUES ({{seq}},{{worker}},{{worker}})"
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		measure(t, 12, "-script", path, "-warmup", "100ms")
		n := number(t, "SELECT COUNT(*) FROM dbench_test_seq")
		if n <= 12 || number(t, "SELECT MAX(id) FROM dbench_test_seq") != n ||
			number(t, "SELECT COUNT(*) FROM dbench_test_seq WHERE a<>b OR a<1 OR a>3") != 0 {
			t.Fatal("unexpected sequence or worker IDs")
		}
	})
	t.Run("analytics", func(t *testing.T) {
		prepare(t, "-workload", "tpch", "-orders", "400")
		if number(t, "SELECT COUNT(*) FROM dbench_h_orders") != 400 {
			t.Fatal("missing orders")
		}
		r := measure(t, 22, "-workload", "tpch")
		if len(r.Operations) != 22 {
			t.Error("expected 22 queries")
		}
		measure(t, 6, "-workload", "tpch", "-queries", "1,6,14")

		// Q6 validation constants (clause 2.4.6). Only the first two
		// rows should contribute, for an increase of 5 + 7.
		q, err := tpch.Query(d, 6)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		revenue := func() float64 {
			var amount float64
			if err := tx.QueryRowContext(ctx, q).Scan(&amount); err != nil {
				t.Fatal(err)
			}
			return amount
		}
		before := revenue()
		for i, row := range []struct {
			day      string
			discount float64
			qty      int
		}{
			{"1994-01-01", 0.05, 23}, {"1994-12-31", 0.07, 1}, {"1995-01-01", 0.06, 1},
			{"1993-12-31", 0.06, 1}, {"1994-06-01", 0.08, 1}, {"1994-06-01", 0.06, 24},
		} {
			day, err := time.Parse(time.DateOnly, row.day)
			if err != nil {
				t.Fatal(err)
			}
			insert := "INSERT INTO dbench_h_lineitem (l_orderkey,l_linenumber,l_shipdate,l_discount,l_quantity,l_extendedprice) VALUES (401,?,?,?,?,100)"
			if _, err := tx.ExecContext(ctx, d.Bind(insert), i+1, day, row.discount, row.qty); err != nil {
				t.Fatal(err)
			}
		}
		if delta := revenue() - before; math.Abs(delta-12) > 0.0001 {
			t.Fatalf("Q06 revenue delta = %v, expected 12", delta)
		}
	})
	if d == database.Postgres {
		t.Run("tbl-import", func(t *testing.T) {
			// Use another schema so the sample data and its indexes stay intact.
			if _, err := db.ExecContext(ctx, "CREATE SCHEMA dbench_import"); err != nil {
				t.Fatal(err)
			}
			dsn, err := url.Parse(testDSN)
			if err != nil {
				t.Fatal(err)
			}
			params := dsn.Query()
			params.Set("search_path", "dbench_import")
			dsn.RawQuery = params.Encode()
			t.Setenv("DBENCH_TEST_DSN", dsn.String())
			connectionArgs = []string{"-dsn-env", "DBENCH_TEST_DSN"}
			dir := t.TempDir()
			for name, row := range map[string]string{
				"region":   "0|AFRICA|comment",
				"nation":   "0|ALGERIA|0|comment",
				"supplier": "1|Vendor|Street|0|10-101-555-1234|3.45|comment",
				"customer": "1|Buyer|Street|0|10-101-555-1234|-1.23|BUILDING|comment",
				"part":     "1|green|Factory|Brand#12|PROMO BRASS|15|SM BOX|10.00|comment",
				"partsupp": "1|1|50|8.00|comment",
				"orders":   "1|1|F|94.00|1994-01-01|1-URGENT|Clerk#000000001|0|comment",
				"lineitem": "1|1|1|1|10.00|100.00|0.06|0.00|R|F|1994-03-01|1994-03-02|1994-03-03|DELIVER IN PERSON|AIR|comment",
			} {
				if err := os.WriteFile(filepath.Join(dir, name+".tbl"), []byte(row+"|\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			prepare(t, "-workload", "tpch", "-tbl-dir", dir)
			measure(t, 22, "-workload", "tpch")
			if got := number(t, "SELECT CAST(SUM(l_extendedprice*l_discount) AS INT) FROM dbench_import.dbench_h_lineitem"); got != 6 {
				t.Fatalf("imported value %d, want 6", got)
			}
		})
	}
}

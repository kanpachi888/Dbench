package tpch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbench/internal/database"
)

func TestQuerySet(t *testing.T) {
	for _, d := range []database.Dialect{database.MySQL, database.SQLServer, database.Postgres, database.Oracle} {
		p, err := Plan(nil, d, "")
		if err != nil || len(p.Operations) != 22 || !p.Sequential {
			t.Fatal(d, p, err)
		}
		for i, op := range p.Operations {
			if op.Name != fmt.Sprintf("Q%02d", i+1) {
				t.Errorf("index %d, name %s", i, op.Name)
			}
		}
	}
	for _, bad := range []string{"0", "23", "1,1", "foo", "1,"} {
		if _, err := Plan(nil, database.Oracle, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	const src = "SELECT YEAR(l.l_shipdate) FROM t WHERE d=CAST('1994-01-01' AS DATE)"
	if got := render(database.Oracle, 2, src); got != "SELECT EXTRACT(YEAR FROM l.l_shipdate) FROM t WHERE d=DATE '1994-01-01' FETCH FIRST 100 ROWS ONLY" {
		t.Fatal(got)
	}
	if !strings.HasPrefix(render(database.SQLServer, 3, src), "SELECT TOP (10) ") {
		t.Fatal("missing TOP")
	}
}

func TestImport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orders.tbl")
	input := "1|3|O|100.05|1996-01-02|5-LOW|Clerk#000000001|0|sample comment|\r\n"
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	var rows int
	err := importFile(path, tables[6].types(), func(row ...any) error {
		rows++
		if row[0] != int64(1) || row[3] != 100.05 || row[4].(time.Time).Day() != 2 || row[8] != "sample comment" {
			t.Fatal(row)
		}
		return nil
	})
	if err != nil || rows != 1 {
		t.Fatal(rows, err)
	}
	if err := importFile(path, tables[4].types(), func(...any) error { return nil }); err == nil {
		t.Error("expected wrong numeric field")
	}
	if err := importFile(path, tables[0].types(), func(...any) error { return nil }); err == nil {
		t.Error("expected wrong column count")
	}
}

func TestSampleData(t *testing.T) {
	for _, tt := range tables {
		n := 0
		err := generate(tt.name, 100, func(row ...any) error {
			if len(row) != len(tt.types()) {
				t.Fatalf("%s: %v", tt.name, row)
			}
			n++
			return nil
		})
		if err != nil || n == 0 {
			t.Fatal(tt.name, err)
		}
	}
}

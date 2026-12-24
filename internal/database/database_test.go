package database

import (
	"strings"
	"testing"
)

func TestDialects(t *testing.T) {
	for _, tc := range []struct{ driver, query, insert string }{
		{"pg", "x=$1 AND y=$2", "INSERT INTO t VALUES ($1,$2),($3,$4)"},
		{"mysql", "x=? AND y=?", "INSERT INTO t VALUES (?,?),(?,?)"},
		{"mssql", "x=@p1 AND y=@p2", "INSERT INTO t VALUES (@p1,@p2),(@p3,@p4)"},
		{"oracle", "x=:1 AND y=:2", "INSERT ALL INTO t VALUES (:1,:2) INTO t VALUES (:3,:4) SELECT 1 FROM dual"},
	} {
		d, err := Parse(tc.driver)
		if err != nil || d.Bind("x=? AND y=?") != tc.query || insert(d, "t", 2, 2) != tc.insert {
			t.Error(tc, err)
		}
	}
	if _, err := Parse("unknown"); err == nil {
		t.Error("accepted unknown db")
	}
	if _, err := Postgres.Open(t.Context(), "postgres://secret:b%xx@localhost/db", 1); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("dsn exposed: %v", err)
	}
}

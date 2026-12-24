package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"dbench/internal/database"
)

func TestConnectionSources(t *testing.T) {
	for _, key := range []string{"DBENCH_HOST", "DBENCH_PORT", "DBENCH_USER", "DBENCH_PASSWORD", "DBENCH_DATABASE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DBENCH_DSN", "legacy")
	t.Setenv("CUSTOM_DSN", "advanced")
	resolve := func(command string, args ...string) string {
		t.Helper()
		o, err := parse(command, append([]string{"-db", "pg", "-workload", "tpcc"}, args...), io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		dsn, err := o.connection.dsn(database.Postgres)
		if err != nil {
			t.Fatal(err)
		}
		return dsn
	}
	if resolve("run") != "legacy" {
		t.Fatal("lost legacy DSN")
	}
	t.Setenv("DBENCH_HOST", "test.local")
	t.Setenv("DBENCH_PORT", "5000")
	t.Setenv("DBENCH_USER", "fromenv")
	t.Setenv("DBENCH_PASSWORD", "secret")
	t.Setenv("DBENCH_DATABASE", "envdb")
	for _, cmd := range []string{"prepare", "run"} {
		if resolve(cmd) != "postgres://fromenv:secret@test.local:5000/envdb" {
			t.Fatal("environment fields did not take precedence over legacy DSN")
		}
		if resolve(cmd, "-host", "other.local", "-user", "fromflag", "-database", "otherdb", "-port", "5001") != "postgres://fromflag:secret@other.local:5001/otherdb" {
			t.Fatal("field override failed")
		}
		if resolve(cmd, "-password", "override") != "postgres://fromenv:override@test.local:5000/envdb" {
			t.Fatal("password override failed")
		}
		if resolve(cmd, "-dsn-env", "CUSTOM_DSN") != "advanced" {
			t.Fatal("explicit DSN not used")
		}
	}
	for _, flags := range []string{"-user x -dsn-env CUSTOM_DSN", "-dsn-env MISSING_DBENCH_TEST_DSN", "-port -1", "-database="} {
		o, err := parse("run", strings.Fields("-db pg -workload tpcc "+flags), io.Discard)
		if err == nil {
			_, err = o.connection.dsn(database.Postgres)
		}
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected safe error for %s", flags)
		}
	}
}

func TestHelpDoesNotExposePassword(t *testing.T) {
	t.Setenv("DBENCH_PASSWORD", "never-print-this")
	var log bytes.Buffer
	_, _ = parse("run", []string{"-password", "never-print-this-either", "-h"}, &log)
	if !strings.Contains(log.String(), "DBENCH_PASSWORD") || strings.Contains(log.String(), "never-print-this") {
		t.Fatal("unexpected password help")
	}
}

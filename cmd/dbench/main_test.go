package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"dbench/internal/bench"
)

func TestOptions(t *testing.T) {
	for _, args := range []string{
		"-db pg", "-db pg -workload tpcc -script a.sql",
		"-db pg -workload tpch -n 1 -duration 1s",
		"-db pg -workload tpch -n 0",
		"-db pg -workload tpch -workers 0",
		"-db pg -workload tpcc -queries 1",
		"-db pg -workload tpcc -timeout 0s",
	} {
		if _, err := parse("run", strings.Fields(args), io.Discard); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	o, err := parse("run", strings.Fields("-db pg -workload tpch -n 22"), io.Discard)
	if err != nil || o.Duration != 0 || o.Count != 22 {
		t.Fatal(o, err)
	}
}

func TestOfflineCheck(t *testing.T) {
	t.Setenv("DBENCH_DSN", "")
	var out bytes.Buffer
	if err := run(t.Context(), strings.Fields("check -db mysql -workload tpch -queries 6,1"), &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "Q06\nQ01\n") {
		t.Fatal(out.String())
	}
}

func TestTextReport(t *testing.T) {
	var out bytes.Buffer
	r := bench.Report{Seconds: 1, Total: bench.Stats{Success: 1, PerSec: 1}}
	if err := writeReport(&out, options{engine: "oracle"}, "script", r); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"TOTAL", "p95_ms", "oracle", "ok/s", "expected_rb"} {
		if !strings.Contains(out.String(), v) {
			t.Error(out.String())
		}
	}
}

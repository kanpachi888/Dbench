package tpch

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"dbench/internal/bench"
	"dbench/internal/database"
)

//go:embed queries.sql
var queries string

var texts = strings.Split(strings.TrimSpace(queries), "-- Q")[1:]
var year = regexp.MustCompile(`YEAR\(([a-z_.]+)\)`)
var date = regexp.MustCompile(`CAST\(('\d{4}-\d{2}-\d{2}') AS DATE\)`)
var limits = map[int]int{2: 100, 3: 10, 10: 20, 18: 100, 21: 100}

func render(d database.Dialect, n int, q string) string {
	if d == database.Postgres || d == database.Oracle {
		q = year.ReplaceAllString(q, "EXTRACT(YEAR FROM $1)")
		q = strings.ReplaceAll(q, "SUBSTRING(", "SUBSTR(")
	}
	if d == database.Oracle {
		q = date.ReplaceAllString(q, "DATE $1")
	}
	if top, ok := limits[n]; ok {
		switch d {
		case database.SQLServer:
			q = fmt.Sprintf("SELECT TOP (%d) %s", top, strings.TrimPrefix(q, "SELECT "))
		case database.Oracle:
			q += fmt.Sprintf(" FETCH FIRST %d ROWS ONLY", top)
		default:
			q += fmt.Sprintf(" LIMIT %d", top)
		}
	}
	return q
}

// Query returns the same SQL used in a timed run, for result validation.
func Query(d database.Dialect, n int) (string, error) {
	if n < 1 || n > len(texts) {
		return "", fmt.Errorf("query number %d out of range", n)
	}
	id, body, ok := strings.Cut(texts[n-1], "\n")
	if !ok || strings.TrimSpace(id) != fmt.Sprintf("%02d", n) || strings.TrimSpace(body) == "" {
		return "", fmt.Errorf("missing query Q%02d", n)
	}
	return render(d, n, strings.TrimSpace(body)), nil
}

func Plan(db *sql.DB, d database.Dialect, selection string) (bench.Plan, error) {
	ids := []int{}
	if selection == "" {
		for i := range texts {
			ids = append(ids, i+1)
		}
	} else {
		seen := map[int]bool{}
		for _, v := range strings.Split(selection, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < 1 || n > len(texts) || seen[n] {
				return bench.Plan{}, fmt.Errorf("invalid or repeated query %q, use 1..22", v)
			}
			seen[n] = true
			ids = append(ids, n)
		}
	}
	plan := bench.Plan{Sequential: true}
	for _, n := range ids {
		q, err := Query(d, n)
		if err != nil {
			return bench.Plan{}, err
		}
		plan.Operations = append(plan.Operations, bench.Operation{Name: fmt.Sprintf("Q%02d", n), Weight: 1, Run: func(ctx context.Context, _ *bench.Worker) error {
			return database.Read(ctx, db, q)
		}})
	}
	return plan, nil
}

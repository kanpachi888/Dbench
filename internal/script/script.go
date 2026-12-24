// Package script compiles user scenarios to parameterized operations.
package script

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"dbench/internal/bench"
	"dbench/internal/database"
	"go.yaml.in/yaml/v3"
)

type file struct {
	Operations []operation `yaml:"operations"`
}

type operation struct {
	Name        string            `yaml:"name"`
	Weight      *int              `yaml:"weight"`
	Transaction bool              `yaml:"transaction"`
	Vars        map[string]bounds `yaml:"vars"`
	Steps       []step            `yaml:"steps"`
}

type bounds struct {
	Min int32 `yaml:"min"`
	Max int32 `yaml:"max"`
}

type step struct {
	Query string `yaml:"query"`
	Exec  string `yaml:"exec"`
}

type statement struct {
	sql    string
	query  bool
	params []string
}

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)
var placeholder = regexp.MustCompile(`\{\{([a-zA-Z_][a-zA-Z_0-9]*)\}\}`)

// SQL files can contain procedural blocks. Split only at explicit directives,
// never on semicolons, which also appear inside blocks and string literals.
func sqlFile(src string) (file, error) {
	op := operation{Name: "script"}
	exec, explicit := false, false
	var lines []string
	flush := func() error {
		q := strings.TrimSpace(strings.Join(lines, "\n"))
		lines = nil
		if q == "" {
			if explicit {
				return errors.New("empty SQL step")
			}
			return nil
		}
		if exec {
			op.Steps = append(op.Steps, step{Exec: q})
		} else {
			op.Steps = append(op.Steps, step{Query: q})
		}
		return nil
	}
	for _, line := range strings.Split(src, "\n") {
		marker := strings.TrimSpace(line)
		if strings.HasPrefix(marker, "-- dbench:") {
			if marker != "-- dbench:exec" && marker != "-- dbench:query" {
				return file{}, fmt.Errorf("unknown SQL directive %q", marker)
			}
			if err := flush(); err != nil {
				return file{}, err
			}
			exec, explicit = marker == "-- dbench:exec", true
			continue
		}
		lines = append(lines, line)
	}
	if err := flush(); err != nil {
		return file{}, err
	}
	return file{Operations: []operation{op}}, nil
}

func Load(path string, d database.Dialect, db *sql.DB) (bench.Plan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return bench.Plan{}, err
	}
	src := strings.TrimPrefix(string(data), "\ufeff")
	var f file
	switch strings.ToLower(filepath.Ext(path)) {
	case ".sql":
		f, err = sqlFile(src)
	case ".yaml", ".yml", ".json":
		dec := yaml.NewDecoder(strings.NewReader(src))
		dec.KnownFields(true)
		err = dec.Decode(&f)
		if err == nil && dec.Decode(new(any)) != io.EOF {
			err = errors.New("expected a single YAML or JSON document")
		}
	default:
		err = errors.New("use a .sql, .yaml, .yml or .json file")
	}
	if err != nil {
		return bench.Plan{}, err
	}
	if len(f.Operations) == 0 {
		return bench.Plan{}, errors.New("missing operations")
	}
	var plan bench.Plan
	seen := map[string]bool{}
	for _, op := range f.Operations {
		if strings.TrimSpace(op.Name) == "" || seen[op.Name] {
			return bench.Plan{}, fmt.Errorf("missing or duplicate operation name %q", op.Name)
		}
		seen[op.Name] = true
		compiled, err := op.compile(d, db)
		if err != nil {
			return bench.Plan{}, fmt.Errorf("%s: %w", op.Name, err)
		}
		plan.Operations = append(plan.Operations, compiled)
	}
	return plan, nil
}

func (op operation) compile(d database.Dialect, db *sql.DB) (bench.Operation, error) {
	out := bench.Operation{Name: op.Name, Weight: 1}
	if op.Weight != nil {
		out.Weight = *op.Weight
	}
	if out.Weight < 1 || out.Weight > 1_000_000 {
		return out, errors.New("weight must be 1..1000000")
	}
	if len(op.Steps) == 0 {
		return out, errors.New("missing steps")
	}
	for k, b := range op.Vars {
		if !identifier.MatchString(k) || k == "worker" || k == "seq" || b.Min > b.Max {
			return out, fmt.Errorf("invalid variable %q", k)
		}
	}
	var statements []statement
	for i, s := range op.Steps {
		query, exec := strings.TrimSpace(s.Query), strings.TrimSpace(s.Exec)
		if (query == "") == (exec == "") {
			return out, fmt.Errorf("step %d needs either query or exec", i+1)
		}
		st := statement{query: query != ""}
		st.sql = placeholder.ReplaceAllStringFunc(query+exec, func(match string) string {
			st.params = append(st.params, match[2:len(match)-2])
			return d.Param(len(st.params))
		})
		if strings.Contains(st.sql, "{{") || strings.Contains(st.sql, "}}") {
			return out, fmt.Errorf("invalid placeholder in step %d", i+1)
		}
		for _, name := range st.params {
			if _, ok := op.Vars[name]; !ok && name != "worker" && name != "seq" {
				return out, fmt.Errorf("unknown variable %q", name)
			}
		}
		statements = append(statements, st)
	}
	out.Run = func(ctx context.Context, w *bench.Worker) error {
		values := map[string]int64{"worker": int64(w.ID), "seq": w.Sequence}
		run := func(ex database.Executor) error {
			for i, st := range statements {
				args := make([]any, len(st.params))
				for j, k := range st.params {
					v, ok := values[k]
					if !ok {
						b := op.Vars[k]
						v = int64(b.Min) + w.Rand.Int64N(int64(b.Max)-int64(b.Min)+1)
						values[k] = v
					}
					args[j] = v
				}
				var err error
				if st.query {
					err = database.Read(ctx, ex, st.sql, args...)
				} else {
					_, err = ex.ExecContext(ctx, st.sql, args...)
				}
				if err != nil {
					return fmt.Errorf("step %d: %w", i+1, err)
				}
			}
			return nil
		}
		if op.Transaction {
			return database.Transaction(ctx, db, func(tx *sql.Tx) error { return run(tx) })
		}
		return run(db)
	}
	return out, nil
}

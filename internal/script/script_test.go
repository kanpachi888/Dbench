package script

import (
	"os"
	"path/filepath"
	"testing"

	"dbench/internal/database"
)

func TestSQLStatements(t *testing.T) {
	f, err := sqlFile("-- dbench:exec\nBEGIN a(); b(); END;\n-- dbench:query\nSELECT ';' FROM dual")
	if err != nil {
		t.Fatal(err)
	}
	steps := f.Operations[0].Steps
	if len(steps) != 2 || steps[0].Exec != "BEGIN a(); b(); END;" || steps[1].Query != "SELECT ';' FROM dual" {
		t.Fatal(steps)
	}
}

func TestRejectBadScript(t *testing.T) {
	for _, src := range []string{
		"operations: []",
		"operations: [{name: a, typo: 1, steps: [{query: select}]}]",
		"operations: [{name: a, weight: 0, steps: [{query: select}]}]",
		"operations: [{name: a, steps: [{exec: abc, query: def}]}]",
		"operations: [{name: a, steps: [{query: 'SELECT {{missing}}'}]}]",
		"operations: [{name: a, vars: {x: {min: 2, max: 1}}, steps: [{query: select}]}]",
		"operations: [{name: a, steps: [{query: select}]}, {name: a, steps: [{query: select}]}]",
		"operations: [{name: a, steps: [{query: select}]}]\n---\nx: y",
	} {
		path := filepath.Join(t.TempDir(), "test.yaml")
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path, database.Postgres, nil); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

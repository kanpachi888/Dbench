// Package tpch implements analytical workloads derived from TPC-H.
package tpch

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dbench/internal/database"
)

type table struct {
	name, columns, key string
}

// Column order matches unpartitioned DBGEN .tbl files.
var tables = []table{
	{"region", "r_regionkey BIGINT,r_name VARCHAR(25),r_comment VARCHAR(152)", "r_regionkey"},
	{"nation", "n_nationkey BIGINT,n_name VARCHAR(25),n_regionkey BIGINT,n_comment VARCHAR(152)", "n_nationkey"},
	{"supplier", `s_suppkey BIGINT,s_name VARCHAR(25),s_address VARCHAR(40),s_nationkey BIGINT,
		s_phone VARCHAR(15),s_acctbal DECIMAL(15,2),s_comment VARCHAR(101)`, "s_suppkey"},
	{"customer", `c_custkey BIGINT,c_name VARCHAR(25),c_address VARCHAR(40),c_nationkey BIGINT,
		c_phone VARCHAR(15),c_acctbal DECIMAL(15,2),c_mktsegment VARCHAR(10),c_comment VARCHAR(117)`, "c_custkey"},
	{"part", `p_partkey BIGINT,p_name VARCHAR(55),p_mfgr VARCHAR(25),p_brand VARCHAR(10),p_type VARCHAR(25),
		p_size INT,p_container VARCHAR(10),p_retailprice DECIMAL(15,2),p_comment VARCHAR(23)`, "p_partkey"},
	{"partsupp", `ps_partkey BIGINT,ps_suppkey BIGINT,ps_availqty INT,ps_supplycost DECIMAL(15,2),
		ps_comment VARCHAR(199)`, "ps_partkey,ps_suppkey"},
	{"orders", `o_orderkey BIGINT,o_custkey BIGINT,o_orderstatus VARCHAR(1),o_totalprice DECIMAL(15,2),
		o_orderdate DATE,o_orderpriority VARCHAR(15),o_clerk VARCHAR(15),o_shippriority INT,o_comment VARCHAR(79)`, "o_orderkey"},
	{"lineitem", `l_orderkey BIGINT,l_partkey BIGINT,l_suppkey BIGINT,l_linenumber INT,l_quantity DECIMAL(15,2),
		l_extendedprice DECIMAL(15,2),l_discount DECIMAL(15,2),l_tax DECIMAL(15,2),l_returnflag VARCHAR(1),
		l_linestatus VARCHAR(1),l_shipdate DATE,l_commitdate DATE,l_receiptdate DATE,l_shipinstruct VARCHAR(25),
		l_shipmode VARCHAR(10),l_comment VARCHAR(44)`, "l_orderkey,l_linenumber"},
}

func (t table) types() []string {
	defs := strings.Split(strings.ReplaceAll(t.columns, "DECIMAL(15,2)", "DECIMAL"), ",")
	for i, v := range defs {
		defs[i] = strings.Fields(v)[1]
	}
	return defs
}

func Prepare(ctx context.Context, db *sql.DB, d database.Dialect, orders int, dir string) error {
	if dir == "" && (orders < 1 || orders > 100_000_000) {
		return errors.New("-orders must be 1..100000000")
	}
	ddl := []string{"CREATE TABLE dbench_h_config (source_name VARCHAR(10))"}
	for _, t := range tables {
		if dir != "" {
			info, err := os.Stat(filepath.Join(dir, t.name+".tbl"))
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("need a non-empty %s.tbl", t.name)
			}
		}
		ddl = append(ddl, "CREATE TABLE dbench_h_"+t.name+" ("+t.columns+", PRIMARY KEY ("+t.key+"))")
	}
	if err := database.Create(ctx, db, d, ddl); err != nil {
		return err
	}
	for _, t := range tables {
		cols := t.types()
		err := database.Load(ctx, db, d, "dbench_h_"+t.name, len(cols), func(add func(...any) error) error {
			if dir != "" {
				return importFile(filepath.Join(dir, t.name+".tbl"), cols, add)
			}
			return generate(t.name, orders, add)
		})
		if err != nil {
			return err
		}
	}
	if err := database.Create(ctx, db, d, []string{
		"CREATE INDEX dbench_h_part_supply ON dbench_h_lineitem(l_partkey,l_suppkey)",
		"CREATE INDEX dbench_h_customer_orders ON dbench_h_orders(o_custkey)",
	}); err != nil {
		return err
	}
	source := "sample"
	if dir != "" {
		source = "tbl"
	}
	_, err := db.ExecContext(ctx, d.Bind("INSERT INTO dbench_h_config VALUES (?)"), source)
	return err
}

func Ready(ctx context.Context, db *sql.DB) error {
	var source string
	if err := db.QueryRowContext(ctx, "SELECT source_name FROM dbench_h_config").Scan(&source); err != nil {
		return fmt.Errorf("run prepare -workload tpch in an empty schema first: %w", err)
	}
	return nil
}

func importFile(path string, cols []string, add func(...any) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for line := 1; s.Scan(); line++ {
		fields := strings.Split(strings.TrimSuffix(s.Text(), "|"), "|")
		if len(fields) != len(cols) {
			return fmt.Errorf("line %d: expected %d fields, got %d", line, len(cols), len(fields))
		}
		row := make([]any, len(fields))
		for i, v := range fields {
			switch cols[i] {
			case "DATE":
				row[i], err = time.Parse(time.DateOnly, v)
			case "INT", "BIGINT":
				row[i], err = strconv.ParseInt(v, 10, 64)
			case "DECIMAL":
				row[i], err = strconv.ParseFloat(v, 64)
			default:
				row[i] = v
			}
			if err != nil {
				return fmt.Errorf("line %d field %d: %w", line, i+1, err)
			}
		}
		if err = add(row...); err != nil {
			return fmt.Errorf("batch ending on line %d: %w", line, err)
		}
	}
	return s.Err()
}

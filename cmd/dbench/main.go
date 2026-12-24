package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"dbench/internal/bench"
	"dbench/internal/database"
	"dbench/internal/script"
	"dbench/internal/tpcc"
	"dbench/internal/tpch"
)

const usage = `Dbench - SQL load testing
  dbench check   -db pg -script examples/mix.yaml
  dbench run     -db pg -host localhost -user bench -database bench -script examples/read.sql -n 1
  dbench prepare -db pg -workload tpcc
  dbench run     -db pg -workload tpcc -workers 4 -n 100
  dbench prepare -db pg -workload tpch -orders 2000
  dbench run     -db pg -workload tpch -n 22 -json

Set DBENCH_HOST, DBENCH_PORT, DBENCH_USER, DBENCH_PASSWORD and DBENCH_DATABASE
or pass the corresponding flags. Host and port have defaults.
Native DSNs are also supported via DBENCH_DSN. Use a dedicated test database.
Run dbench <command> -h for options. Built-ins are derived workloads only.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "dbench:", err)
		os.Exit(1)
	}
}

type options struct {
	bench.Options
	size                                            tpcc.Size
	orders                                          int
	connection                                      connectionOptions
	engine, workload, scriptPath, selection, tblDir string
	warmup                                          time.Duration
	json                                            bool
}

func parse(command string, args []string, log io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("dbench "+command, flag.ContinueOnError)
	fs.SetOutput(log)
	fs.StringVar(&o.engine, "db", "", "mysql | mssql | pg | oracle")
	if command != "check" {
		o.connection.register(fs)
	}
	fs.StringVar(&o.workload, "workload", "", "tpcc | tpch (derived workloads)")
	if command == "prepare" {
		fs.IntVar(&o.size.Warehouses, "warehouses", 1, "tpcc warehouses")
		fs.IntVar(&o.size.Customers, "customers", 100, "tpcc customers per district")
		fs.IntVar(&o.size.Items, "items", 1000, "tpcc item count")
		fs.IntVar(&o.orders, "orders", 2000, "tpch sample order count")
		fs.StringVar(&o.tblDir, "tbl-dir", "", "tpch DBGEN directory instead of sample data")
		o.Workers = 1
	} else {
		fs.StringVar(&o.scriptPath, "script", "", "path to a SQL, YAML or JSON file")
		fs.StringVar(&o.selection, "queries", "", "tpch query IDs to cycle through, e.g. 1,6,14")
	}
	if command == "run" {
		fs.IntVar(&o.Workers, "workers", 1, "concurrent workers and maximum open connections")
		fs.DurationVar(&o.Duration, "duration", 0, "time to admit work (default 10s unless -n is given)")
		fs.Int64Var(&o.Count, "n", 0, "total attempts across all workers instead of duration")
		fs.DurationVar(&o.Timeout, "timeout", 30*time.Second, "timeout per operation")
		fs.DurationVar(&o.Interval, "interval", 0, "progress interval on stderr (0 disables)")
		fs.DurationVar(&o.warmup, "warmup", 0, "additional unmeasured warmup time")
		fs.Uint64Var(&o.Seed, "seed", 1, "random seed")
		fs.BoolVar(&o.json, "json", false, "write a single JSON report to stdout")
	}
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["dsn-env"] && strings.TrimSpace(o.connection.dsnEnv) == "" {
		return o, errors.New("-dsn-env requires an environment variable name")
	}
	if (o.workload == "") == (o.scriptPath == "") {
		return o, errors.New("choose one -workload or -script")
	}
	if o.workload != "" && o.workload != "tpcc" && o.workload != "tpch" {
		return o, errors.New("-workload must be tpcc or tpch")
	}
	if o.workload != "tpch" && (set["orders"] || set["tbl-dir"] || set["queries"]) {
		return o, errors.New("-orders, -tbl-dir and -queries require tpch")
	}
	if o.workload != "tpcc" && (set["items"] || set["customers"] || set["warehouses"]) {
		return o, errors.New("-items, -customers and -warehouses require tpcc")
	}
	if set["orders"] && set["tbl-dir"] {
		return o, errors.New("choose either -orders or -tbl-dir")
	}
	if set["tbl-dir"] && strings.TrimSpace(o.tblDir) == "" {
		return o, errors.New("-tbl-dir cannot be empty")
	}
	if command == "run" {
		if !set["duration"] && !set["n"] {
			o.Duration = 10 * time.Second
		}
		if o.warmup < 0 {
			return o, errors.New("-warmup must be nonnegative")
		}
		if set["duration"] && set["n"] {
			return o, errors.New("choose either -duration or -n")
		}
		return o, o.Validate()
	}
	return o, nil
}

func run(ctx context.Context, args []string, out, log io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, err := fmt.Fprint(out, usage)
		return err
	}
	cmd := args[0]
	if cmd != "prepare" && cmd != "check" && cmd != "run" {
		return fmt.Errorf("unknown command %q, use prepare, check or run", cmd)
	}
	o, err := parse(cmd, args[1:], log)
	if err != nil {
		return err
	}
	d, err := database.Parse(o.engine)
	if err != nil {
		return err
	}
	var db *sql.DB
	if cmd != "check" {
		dsn, err := o.connection.dsn(d)
		if err != nil {
			return err
		}
		ping, cancel := context.WithTimeout(ctx, 15*time.Second)
		db, err = d.Open(ping, dsn, o.Workers)
		cancel()
		if err != nil {
			return err
		}
		defer db.Close()
	}
	if cmd == "prepare" {
		if o.workload == "tpcc" {
			err = tpcc.Prepare(ctx, db, d, o.size)
		} else {
			err = tpch.Prepare(ctx, db, d, o.orders, o.tblDir)
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Prepared %s derived workload on %s.\n", o.workload, o.engine)
		return err
	}
	var plan bench.Plan
	name := o.workload + "-derived"
	switch o.workload {
	case "tpcc":
		if db != nil {
			o.size, err = tpcc.ReadSize(ctx, db)
			if err != nil {
				return err
			}
		}
		plan = tpcc.Plan(db, d, o.size)
	case "tpch":
		plan, err = tpch.Plan(db, d, o.selection)
		if err == nil && db != nil {
			err = tpch.Ready(ctx, db)
		}
	default:
		name = "script"
		plan, err = script.Load(o.scriptPath, d, db)
	}
	if err != nil {
		return err
	}
	if cmd == "check" {
		for _, op := range plan.Operations {
			fmt.Fprintln(out, op.Name)
		}
		_, err = fmt.Fprintf(out, "OK: %d operations (offline, SQL not executed)\n", len(plan.Operations))
		return err
	}
	if o.warmup > 0 {
		warm := o.Options
		warm.Duration, warm.Count = o.warmup, 0
		warm.Seed ^= 1 << 63
		pre, err := bench.Run(ctx, plan, warm, log)
		if err != nil {
			return fmt.Errorf("warmup: %w", err)
		}
		o.SequenceOffset = pre.Total.Success + pre.Total.Rollbacks
	}
	report, runErr := bench.Run(ctx, plan, o.Options, log)
	if err := writeReport(out, o, name, report); err != nil {
		return err
	}
	return runErr
}

func writeReport(out io.Writer, o options, name string, r bench.Report) error {
	if o.json {
		return json.NewEncoder(out).Encode(struct {
			DB       string `json:"db"`
			Workload string `json:"workload"`
			Workers  int    `json:"workers"`
			Seed     uint64 `json:"seed"`
			bench.Report
		}{o.engine, name, o.Workers, o.Seed, r})
	}
	w := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintf(w, "%s  %s  workers=%d  elapsed=%.3fs  seed=%d\n", o.engine, name, o.Workers, r.Seconds, o.Seed)
	fmt.Fprintln(w, "operation\tok\terrors\texpected_rb\tok/s\tavg_ms\tp50_ms\tp95_ms\tp99_ms\tmax_ms")
	for _, s := range append(r.Operations, bench.Result{Name: "TOTAL", Stats: r.Total}) {
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%.2f\t%.3f\t%.3f\t%.3f\t%.3f\t%.3f\n", s.Name, s.Success, s.Failed, s.Rollbacks, s.PerSec, s.AvgMS, s.P50MS, s.P95MS, s.P99MS, s.MaxMS)
	}
	return w.Flush()
}

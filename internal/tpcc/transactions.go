package tpcc

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"sort"
	"time"

	"dbench/internal/bench"
	"dbench/internal/database"
)

type orderTx struct {
	ctx     context.Context
	tx      *sql.Tx
	dialect database.Dialect
	size    Size
	r       *rand.Rand
	w, d    int
}

func Plan(db *sql.DB, d database.Dialect, size Size) bench.Plan {
	var plan bench.Plan
	for _, op := range []struct {
		name   string
		weight int
		run    func(*orderTx) error
	}{
		{"New-Order", 45, (*orderTx).newOrder},
		{"Payment", 43, (*orderTx).payment},
		{"Order-Status", 4, (*orderTx).orderStatus},
		{"Delivery", 4, (*orderTx).delivery},
		{"Stock-Level", 4, (*orderTx).stockLevel},
	} {
		plan.Operations = append(plan.Operations, bench.Operation{Name: op.name, Weight: op.weight, Run: func(ctx context.Context, w *bench.Worker) error {
			return database.Transaction(ctx, db, func(tx *sql.Tx) error {
				t := orderTx{ctx, tx, d, size, w.Rand, 1 + w.Rand.IntN(size.Warehouses), 1 + w.Rand.IntN(districts)}
				return op.run(&t)
			})
		}})
	}
	return plan
}

func (t *orderTx) exec(q string, args ...any) error {
	_, err := t.tx.ExecContext(t.ctx, t.dialect.Bind(q), args...)
	return err
}
func (t *orderTx) row(q string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(t.ctx, t.dialect.Bind(q), args...)
}
func (t *orderTx) read(q string, args ...any) error {
	return database.Read(t.ctx, t.tx, t.dialect.Bind(q), args...)
}
func (t *orderTx) remote(percent int) int {
	if t.size.Warehouses == 1 || t.r.IntN(100) >= percent {
		return t.w
	}
	return (t.w+t.r.IntN(t.size.Warehouses-1))%t.size.Warehouses + 1
}

func (t *orderTx) newOrder() error {
	w, d, c := t.w, t.d, 1+t.r.IntN(t.size.Customers)
	if err := t.read("SELECT a.tax,b.discount FROM dbench_c_warehouse a JOIN dbench_c_customer b ON a.w=b.w WHERE a.w=? AND b.d=? AND b.c=?", w, d, c); err != nil {
		return err
	}
	// Increment before reading. The district write lock serializes order IDs.
	if err := t.exec("UPDATE dbench_c_district SET next_id=next_id+1 WHERE w=? AND d=?", w, d); err != nil {
		return err
	}
	var o, tax int
	if err := t.row("SELECT next_id-1,tax FROM dbench_c_district WHERE w=? AND d=?", w, d).Scan(&o, &tax); err != nil {
		return err
	}
	if err := t.exec("INSERT INTO dbench_c_orders VALUES (?,?,?,?,0,?)", w, d, o, c, time.Now().UnixMilli()); err != nil {
		return err
	}
	if err := t.exec("INSERT INTO dbench_c_pending VALUES (?,?,?)", w, d, o); err != nil {
		return err
	}
	// Lock stock in a consistent order across districts and supply warehouses.
	items := make([]int, 5+t.r.IntN(11))
	for i := range items {
		items[i] = 1 + t.r.IntN(t.size.Items)
	}
	sort.Ints(items)
	if t.r.IntN(100) == 0 {
		items[len(items)-1] = t.size.Items + 1
	}
	for idx, item := range items {
		var price int
		err := t.row("SELECT price FROM dbench_c_item WHERE i=?", item).Scan(&price)
		if errors.Is(err, sql.ErrNoRows) && item > t.size.Items {
			return bench.ErrRollback
		}
		if err != nil {
			return err
		}
		qty, sw := 1+t.r.IntN(10), t.remote(1)
		remote := 0
		if sw != w {
			remote = 1
		}
		if err := t.exec(`UPDATE dbench_c_stock SET qty=CASE WHEN qty>=? THEN qty-? ELSE qty+91-? END,
			ytd=ytd+?,orders_cnt=orders_cnt+1,remote_cnt=remote_cnt+? WHERE w=? AND i=?`, qty+10, qty, qty, qty, remote, sw, item); err != nil {
			return err
		}
		if err := t.exec("INSERT INTO dbench_c_line VALUES (?,?,?,?,?,?,?,?,0)", w, d, o, idx+1, item, sw, qty, price*qty); err != nil {
			return err
		}
	}
	return nil
}

func (t *orderTx) payment() error {
	w, d, amount := t.w, t.d, 100+t.r.IntN(499901)
	cw, cd, c := t.remote(15), d, 1+t.r.IntN(t.size.Customers)
	if cw != w {
		cd = 1 + t.r.IntN(districts)
	}
	if err := t.exec("UPDATE dbench_c_warehouse SET ytd=ytd+? WHERE w=?", amount, w); err != nil {
		return err
	}
	if err := t.exec("UPDATE dbench_c_district SET ytd=ytd+? WHERE w=? AND d=?", amount, w, d); err != nil {
		return err
	}
	if err := t.exec("UPDATE dbench_c_customer SET balance=balance-?, paid=paid+?, payments=payments+1 WHERE w=? AND d=? AND c=?", amount, amount, cw, cd, c); err != nil {
		return err
	}
	return t.exec("INSERT INTO dbench_c_history VALUES (?,?,?,?,?,?,?)", w, d, cw, cd, c, amount, time.Now().UnixMilli())
}

func (t *orderTx) orderStatus() error {
	w, d, c := t.w, t.d, 1+t.r.IntN(t.size.Customers)
	if err := t.read("SELECT balance FROM dbench_c_customer WHERE w=? AND d=? AND c=?", w, d, c); err != nil {
		return err
	}
	var o int
	if err := t.row("SELECT MAX(o) FROM dbench_c_orders WHERE w=? AND d=? AND c=?", w, d, c).Scan(&o); err != nil {
		return err
	}
	return t.read(`SELECT a.carrier,a.created_at,b.i,b.sw,b.qty,b.amount,b.delivered_at
		FROM dbench_c_orders a JOIN dbench_c_line b ON a.w=b.w AND a.d=b.d AND a.o=b.o
		WHERE a.w=? AND a.d=? AND a.o=?`, w, d, o)
}

func (t *orderTx) delivery() error {
	w, carrier, ts := t.w, 1+t.r.IntN(10), time.Now().UnixMilli()
	lock := "SELECT next_id FROM dbench_c_district WHERE w=? AND d=? FOR UPDATE"
	if t.dialect == database.SQLServer {
		lock = "SELECT next_id FROM dbench_c_district WITH (UPDLOCK, ROWLOCK) WHERE w=? AND d=?"
	}
	for d := 1; d <= districts; d++ {
		if err := t.read(lock, w, d); err != nil {
			return err
		}
		var first sql.NullInt64
		if err := t.row("SELECT MIN(o) FROM dbench_c_pending WHERE w=? AND d=?", w, d).Scan(&first); err != nil {
			return err
		}
		if !first.Valid {
			continue
		}
		o := first.Int64
		if err := t.exec("DELETE FROM dbench_c_pending WHERE w=? AND d=? AND o=?", w, d, o); err != nil {
			return err
		}
		var c, amount int
		if err := t.row("SELECT c FROM dbench_c_orders WHERE w=? AND d=? AND o=?", w, d, o).Scan(&c); err != nil {
			return err
		}
		if err := t.exec("UPDATE dbench_c_orders SET carrier=? WHERE w=? AND d=? AND o=?", carrier, w, d, o); err != nil {
			return err
		}
		if err := t.exec("UPDATE dbench_c_line SET delivered_at=? WHERE w=? AND d=? AND o=?", ts, w, d, o); err != nil {
			return err
		}
		if err := t.row("SELECT SUM(amount) FROM dbench_c_line WHERE w=? AND d=? AND o=?", w, d, o).Scan(&amount); err != nil {
			return err
		}
		if err := t.exec("UPDATE dbench_c_customer SET balance=balance+?,deliveries=deliveries+1 WHERE w=? AND d=? AND c=?", amount, w, d, c); err != nil {
			return err
		}
	}
	return nil
}

func (t *orderTx) stockLevel() error {
	var next int
	if err := t.row("SELECT next_id FROM dbench_c_district WHERE w=? AND d=?", t.w, t.d).Scan(&next); err != nil {
		return err
	}
	return t.read(`SELECT COUNT(DISTINCT l.i) FROM dbench_c_line l JOIN dbench_c_stock s ON s.w=l.w AND s.i=l.i
		WHERE l.w=? AND l.d=? AND l.o>=? AND l.o<? AND s.qty<?`, t.w, t.d, next-20, next, 10+t.r.IntN(11))
}

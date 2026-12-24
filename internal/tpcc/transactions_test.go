package tpcc

import (
	"math/rand/v2"
	"testing"

	"dbench/internal/database"
)

func TestMixAndWarehouse(t *testing.T) {
	size := Size{Warehouses: 3, Customers: 10, Items: 20}
	if err := size.Validate(); err != nil {
		t.Fatal(err)
	}
	plan := Plan(nil, database.MySQL, size)
	want := map[string]int{"New-Order": 45, "Payment": 43, "Delivery": 4, "Stock-Level": 4, "Order-Status": 4}
	if len(plan.Operations) != len(want) || districts != 10 {
		t.Fatal(plan)
	}
	for _, op := range plan.Operations {
		if op.Weight != want[op.Name] {
			t.Error(op.Name, op.Weight)
		}
	}
	for w := 1; w <= 3; w++ {
		tx := orderTx{size: size, r: rand.New(rand.NewPCG(1, 2)), w: w}
		for range 50 {
			sw := tx.remote(100)
			if sw == w || sw < 1 || sw > 3 || tx.remote(0) != w {
				t.Fatal(w, sw)
			}
		}
	}
}

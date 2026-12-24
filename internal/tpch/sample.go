package tpch

import (
	"fmt"
	"math/rand/v2"
	"time"
)

var regions = []string{"AFRICA", "AMERICA", "ASIA", "EUROPE", "MIDDLE EAST"}
var nations = []string{"ALGERIA", "ARGENTINA", "BRAZIL", "CANADA", "EGYPT", "ETHIOPIA", "FRANCE", "GERMANY", "INDIA", "INDONESIA", "IRAN", "IRAQ", "JAPAN", "JORDAN", "KENYA", "MOROCCO", "MOZAMBIQUE", "PERU", "CHINA", "ROMANIA", "SAUDI ARABIA", "VIETNAM", "RUSSIA", "UNITED KINGDOM", "UNITED STATES"}
var regionIDs = []int{0, 1, 1, 1, 4, 0, 3, 3, 2, 2, 4, 4, 2, 4, 0, 0, 0, 1, 2, 3, 4, 2, 3, 3, 1}

// generate makes a small deterministic fixture, not a DBGEN scale factor.
// Replaying the same random sequence for orders and lines keeps totals,
// foreign keys and dates consistent without holding the data set in memory.
func generate(name string, orders int, add func(...any) error) error {
	customers, parts, suppliers := max(100, orders/10), max(100, orders/8), max(25, orders/150)
	supplier := func(p, k int) int { return 1 + (p*13+k)%suppliers }
	price := func(p int) int { return 900 + p%1000 }
	r := rand.New(rand.NewPCG(42, 2))
	switch name {
	case "region":
		for i, v := range regions {
			if err := add(i, v, "region"); err != nil {
				return err
			}
		}
	case "nation":
		for i, v := range nations {
			if err := add(i, v, regionIDs[i], "nation"); err != nil {
				return err
			}
		}
	case "supplier", "customer":
		count := customers
		if name == "supplier" {
			count = suppliers
		}
		for i := 1; i <= count; i++ {
			n := (i - 1) % 25
			phone := fmt.Sprintf("%02d-101-555-1234", 10+n)
			acct := float64(r.IntN(1100000)-100000) / 100
			var err error
			if name == "supplier" {
				comment := "supplier"
				if i%11 == 0 {
					comment = "Customer service Complaints"
				}
				err = add(i, fmt.Sprintf("Supplier#%09d", i), "Industrial Road", n, phone, acct, comment)
			} else {
				segment := []string{"BUILDING", "MACHINERY", "AUTOMOBILE", "FURNITURE", "HOUSEHOLD"}[r.IntN(5)]
				err = add(i, fmt.Sprintf("Customer#%09d", i), "Oak Street", n, phone, acct, segment, "customer")
			}
			if err != nil {
				return err
			}
		}
	case "part":
		for i := 1; i <= parts; i++ {
			color := []string{"green", "forest", "blue", "metallic"}[i%4]
			kind := []string{"PROMO PLATED BRASS", "ECONOMY ANODIZED STEEL", "MEDIUM POLISHED TIN", "LARGE BRUSHED COPPER"}[i%4]
			brand := []string{"Brand#12", "Brand#23", "Brand#34", "Brand#45"}[i%4]
			box := []string{"SM BOX", "MED BOX", "LG BOX", "WRAP PKG"}[i%4]
			size := 1 + r.IntN(50)
			if i%16 == 0 {
				size = 15
			}
			if err := add(i, color+" part", "Manufacturer#1", brand, kind, size, box, price(i), "component"); err != nil {
				return err
			}
		}
	case "partsupp":
		for p := 1; p <= parts; p++ {
			for k := range 4 {
				if err := add(p, supplier(p, k), 1+r.IntN(9999), 1+r.IntN(899), "stock"); err != nil {
					return err
				}
			}
		}
	case "orders", "lineitem":
		start := time.Date(1992, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 1; i <= orders; i++ {
			day := r.IntN(2406)
			date := start.AddDate(0, 0, day)
			cust := 1 + r.IntN(customers)
			if cust%3 == 0 {
				cust--
			}
			priority := []string{"1-URGENT", "2-HIGH", "3-MEDIUM", "4-NOT SPECIFIED", "5-LOW"}[r.IntN(5)]
			total := 0.0
			finished := 0
			lines := 1 + r.IntN(7)
			if i%100 == 0 {
				lines = 7
			}
			for j := 1; j <= lines; j++ {
				p := 1 + r.IntN(parts)
				s := supplier(p, r.IntN(4))
				qty := 1 + r.IntN(50)
				if i%100 == 0 {
					qty = 45
				}
				extended := price(p) * qty
				discount, tax := float64(r.IntN(11))/100, float64(r.IntN(9))/100
				total += float64(extended) * (1 - discount) * (1 + tax)
				ship := date.AddDate(0, 0, 1+r.IntN(121))
				commit := date.AddDate(0, 0, 30+r.IntN(61))
				receipt := ship.AddDate(0, 0, 1+r.IntN(30))
				mode := []string{"AIR", "REG AIR", "SHIP", "MAIL", "RAIL", "TRUCK", "FOB"}[r.IntN(7)]
				status, flag := "O", "N"
				if ship.Year() < 1996 {
					finished++
					status = "F"
					flag = []string{"A", "R"}[r.IntN(2)]
				}
				if name == "lineitem" {
					if err := add(i, p, s, j, qty, extended, discount, tax, flag, status, ship, commit, receipt, "DELIVER IN PERSON", mode, "line"); err != nil {
						return err
					}
				}
			}
			if name == "orders" {
				status := "P"
				if finished == 0 {
					status = "O"
				} else if finished == lines {
					status = "F"
				}
				comment := "standard order"
				if i%17 == 0 {
					comment = "special shipping requests"
				}
				if err := add(i, cust, status, total, date, priority, "Clerk#000000001", 0, comment); err != nil {
					return err
				}
			}
		}
	default:
		return fmt.Errorf("unknown sample table %s", name)
	}
	return nil
}

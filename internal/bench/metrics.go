package bench

import (
	"math"
	"math/bits"
	"time"
)

type Stats struct {
	Success   int64   `json:"success"`
	Rollbacks int64   `json:"expected_rollbacks"`
	Failed    int64   `json:"failed"`
	PerSec    float64 `json:"success_per_sec"`
	AvgMS     float64 `json:"avg_ms"`
	P50MS     float64 `json:"p50_ms"`
	P95MS     float64 `json:"p95_ms"`
	P99MS     float64 `json:"p99_ms"`
	MaxMS     float64 `json:"max_ms"`
}

// A fixed histogram in nanoseconds, with 64 subdivisions per power of 2.
// The maximum relative bucket width above 127 ns is 1/64.
type histogram struct {
	ok, failed, rollbacks int64
	sum                   float64
	max                   int64
	bins                  [64 * 64]int64
}

func (h *histogram) add(elapsed time.Duration, err error) {
	if err == ErrRollback {
		h.rollbacks++
		return
	}
	if err != nil {
		h.failed++
		return
	}
	ns := elapsed.Nanoseconds()
	h.ok++
	h.sum += float64(ns)
	h.max = max(h.max, ns)
	shift := max(0, bits.Len64(uint64(ns))-7)
	h.bins[shift*64+int(ns>>shift)]++
}

func (h *histogram) percentile(p int64) float64 {
	if h.ok == 0 {
		return 0
	}
	target := (h.ok*p + 99) / 100
	for i, count := range h.bins {
		target -= count
		if target <= 0 {
			shift := max(0, i/64-1)
			upper := (int64(i-shift*64+1) << shift) - 1
			return float64(min(upper, h.max)) / 1e6
		}
	}
	return 0
}

func (h *histogram) stats(seconds float64) Stats {
	return Stats{
		Success: h.ok, Rollbacks: h.rollbacks, Failed: h.failed, PerSec: float64(h.ok) / math.Max(seconds, 1e-9),
		AvgMS: h.sum / float64(max(h.ok, 1)) / 1e6, P50MS: h.percentile(50),
		P95MS: h.percentile(95), P99MS: h.percentile(99), MaxMS: float64(h.max) / 1e6,
	}
}

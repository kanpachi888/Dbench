package bench

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHistogram(t *testing.T) {
	var h histogram
	for i := 1; i <= 100; i++ {
		h.add(time.Duration(i)*time.Millisecond, nil)
	}
	h.add(5*time.Second, ErrRollback)
	h.add(20*time.Second, context.DeadlineExceeded)
	s := h.stats(2)
	if s.Success != 100 || s.Failed != 1 || s.Rollbacks != 1 || s.AvgMS != 50.5 || s.PerSec != 50 || s.MaxMS != 100 {
		t.Fatal(s)
	}
	for target, got := range map[float64]float64{50: s.P50MS, 95: s.P95MS, 99: s.P99MS} {
		if got < target || got > target*1.016 {
			t.Errorf("p%.0f = %f", target, got)
		}
	}
}

func TestConcurrentSchedule(t *testing.T) {
	var calls [101]atomic.Int32
	fn := func(_ context.Context, w *Worker) error {
		calls[w.Sequence].Add(1)
		if w.Sequence%2 == 0 {
			return ErrRollback
		}
		return nil
	}
	p := Plan{Sequential: true, Operations: []Operation{{"A", 1, fn}, {"B", 1, fn}}}
	r, err := Run(t.Context(), p, Options{Workers: 8, Count: 100, Timeout: time.Second}, nil)
	if err != nil || r.Total.Success != 50 || r.Total.Rollbacks != 50 || r.Operations[1].Rollbacks != 50 {
		t.Fatal(r, err)
	}
	for i := 1; i <= 100; i++ {
		if calls[i].Load() != 1 {
			t.Fatalf("call %d ran %d times", i, calls[i].Load())
		}
	}
}

func TestTimeoutAndErrors(t *testing.T) {
	var log bytes.Buffer
	p := Plan{Operations: []Operation{{"slow", 1, func(ctx context.Context, _ *Worker) error { <-ctx.Done(); return ctx.Err() }}}}
	r, err := Run(t.Context(), p, Options{Workers: 2, Count: 4, Timeout: time.Millisecond}, &log)
	if err == nil || r.Total.Failed != 4 || r.Total.P99MS != 0 || strings.Count(log.String(), "deadline exceeded") != 1 {
		t.Fatal(r, err, log.String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r, err = Run(ctx, p, Options{Workers: 2, Duration: time.Minute, Timeout: time.Second}, nil)
	if !errors.Is(err, context.Canceled) || r.Total.Failed != 0 {
		t.Fatal(r, err)
	}
}

func TestDurationDrains(t *testing.T) {
	p := Plan{Operations: []Operation{{"one", 1, func(ctx context.Context, _ *Worker) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
			return nil
		}
	}}}}
	r, err := Run(t.Context(), p, Options{Workers: 1, Duration: 10 * time.Millisecond, Timeout: time.Second}, nil)
	if err != nil || r.Total.Success != 1 || r.Seconds < 0.02 {
		t.Fatal(r, err)
	}
}

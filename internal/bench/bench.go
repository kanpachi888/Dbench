// Package bench runs closed-loop workloads. Each worker has its own RNG.
// Only the collector updates statistics, so worker count does not multiply
// histogram memory consumption.
package bench

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

var ErrRollback = errors.New("expected rollback")

type Worker struct {
	ID       int
	Sequence int64 // global operation number, starting at 1
	Rand     *rand.Rand
}

type Operation struct {
	Name   string
	Weight int
	Run    func(context.Context, *Worker) error
}

type Plan struct {
	Operations []Operation
	Sequential bool // cycle globally through the operations in order
}

type Options struct {
	Workers                     int
	Duration, Timeout, Interval time.Duration
	Count                       int64
	Seed                        uint64
	SequenceOffset              int64 // preserve script IDs across warmup and measurement
}

type Result struct {
	Name string `json:"name"`
	Stats
}

type Report struct {
	Seconds    float64  `json:"elapsed_seconds"`
	Total      Stats    `json:"total"`
	Operations []Result `json:"operations"`
}

func (o Options) Validate() error {
	if o.Workers < 1 || o.Workers > 10000 {
		return errors.New("-workers must be 1..10000")
	}
	if o.Timeout <= 0 || o.Interval < 0 {
		return errors.New("need positive -timeout and nonnegative -interval")
	}
	if o.Duration < 0 || o.Count < 0 || (o.Duration > 0) == (o.Count > 0) {
		return errors.New("specify either a positive -duration or a positive -n")
	}
	return nil
}

type sample struct {
	index   int
	elapsed time.Duration
	err     error
}

func (p Plan) pick(w *Worker, total int) int {
	if p.Sequential {
		return int((w.Sequence - 1) % int64(len(p.Operations)))
	}
	n := w.Rand.IntN(total)
	for i, op := range p.Operations {
		n -= op.Weight
		if n < 0 {
			return i
		}
	}
	panic("invalid operation weight")
}

// Run stops admitting work at Duration, then drains outstanding calls. The
// measured wall time includes draining. Caller cancellation interrupts calls.
func Run(ctx context.Context, plan Plan, opts Options, log io.Writer) (Report, error) {
	if err := opts.Validate(); err != nil {
		return Report{}, err
	}
	totalWeight := 0
	for _, op := range plan.Operations {
		if op.Weight < 1 || op.Weight > 1_000_000 || op.Run == nil {
			return Report{}, fmt.Errorf("invalid operation %q", op.Name)
		}
		totalWeight += op.Weight
	}
	if totalWeight == 0 {
		return Report{}, errors.New("empty workload")
	}
	if log == nil {
		log = io.Discard
	}
	hist := make([]histogram, len(plan.Operations))
	var total histogram
	var issued atomic.Int64
	events := make(chan sample, opts.Workers)
	var group sync.WaitGroup
	ready := make(chan struct{})
	var start time.Time
	for id := 1; id <= opts.Workers; id++ {
		group.Go(func() {
			w := &Worker{ID: id, Rand: rand.New(rand.NewPCG(opts.Seed, uint64(id)))}
			<-ready
			for ctx.Err() == nil {
				w.Sequence = issued.Add(1)
				if opts.Count > 0 && w.Sequence > opts.Count {
					return
				}
				begin := time.Now()
				if opts.Duration > 0 && begin.Sub(start) >= opts.Duration {
					return
				}
				i := plan.pick(w, totalWeight)
				w.Sequence += opts.SequenceOffset
				call, cancel := context.WithTimeout(ctx, opts.Timeout)
				err := plan.Operations[i].Run(call, w)
				cancel()
				events <- sample{i, time.Since(begin), err}
			}
		})
	}
	go func() { group.Wait(); close(events) }()
	var ticks <-chan time.Time
	if opts.Interval > 0 {
		ticker := time.NewTicker(opts.Interval)
		defer ticker.Stop()
		ticks = ticker.C
	}
	start = time.Now()
	close(ready)
	for {
		select {
		case <-ticks:
			elapsed := time.Since(start).Seconds()
			fmt.Fprintf(log, "%.1fs  ok=%d  errors=%d  %.2f ops/s\n", elapsed, total.ok, total.failed, float64(total.ok)/elapsed)
		case s, ok := <-events:
			if !ok {
				elapsed := time.Since(start).Seconds()
				r := Report{Seconds: elapsed, Total: total.stats(elapsed)}
				for i, op := range plan.Operations {
					r.Operations = append(r.Operations, Result{op.Name, hist[i].stats(elapsed)})
				}
				if ctx.Err() != nil {
					return r, ctx.Err()
				}
				if total.failed > 0 {
					return r, fmt.Errorf("%d operations failed", total.failed)
				}
				if total.ok+total.rollbacks == 0 {
					return r, errors.New("no operations ran")
				}
				return r, nil
			}
			h := &hist[s.index]
			if s.err != nil && s.err != ErrRollback && h.failed == 0 {
				fmt.Fprintf(log, "%s first error: %v\n", plan.Operations[s.index].Name, s.err)
			}
			h.add(s.elapsed, s.err)
			total.add(s.elapsed, s.err)
		}
	}
}

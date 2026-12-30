package lib

import (
	"errors"
	"iter"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// recordingSteps returns n steps whose later work finishes first, and which append to committed.
// The commit of the step at index failAt fails, and yielded counts the steps that were generated.
func recordingSteps(n, failAt int, errFail error, committed *[]int, yielded, running *atomic.Int64) iter.Seq[OutputStep] {
	return func(yield func(OutputStep) bool) {
		for i := range n {
			yielded.Add(1)
			step := OutputStep{
				Work: func() {
					running.Add(1)
					defer running.Add(-1)
					time.Sleep(time.Duration(n-i) * time.Millisecond)
				},
				Commit: func() error {
					if i == failAt {
						return errFail
					}
					*committed = append(*committed, i)
					return nil
				},
			}
			if i%3 == 0 {
				step.Work = nil
			}
			if !yield(step) {
				return
			}
		}
	}
}

func TestRunOutputSteps(t *testing.T) {
	errFail := errors.New("commit failed")

	tests := []struct {
		name   string
		steps  int
		failAt int
	}{
		{"no steps", 0, -1},
		{"single step", 1, -1},
		{"more steps than workers", 100, -1},
		{"more steps than can be pending", 3 * maxPendingSteps, -1},
		{"first commit fails", 100, 0},
		{"commit fails halfway", 100, 50},
		{"last commit fails", 100, 99},
		{"commit fails while the queue is full", 3 * maxPendingSteps, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var committed []int
				var yielded, running atomic.Int64
				err := RunOutputSteps(recordingSteps(tt.steps, tt.failAt, errFail, &committed, &yielded, &running))

				if n := running.Load(); n != 0 {
					t.Errorf("work of %d steps is still running", n)
				}
				count := tt.steps
				if tt.failAt >= 0 {
					if !errors.Is(err, errFail) {
						t.Errorf("error = %v, want %v", err, errFail)
					}
					count = tt.failAt
				} else if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if len(committed) != count || !slices.IsSorted(committed) {
					t.Errorf("committed steps %v, want the first %d in order", committed, count)
				}
				if limit := int64(tt.failAt + 2*maxPendingSteps); tt.failAt >= 0 && yielded.Load() > limit {
					t.Errorf("%d steps were generated after a failure, want at most %d", yielded.Load(), limit)
				}
			})
		})
	}
}

func TestRunOutputStepsOverlapsWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		firstDone := make(chan struct{})
		steps := []OutputStep{
			{
				// It can only finish if the commit of a step does not have to wait for all work
				Commit: func() error { close(firstDone); return nil },
			},
			{
				Work:   func() { <-firstDone },
				Commit: func() error { return nil },
			},
		}
		if err := RunOutputSteps(slices.Values(steps)); err != nil {
			t.Fatal(err)
		}
	})
}

// eventConverter records when it is asked for its steps and when they are committed.
type eventConverter struct {
	OutputConverter
	name   string
	events *[]string
	err    error
}

func (c *eventConverter) Output(Container) error {
	*c.events = append(*c.events, c.name)
	return c.err
}

type eventStepConverter struct {
	eventConverter
	started atomic.Bool
}

func (c *eventStepConverter) OutputSteps(container Container) iter.Seq[OutputStep] {
	return func(yield func(OutputStep) bool) {
		c.started.Store(true)
		yield(OutputStep{Commit: func() error { return c.Output(container) }})
	}
}

func TestInstanceRunOutputSteps(t *testing.T) {
	errFail := errors.New("output failed")

	for _, tt := range []struct {
		name        string
		failing     int
		want        []string
		wantStarted []bool // of step1, step2 and step3
	}{
		{"all succeed", -1, []string{"step1", "step2", "plain", "step3"}, []bool{true, true, true}},
		{"plain converter fails", 2, []string{"step1", "step2", "plain"}, []bool{true, true, false}},
		{"last step converter before a plain one fails", 1, []string{"step1", "step2"}, []bool{true, true, false}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var events []string
			step1 := &eventStepConverter{eventConverter: eventConverter{name: "step1", events: &events}}
			step2 := &eventStepConverter{eventConverter: eventConverter{name: "step2", events: &events}}
			plain := &eventConverter{name: "plain", events: &events}
			step3 := &eventStepConverter{eventConverter: eventConverter{name: "step3", events: &events}}
			for i, c := range []*eventConverter{&step1.eventConverter, &step2.eventConverter, plain, &step3.eventConverter} {
				if i == tt.failing {
					c.err = errFail
				}
			}

			i := &instance{output: []OutputConverter{step1, step2, plain, step3}}
			err := i.RunOutput(NewContainer())
			if tt.failing >= 0 != errors.Is(err, errFail) {
				t.Errorf("error = %v", err)
			}
			if !slices.Equal(events, tt.want) {
				t.Errorf("events = %v, want %v", events, tt.want)
			}
			started := []bool{step1.started.Load(), step2.started.Load(), step3.started.Load()}
			if !slices.Equal(started, tt.wantStarted) {
				t.Errorf("started = %v, want %v", started, tt.wantStarted)
			}
		})
	}
}

package lib

import (
	"fmt"
	"iter"
	"log"
	"runtime"

	"golang.org/x/sync/errgroup"
)

// maxPendingSteps limits how many steps may wait for an earlier step to be committed,
// and thereby the amount of encoded data kept in memory.
const maxPendingSteps = 1024

// OutputStep is a part of the output of a converter. It separates the expensive work, which can
// be done at any time, from the visible effects, which must happen in order.
type OutputStep struct {
	// Work prepares what Commit needs, for example by encoding a file in memory. It may run at
	// the same time as any other step, so it must have no visible effects and must not access
	// the container. Work is optional.
	Work func()

	// Commit makes the result visible, for example by writing a file and logging it.
	// It must not access the container.
	Commit func() error
}

// StepOutputConverter is an optional interface for output converters whose output can be split
// into steps, which allows the work of several steps, and of several converters, to overlap.
// Output must be equivalent to running the steps with RunOutputSteps.
type StepOutputConverter interface {
	OutputConverter
	OutputSteps(Container) iter.Seq[OutputStep]
}

// RunOutputSteps runs the work of the steps concurrently, and commits the steps one by one in order.
//
// It stops at the first commit that fails and returns its error, so what gets committed is the
// same as when running each step to completion before starting the next one. The steps are
// iterated over by a single goroutine, and none of their work is running anymore on return.
func RunOutputSteps(steps iter.Seq[OutputStep]) error {
	type pendingStep struct {
		ready  chan struct{}
		commit func() error
	}

	pending := make(chan pendingStep, maxPendingSteps)
	stop := make(chan struct{})

	var producer, workers errgroup.Group
	workers.SetLimit(runtime.GOMAXPROCS(0))

	producer.Go(func() error {
		defer close(pending)

		for step := range steps {
			ready := make(chan struct{})
			workers.Go(func() error {
				defer close(ready)
				if step.Work != nil {
					step.Work()
				}
				return nil
			})

			select {
			case pending <- pendingStep{ready: ready, commit: step.Commit}:
			case <-stop:
				return workers.Wait()
			}
		}

		return workers.Wait()
	})
	defer producer.Wait()
	defer close(stop)

	for step := range pending {
		<-step.ready
		if err := step.commit(); err != nil {
			return err
		}
	}

	return nil
}

// OutputStepsPerList returns one step for each of the named lists, for converters that write one
// file per list. The entry of the list is passed to read while iterating over the steps, encode
// does the work of the step, and write commits it. Lists missing in the container are logged.
func OutputStepsPerList[T any](
	oc OutputConverter,
	container Container,
	names []string,
	read func(entry Entry) (T, error),
	encode func(name string, value T) ([]byte, error),
	write func(name string, data []byte) error,
) iter.Seq[OutputStep] {
	return func(yield func(OutputStep) bool) {
		for _, name := range names {
			entry, found := container.GetEntry(name)
			if !found {
				step := OutputStep{
					Commit: func() error {
						log.Printf("❌ entry %s not found\n", name)
						return nil
					},
				}
				if !yield(step) {
					return
				}
				continue
			}

			entryName := entry.GetName()
			value, err := read(entry)

			var data []byte
			step := OutputStep{
				Work: func() {
					if err == nil {
						data, err = encode(entryName, value)
					}
				},
				Commit: func() error {
					if err == nil {
						err = write(entryName, data)
					}
					if err != nil {
						return fmt.Errorf("❌ [type %s | action %s] %w", oc.GetType(), oc.GetAction(), err)
					}
					return nil
				},
			}
			if !yield(step) {
				return
			}
		}
	}
}

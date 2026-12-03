// Package background implements providers.BackgroundRunner with goroutines
// that are awaited on shutdown (see bootstrap.StartFiberApp).
package background

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang_boilerplate_module/internal/shared/domain/providers"
)

// taskTimeout bounds every background task.
const taskTimeout = 30 * time.Second

// Runner runs detached tasks and remembers them until they finish.
type Runner struct {
	logger providers.LoggerProvider
	wg     sync.WaitGroup
}

func NewRunner(logger providers.LoggerProvider) *Runner {
	return &Runner{logger: logger}
}

func (r *Runner) Go(ctx context.Context, name string, task func(ctx context.Context) error) {
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskTimeout)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer cancel()

		log := r.logger.WithContext(detached).With("task", name)
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Error("background task panicked", "panic", fmt.Sprint(recovered))
			}
		}()
		if err := task(detached); err != nil {
			log.Warn("background task failed", "error", err.Error())
		}
	}()
}

// Wait blocks until every started task finished or ctx is done.
func (r *Runner) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

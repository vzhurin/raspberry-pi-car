package parkingsensor

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const rumbleMax = 65535

type rumbler interface {
	Rumble(ctx context.Context, lowFreq, highFreq uint16, duration time.Duration) error
}

type Listener struct {
	rumbler   rumbler
	logger    *slog.Logger
	bus       <-chan *Measure
	wg        sync.WaitGroup
	done      chan struct{}
	errNotify chan error
}

func NewListener(
	rumbler rumbler,
	logger *slog.Logger,
	bus <-chan *Measure,
) *Listener {
	return &Listener{
		rumbler:   rumbler,
		logger:    logger,
		bus:       bus,
		done:      make(chan struct{}),
		errNotify: make(chan error, 1),
	}
}

func (l *Listener) Run(ctx context.Context) {
	l.wg.Go(func() {
		defer close(l.errNotify)
		l.errNotify <- l.run(ctx)
	})
}

func (l *Listener) Shutdown() {
	l.logger.Info("shutting down")
	close(l.done)
	l.wg.Wait()
}

func (l *Listener) ErrNotify() <-chan error {
	return l.errNotify
}

func (l *Listener) run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			l.logger.Debug("context done")
			return ctx.Err()
		case <-l.done:
			l.logger.Debug("done channel closed")
			return nil
		case m := <-l.bus:
			if m.Distance > 200 {
				continue
			}

			freq := uint16((1 - m.Distance/200) * rumbleMax)

			_ = l.rumbler.Rumble(ctx, freq, 0, 500*time.Millisecond)
		}
	}
}

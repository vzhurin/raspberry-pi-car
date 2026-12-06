package joystick

import (
	"context"
	"log/slog"
	"sync"
)

type mover interface {
	Move(ctx context.Context, rightDutyCycle, leftDutyCycle float64) error
}

type Listener struct {
	mover     mover
	logger    *slog.Logger
	bus       <-chan State
	wg        sync.WaitGroup
	cancel    context.CancelFunc
	errNotify chan error
}

func NewListener(
	mover mover,
	logger *slog.Logger,
	bus <-chan State,
) *Listener {
	return &Listener{
		mover:     mover,
		logger:    logger,
		bus:       bus,
		errNotify: make(chan error, 1),
	}
}

func (l *Listener) Run(ctx context.Context) {
	runCtx, runCancel := context.WithCancel(ctx)
	l.cancel = runCancel

	l.wg.Go(func() {
		defer close(l.errNotify)
		l.errNotify <- l.run(runCtx)
	})
}

func (l *Listener) Shutdown() {
	l.logger.Info("shutting down")
	if l.cancel != nil {
		l.cancel()
	}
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
		case s, ok := <-l.bus:
			if !ok {
				l.logger.Debug("bus channel closed")
				return nil
			}

			err := l.mover.Move(ctx, -s.LeftGas, -s.RightGas)
			if err != nil {
				return err
			}
		}
	}
}

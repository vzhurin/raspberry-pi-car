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

type RumbleConfig struct {
	WarningDistanceMM uint
	FullDistanceMM    uint
	Duration          time.Duration
}

type Listener struct {
	rumbler    rumbler
	logger     *slog.Logger
	measureBus <-chan *Measure
	cfg        RumbleConfig
	wg         sync.WaitGroup
	cancel     context.CancelFunc
	errNotify  chan error
}

func NewListener(
	rumbler rumbler,
	logger *slog.Logger,
	measureBus <-chan *Measure,
	cfg RumbleConfig,
) *Listener {
	return &Listener{
		rumbler:    rumbler,
		logger:     logger,
		measureBus: measureBus,
		cfg:        cfg,
		errNotify:  make(chan error, 1),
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
		case m, ok := <-l.measureBus:
			if !ok {
				l.logger.Debug("bus channel closed")
				return nil
			}

			intensity := l.intensity(m.Distance)
			duration := l.cfg.Duration
			if intensity == 0 {
				duration = 0
			}

			if err := l.rumbler.Rumble(ctx, intensity, 0, duration); err != nil {
				l.logger.Warn("rumbling", slog.Any("error", err))
				continue
			}
		}
	}
}

func (l *Listener) intensity(distance uint) uint16 {
	if distance >= l.cfg.WarningDistanceMM {
		return 0
	}
	if distance <= l.cfg.FullDistanceMM {
		return rumbleMax
	}

	level := float64(l.cfg.WarningDistanceMM-distance) /
		float64(l.cfg.WarningDistanceMM-l.cfg.FullDistanceMM)

	return uint16(level * rumbleMax)
}

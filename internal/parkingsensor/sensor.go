package parkingsensor

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"periph.io/x/conn/v3/i2c"
)

const (
	measurementInterval = 120 * time.Millisecond
)

type Sensor struct {
	dev        *i2c.Dev
	logger     *slog.Logger
	period     time.Duration
	measureBus chan *Measure
	wg         sync.WaitGroup
	done       chan struct{}
	errNotify  chan error
}

func NewSensor(dev *i2c.Dev, logger *slog.Logger, period time.Duration) *Sensor {
	return &Sensor{
		dev:        dev,
		logger:     logger,
		period:     period,
		measureBus: make(chan *Measure),
		done:       make(chan struct{}),
		errNotify:  make(chan error, 1),
	}
}

func (s *Sensor) Run(ctx context.Context) {
	s.wg.Go(func() {
		defer close(s.errNotify)
		s.errNotify <- s.run(ctx)
	})
}

func (s *Sensor) DistanceBus() <-chan *Measure {
	return s.measureBus
}

func (s *Sensor) ErrNotify() <-chan error {
	return s.errNotify
}

func (s *Sensor) Shutdown() {
	s.logger.Info("shutting down")
	close(s.done)
	s.wg.Wait()
}

func (s *Sensor) run(ctx context.Context) error {
	ticker := time.NewTicker(s.period)

	for {
		select {
		case <-ctx.Done():
			s.logger.Debug("context done")
			return ctx.Err()
		case <-s.done:
			s.logger.Debug("done channel closed")
			return nil
		case <-ticker.C:
			if _, err := s.dev.Write([]byte{0x01}); err != nil {
				return fmt.Errorf("write command: %w", err)
			}

			time.Sleep(measurementInterval)

			buf := make([]byte, 3)
			if err := s.dev.Tx(nil, buf); err != nil {
				return fmt.Errorf("read data: %w", err)
			}

			millimeters := (uint(buf[0])<<16 | uint(buf[1])<<8 | uint(buf[2])) / 1000
			s.logger.Debug("measurement done", slog.Int("distance", int(millimeters)))

			select {
			case <-ctx.Done():
				s.logger.Debug("context done")
				return ctx.Err()
			case <-s.done:
				s.logger.Debug("done channel closed")
				return nil
			case s.measureBus <- &Measure{
				Distance: millimeters,
			}:
			}
		}
	}
}

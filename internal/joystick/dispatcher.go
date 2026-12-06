package joystick

import (
	"context"
	"errors"
	"log/slog"
	"raspberry-pi-car/internal/hardware"
	"sync"
	"time"
)

var (
	ErrJoystickUnavailable = errors.New("joystick is not connected")
	ErrDispatcherStopped   = errors.New("dispatcher is stopped")
)

type rumbleRequest struct {
	ctx      context.Context
	lowFreq  uint16
	highFreq uint16
	duration time.Duration
	reply    chan error
}

type joystickFactory func(device string) (Joystick, error)

type Dispatcher struct {
	factory   joystickFactory
	logger    *slog.Logger
	eventBus  <-chan hardware.Event
	stateBus  chan State
	rumbleBus chan rumbleRequest
	wg        sync.WaitGroup
	cancel    context.CancelFunc
	stopped   chan struct{}
	errNotify chan error

	current         Joystick
	currentStateBus <-chan State
	currentErrors   <-chan error
}

func NewDispatcher(
	factory joystickFactory,
	logger *slog.Logger,
	eventBus <-chan hardware.Event,
) *Dispatcher {
	return &Dispatcher{
		logger:    logger,
		factory:   factory,
		eventBus:  eventBus,
		stateBus:  make(chan State),
		rumbleBus: make(chan rumbleRequest),
		stopped:   make(chan struct{}),
		errNotify: make(chan error, 1),
	}
}

func (d *Dispatcher) Dispatch(ctx context.Context) {
	dispatchCtx, dispatchCancel := context.WithCancel(ctx)
	d.cancel = dispatchCancel

	d.wg.Go(func() {
		defer close(d.errNotify)
		defer close(d.stopped)
		d.errNotify <- d.dispatch(dispatchCtx)
	})
}

func (d *Dispatcher) Rumble(
	ctx context.Context,
	lowFreq, highFreq uint16,
	duration time.Duration,
) error {
	request := rumbleRequest{
		ctx:      ctx,
		lowFreq:  lowFreq,
		highFreq: highFreq,
		duration: duration,
		reply:    make(chan error, 1),
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-d.stopped:
		return ErrDispatcherStopped
	case d.rumbleBus <- request:
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-d.stopped:
		return ErrDispatcherStopped
	case err := <-request.reply:
		return err
	}
}

func (d *Dispatcher) ErrNotify() <-chan error {
	return d.errNotify
}

func (d *Dispatcher) Shutdown() {
	d.logger.Info("shutting down")
	if d.cancel != nil {
		d.cancel()
	}
	d.wg.Wait()
}

func (d *Dispatcher) StateBus() <-chan State {
	return d.stateBus
}

func (d *Dispatcher) dispatch(ctx context.Context) error {
	var (
		pending State
		output  chan State
	)

	stopJoystick := func() error {
		pending = State{}
		output = nil

		current := d.current
		d.current = nil
		d.currentStateBus = nil
		d.currentErrors = nil

		if current != nil {
			d.logger.Debug("shutting down joystick")
			return current.Shutdown()
		}

		return nil
	}
	defer func() { _ = stopJoystick() }()

	for {
		select {
		case <-ctx.Done():
			d.logger.Debug("context done")
			return ctx.Err()
		case event, ok := <-d.eventBus:
			if !ok {
				d.logger.Debug("bus channel closed")
				return nil
			}

			switch e := event.(type) {
			case *hardware.Plugged:
				d.logger.Debug("dispatching plugged event")
				if err := stopJoystick(); err != nil {
					return err
				}
				if err := d.onPlugged(ctx, e); err != nil {
					if errors.Is(err, ErrDriver) || errors.Is(err, ErrJoystickUnavailable) {
						d.logger.Error("failed to dispatch plugged event", slog.Any("error", err))
						continue
					}

					return err
				}
			case *hardware.Unplugged:
				d.logger.Warn("dispatching unplugged event")
				if err := d.onUnplugged(ctx, e); err != nil {
					if errors.Is(err, ErrDriver) || errors.Is(err, ErrJoystickUnavailable) {
						d.logger.Error("failed to dispatch unplugged event", slog.Any("error", err))
						continue
					}

					return err
				}
			default:
				d.logger.Warn("unknown event")
			}
		case state, ok := <-d.currentStateBus:
			if !ok {
				if err := stopJoystick(); err != nil {
					return err
				}
				output = nil
				continue
			}

			pending = state
			output = d.stateBus
		case output <- pending:
			output = nil
		case err, ok := <-d.currentErrors:
			if !ok {
				if err := stopJoystick(); err != nil {
					return err
				}
				continue
			}
			if errors.Is(err, ErrDriver) {
				d.logger.Warn("joystick driver error", slog.Any("error", err))
				if err := stopJoystick(); err != nil {
					return err
				}
				continue
			}
			return err
		case request := <-d.rumbleBus:
			err := request.ctx.Err()
			if err == nil {
				if d.current == nil {
					err = ErrJoystickUnavailable
				} else {
					err = d.current.Rumble(
						request.ctx,
						request.lowFreq,
						request.highFreq,
						request.duration,
					)
				}
			}
			request.reply <- err
		}
	}
}

func (d *Dispatcher) onPlugged(ctx context.Context, event *hardware.Plugged) error {
	j, err := d.factory(event.Device())
	if err != nil {
		return err
	}
	j.Run(ctx)
	d.current = j
	d.currentStateBus = j.Bus()
	d.currentErrors = j.ErrNotify()

	return nil
}

func (d *Dispatcher) onUnplugged(_ context.Context, _ *hardware.Unplugged) error {
	if d.current != nil {
		if err := d.current.Shutdown(); err != nil {
			return err
		}
	}

	d.current = nil
	d.currentStateBus = nil
	d.currentErrors = nil

	return nil
}

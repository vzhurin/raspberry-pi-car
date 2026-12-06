package goSDL3

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"raspberry-pi-car/internal/joystick"
	"sync"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

const axisMax = 32768

type Joystick struct {
	gamepad    *sdl.Gamepad
	logger     *slog.Logger
	bus        chan joystick.State
	pollPeriod time.Duration
	wg         sync.WaitGroup
	cancel     context.CancelFunc
	errNotify  chan error
}

func New(
	logger *slog.Logger,
	device string,
	pollPeriod time.Duration,
) (*Joystick, error) {
	gamepad, err := openGamepad(logger, device)
	if err != nil {
		return nil, err
	}

	return &Joystick{
		logger:     logger,
		gamepad:    gamepad,
		pollPeriod: pollPeriod,
		bus:        make(chan joystick.State),
		errNotify:  make(chan error, 1),
	}, nil
}

func (j *Joystick) Run(ctx context.Context) {
	runCtx, runCancel := context.WithCancel(ctx)
	j.cancel = runCancel

	j.wg.Go(func() {
		defer close(j.errNotify)
		j.errNotify <- j.run(runCtx)
	})
}

func (j *Joystick) Shutdown() error {
	j.logger.Info("shutting down")
	if j.cancel != nil {
		j.cancel()
	}
	j.wg.Wait()

	if err := j.gamepad.Rumble(0, 0, 0); err != nil {
		j.logger.Debug(
			"cannot stop rumble before closing gamepad",
			slog.Any("error", err),
		)
	}

	j.gamepad.Close()

	return nil
}

func (j *Joystick) Bus() <-chan joystick.State {
	return j.bus
}

func (j *Joystick) Rumble(_ context.Context, lowFreq, highFreq uint16, duration time.Duration) error {
	return j.gamepad.Rumble(lowFreq, highFreq, uint32(duration.Milliseconds()))
}

func (j *Joystick) ErrNotify() <-chan error {
	return j.errNotify
}

func (j *Joystick) run(ctx context.Context) error {
	ticker := time.NewTicker(j.pollPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}

		sdl.UpdateJoysticks()

		if !j.gamepad.Connected() {
			return fmt.Errorf(
				"%w: joystick disconnected",
				joystick.ErrDriver,
			)
		}

		state := joystick.State{
			RightGas: float64(
				j.gamepad.Axis(sdl.GAMEPAD_AXIS_RIGHTY),
			) / axisMax,
			LeftGas: float64(
				j.gamepad.Axis(sdl.GAMEPAD_AXIS_LEFTY),
			) / axisMax,
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case j.bus <- state:
		}
	}
}

func openGamepad(logger *slog.Logger, device string) (*sdl.Gamepad, error) {
	sdl.UpdateJoysticks()

	ids, err := sdl.GetGamepads()
	if err != nil {
		return nil, errors.Join(joystick.ErrDriver, err)
	}

	logger.Debug("target gamepad path", slog.Any("path", device))
	logger.Debug("gamepads found", slog.Any("ids", ids))

	for _, id := range ids {
		path, err := id.GamepadPath()
		logger.Debug("gamepad path", slog.String("path", path))
		if err != nil || path != device {
			continue
		}

		logger.Debug("gamepad match", slog.String("path", path))
		gamepad, err := id.OpenGamepad()
		if err != nil {
			return nil, errors.Join(joystick.ErrDriver, err)
		}

		return gamepad, nil
	}

	return nil, fmt.Errorf(
		"%w: %q",
		joystick.ErrJoystickUnavailable,
		device,
	)
}

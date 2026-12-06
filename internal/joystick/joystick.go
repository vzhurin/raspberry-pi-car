package joystick

import (
	"context"
	"errors"
	"time"
)

var ErrDriver = errors.New("joystick driver error")

type Joystick interface {
	Run(context.Context)
	Shutdown() error
	Bus() <-chan State
	Rumble(ctx context.Context, lowFreq, highFreq uint16, duration time.Duration) error
	ErrNotify() <-chan error
}

type State struct {
	RightGas float64
	LeftGas  float64
}

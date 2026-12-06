package app

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"raspberry-pi-car/config"
	"raspberry-pi-car/internal/chassis"
	"raspberry-pi-car/internal/hardware"
	"raspberry-pi-car/internal/joystick"
	"raspberry-pi-car/internal/joystick/0xcafed00d"
	goSDL3 "raspberry-pi-car/internal/joystick/go-sdl3"
	"raspberry-pi-car/internal/parkingsensor"
	"raspberry-pi-car/internal/pin"
	"raspberry-pi-car/internal/pwm"
	"slices"

	"periph.io/x/conn/v3/gpio/gpioreg"
	"periph.io/x/conn/v3/i2c"
	"periph.io/x/conn/v3/i2c/i2creg"
)

const (
	parkingSensorAddr = 0x57
)

type Container struct {
	cfg           *config.Config
	shutdownHooks []func() error

	i2cBus              i2c.BusCloser
	parkingSensorI2CDev *i2c.Dev

	pwmControllerRight *pwm.PWM
	pwmControllerLeft  *pwm.PWM

	chassis *chassis.Chassis

	watcher *hardware.Watcher

	joystickDispatcher *joystick.Dispatcher
	joystickListener   *joystick.Listener

	parkingSensor         *parkingsensor.Sensor
	parkingSensorListener *parkingsensor.Listener

	logger *slog.Logger
}

func NewContainer(cfg *config.Config) *Container {
	return &Container{cfg: cfg}
}

func (c *Container) AddShutdownHook(f func() error) {
	c.shutdownHooks = append(c.shutdownHooks, f)
}

func (c *Container) Shutdown() error {
	errs := make([]error, 0, len(c.shutdownHooks))
	for _, h := range slices.Backward(c.shutdownHooks) {
		err := h()
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}

func (c *Container) I2CBus() i2c.BusCloser {
	if c.i2cBus == nil {
		bus, err := i2creg.Open("")
		if err != nil {
			panic(fmt.Errorf("open i2c bus: %w", err))
		}
		c.i2cBus = bus
		c.AddShutdownHook(func() error {
			return c.i2cBus.Close()
		})
	}

	return c.i2cBus
}

func (c *Container) ParkingSensorI2CDev() *i2c.Dev {
	if c.parkingSensorI2CDev == nil {
		c.parkingSensorI2CDev = &i2c.Dev{Addr: parkingSensorAddr, Bus: c.I2CBus()}
	}

	return c.parkingSensorI2CDev
}

func (c *Container) PWMControllerRight() *pwm.PWM {
	if c.pwmControllerRight == nil {
		pwmPinRight := gpioreg.ByName(c.cfg.PWMPinRight)
		if pwmPinRight == nil {
			panic("failed to find pwm pin right")
		}

		c.pwmControllerRight = pwm.New(pin.NewPin(pwmPinRight))
	}

	return c.pwmControllerRight
}

func (c *Container) PWMControllerLeft() *pwm.PWM {
	if c.pwmControllerLeft == nil {
		pwmPinLeft := gpioreg.ByName(c.cfg.PWMPinLeft)
		if pwmPinLeft == nil {
			panic("failed to find pwm pin left")
		}

		c.pwmControllerLeft = pwm.New(pin.NewPin(pwmPinLeft))
	}

	return c.pwmControllerLeft
}

func (c *Container) Chassis() *chassis.Chassis {
	if c.chassis == nil {
		controlPinRight1 := gpioreg.ByName(c.cfg.ControlPinRight1)
		if controlPinRight1 == nil {
			panic("failed to find right control pin 1")
		}

		controlPinRight2 := gpioreg.ByName(c.cfg.ControlPinRight2)
		if controlPinRight2 == nil {
			panic("failed to find right control pin 2")
		}

		controlPinLeft1 := gpioreg.ByName(c.cfg.ControlPinLeft1)
		if controlPinLeft1 == nil {
			panic("failed to find left control pin 1")
		}

		controlPinLeft2 := gpioreg.ByName(c.cfg.ControlPinLeft2)
		if controlPinLeft2 == nil {
			panic("failed to find left control pin 2")
		}

		c.chassis = chassis.New(
			c.PWMControllerRight(),
			c.PWMControllerLeft(),
			pin.NewPin(controlPinRight1),
			pin.NewPin(controlPinRight2),
			pin.NewPin(controlPinLeft1),
			pin.NewPin(controlPinLeft2),
			c.cfg.PWMFrequency,
			c.cfg.MoveDuration,
		)
	}

	return c.chassis
}

func (c *Container) Watcher() *hardware.Watcher {
	if c.watcher == nil {
		c.watcher = hardware.NewWatcher(
			c.Logger().With(slog.String("where", "watcher")),
			c.cfg.Joystick,
		)
	}

	return c.watcher
}

func (c *Container) JoystickDispatcher() *joystick.Dispatcher {
	if c.joystickDispatcher == nil {
		c.joystickDispatcher = joystick.NewDispatcher(
			c.JoystickGoSDL3,
			c.Logger().With(slog.String("where", "dispatcher")),
			c.Watcher().Bus(),
		)
	}

	return c.joystickDispatcher
}

func (c *Container) JoystickListener() *joystick.Listener {
	if c.joystickListener == nil {
		c.joystickListener = joystick.NewListener(
			c.Chassis(),
			c.Logger().With(slog.String("where", "listener")),
			c.JoystickDispatcher().StateBus(),
		)
	}

	return c.joystickListener
}

func (c *Container) Joystick0xcafed00d(device string) (joystick.Joystick, error) {
	id, err := hardware.DeviceID(device)
	if err != nil {
		return nil, err
	}

	return _0xcafed00d.New(
		c.Logger().With(slog.String("where", "joystick 0xcafed00d")),
		id,
		c.cfg.MoveDuration,
	)
}

func (c *Container) JoystickGoSDL3(device string) (joystick.Joystick, error) {
	return goSDL3.New(
		c.Logger().With(slog.String("where", "joystick go SDL3")),
		device,
		c.cfg.MoveDuration,
	)
}

func (c *Container) ParkingSensor() *parkingsensor.Sensor {
	if c.parkingSensor == nil {
		c.parkingSensor = parkingsensor.NewSensor(
			c.ParkingSensorI2CDev(),
			c.Logger().With(slog.String("where", "parking sensor")),
			c.cfg.ParkingSensorPollingPeriod,
		)
	}

	return c.parkingSensor
}

func (c *Container) ParkingSensorListener() *parkingsensor.Listener {
	if c.parkingSensorListener == nil {
		c.parkingSensorListener = parkingsensor.NewListener(
			c.JoystickDispatcher(),
			c.Logger().With(
				slog.String("where", "parking sensor listener"),
			),
			c.ParkingSensor().DistanceBus(),
			parkingsensor.RumbleConfig{
				WarningDistanceMM: c.cfg.WarningDistanceMM,
				FullDistanceMM:    c.cfg.FullDistanceMM,
				Duration:          c.cfg.WarningDuration,
			},
		)
	}

	return c.parkingSensorListener
}

func (c *Container) Logger() *slog.Logger {
	if c.logger == nil {
		c.logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		}))
	}

	return c.logger
}

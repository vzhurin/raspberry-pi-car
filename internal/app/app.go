package app

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"raspberry-pi-car/internal/sdl3"
	"syscall"

	"periph.io/x/host/v3"
)

func Run(c *Container) error {
	sdl3.Init()
	defer sdl3.Terminate()
	if err := sdl3.InitGamepad(); err != nil {
		return err
	}
	if err := sdl3.InitGamepadRumble(); err != nil {
		return err
	}

	// Periph initialization
	if _, err := host.Init(); err != nil {
		return err
	}

	logger := c.Logger().With(slog.String("where", "app"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)

	c.Watcher().Watch(ctx)
	c.JoystickDispatcher().Dispatch(ctx)
	c.JoystickListener().Run(ctx)
	c.ParkingSensor().Run(ctx)

	select {
	case <-quit:
		logger.Info("shutdown signal received")
	case err := <-c.Watcher().ErrNotify():
		logger.Error("watcher error", slog.Any("error", err))
	case err := <-c.JoystickDispatcher().ErrNotify():
		logger.Error("dispatcher error", slog.Any("error", err))
	case err := <-c.JoystickListener().ErrNotify():
		logger.Error("listener error", slog.Any("error", err))
	case err := <-c.ParkingSensor().ErrNotify():
		logger.Error("parking sensor error", slog.Any("error", err))
	}

	logger.Info("shutting down")
	cancel()
	c.Watcher().Shutdown()
	c.JoystickDispatcher().Shutdown()
	c.JoystickListener().Shutdown()
	c.ParkingSensor().Shutdown()

	return nil
}

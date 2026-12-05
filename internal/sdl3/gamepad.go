package sdl3

import (
	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"
)

func InitGamepad() error {
	if err := sdl.Init(sdl.INIT_GAMEPAD); err != nil {
		return err
	}

	return nil
}

var RumbleGamepad func(gamepad uintptr, lowFreq, highFreq uint16, durationMs uint32) uint8

func InitGamepadRumble() error {
	lib, err := purego.Dlopen("libSDL3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}

	purego.RegisterLibFunc(&RumbleGamepad, lib, "SDL_RumbleGamepad")

	return nil
}

package sdl3

import (
	"github.com/Zyko0/go-sdl3/sdl"
)

func InitGamepad() error {
	return sdl.Init(sdl.INIT_GAMEPAD)
}

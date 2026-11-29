package sdl3

import (
	"github.com/Zyko0/go-sdl3/bin/binsdl"
	"github.com/Zyko0/go-sdl3/sdl"
)

func Init() {
	_ = binsdl.Load()
}

func Terminate() {
	binsdl.Load().Unload()
	sdl.Quit()
}

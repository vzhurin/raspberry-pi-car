package sdl3

import (
	"github.com/Zyko0/go-sdl3/bin/binsdl"
	"github.com/Zyko0/go-sdl3/sdl"
)

var unloadSDL func()

func Init() {
	library := binsdl.Load()
	unloadSDL = library.Unload
}

func Terminate() {
	if unloadSDL == nil {
		return
	}

	sdl.Quit()
	unloadSDL()
	unloadSDL = nil
}

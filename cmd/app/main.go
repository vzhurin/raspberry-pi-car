package main

import (
	"raspberry-pi-car/config"
	"raspberry-pi-car/internal/app"
)

func main() {
	cfg, err := config.Init()
	if err != nil {
		panic(err)
	}

	err = app.Run(app.NewContainer(cfg))
	if err != nil {
		panic(err)
	}
}

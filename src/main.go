package main

import (
	"log"
	v1 "magic-girl-game/src/kitex_gen/game/v1/gameservice"
)

func main() {
	svr := v1.NewServer(new(GameServiceImpl))

	err := svr.Run()

	if err != nil {
		log.Println(err.Error())
	}
}

package main

import (
	"log"

	"RAFT_Service/internal/app"
	"RAFT_Service/internal/model"
)

func main() {
	// Filter redundant Bolt cleanup logs before opening the Raft stores.
	log.SetOutput(model.BoltLogFilter{Output: log.Writer()})

	application, err := app.New()
	if err != nil {
		log.Fatal(err)
	}

	if err := application.Run(); err != nil {
		log.Fatal(err)
	}
}

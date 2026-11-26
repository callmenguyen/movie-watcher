package main

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"go-redis-cinema/config"
	"go-redis-cinema/handlers"
	"go-redis-cinema/orchestrator"
)

func main() {
	cfg := config.Load()

	orc, err := orchestrator.New(context.Background(), cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer orc.Close()

	router := handlers.NewRouter(orc, "./static")

	fmt.Printf("HTTP Server listening on :%s\n", cfg.AppPort)
	log.Fatal(http.ListenAndServe(":"+cfg.AppPort, router))
}

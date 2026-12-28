package main

import (
	"context"
	"fmt"
	"log"
	"m2m-services-test/go-backend/gameOfLife"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	startEntries, err := gameOfLife.ReadLifeStart(nil)
	if err != nil {
		log.Println(err)
		fmt.Println("Continue with default built in start life forms")
	} else {
		//log.Println(startEntries)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "3003"
	}

	server := gameOfLife.NewServer(startEntries)
	step := 200 * time.Millisecond
	if value, err := strconv.Atoi(os.Getenv("TICK_INTERVAL_MS")); err == nil && value > 0 {
		step = time.Duration(value) * time.Millisecond
	}
	go server.Run(context.Background(), step)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", server.HandleHealth)
	mux.HandleFunc("/ws", server.HandleWebSocket)

	log.Printf("HTTP server listening on :%s", port)
	log.Printf("WebSocket endpoint: ws://localhost:%s/ws", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

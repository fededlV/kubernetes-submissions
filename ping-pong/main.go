package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	// The counter lives in memory: no more shared file with Log output.
	var mu sync.Mutex
	counter := 0

	mux := http.NewServeMux()

	// Public endpoint (through the Ingress): increments the counter.
	mux.HandleFunc("GET /pingpong", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n := counter
		counter++
		mu.Unlock()
		fmt.Fprintf(w, "pong %d", n)
	})

	// Internal endpoint (used by Log output via the Service): returns the
	// number of pongs WITHOUT incrementing it.
	mux.HandleFunc("GET /pings", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n := counter
		mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "%d", n)
	})

	log.Printf("Listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
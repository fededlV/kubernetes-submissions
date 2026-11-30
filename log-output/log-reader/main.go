package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client with a timeout so a slow ping-pong doesn't hang our handler.
var client = &http.Client{Timeout: 2 * time.Second}

// fetchPings asks the Ping-pong app for the current number of pongs.
func fetchPings(url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)), nil
}

func main() {
	// (A) Same env-var pattern as the writer, plus the port.
	filePath := os.Getenv("LOG_FILE")
	if filePath == "" {
		filePath = "/usr/src/app/files/output.log"
	}
	// Ping-pong is reached through its Service name (Kubernetes DNS).
	pingsURL := os.Getenv("PINGS_URL")
	if pingsURL == "" {
		pingsURL = "http://ping-pong-svc:2345/pings"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	// (B) Register a handler for GET requests.
	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		// (C) Read the WHOLE file on EVERY request.
		data, err := os.ReadFile(filePath)
		if err != nil {
			// (D) The file may not exist yet.
			log.Printf("read error: %v", err)
			http.Error(w, "log file not available yet", http.StatusServiceUnavailable)
			return
		}

		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		last := lines[len(lines)-1]

		// (E) Ask Ping-pong over HTTP instead of reading a shared file.
		count, err := fetchPings(pingsURL)
		if err != nil {
			log.Printf("ping-pong request error: %v", err)
			http.Error(w, "ping-pong not available", http.StatusBadGateway)
			return
		}

		// (F) Send the content back as plain text.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "%s.\nPing / Pongs: %s\n", last, count)
	})

	log.Printf("log-reader listening on :%s, reading %s, pings from %s", port, filePath, pingsURL)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
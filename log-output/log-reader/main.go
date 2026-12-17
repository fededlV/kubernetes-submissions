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

// readInfoFile reads the file that comes from the ConfigMap volume.
// It is read on every request: if the ConfigMap changes, the kubelet
// updates the mounted file and the new content shows up without a restart.
func readInfoFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Printf("info file error: %v", err)
		return "(file not available)"
	}
	return strings.TrimSpace(string(data))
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
	// File mounted from the ConfigMap (information.txt).
	infoFile := os.Getenv("INFO_FILE")
	if infoFile == "" {
		infoFile = "/usr/src/app/config/information.txt"
	}
	// Env variable injected from the ConfigMap. Env vars are read ONCE,
	// when the container starts: a change needs a pod restart.
	message := os.Getenv("MESSAGE")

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

		// (F) Send the content back as plain text, now with the ConfigMap data first.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "file content: %s\n", readInfoFile(infoFile))
		fmt.Fprintf(w, "env variable: MESSAGE=%s\n", message)
		fmt.Fprintf(w, "%s.\nPing / Pongs: %s\n", last, count)
	})

	log.Printf("log-reader listening on :%s, reading %s and %s, pings from %s", port, filePath, infoFile, pingsURL)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
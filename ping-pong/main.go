package main

import (
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	_ "github.com/lib/pq" // registers the "postgres" driver in database/sql
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// databaseURL builds postgres://user:password@host:port/db from env variables.
// url.UserPassword escapes special characters in the password.
func databaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(getEnv("POSTGRES_USER", "postgres"), os.Getenv("POSTGRES_PASSWORD")),
		Host:     net.JoinHostPort(getEnv("POSTGRES_HOST", "localhost"), getEnv("POSTGRES_PORT", "5432")),
		Path:     getEnv("POSTGRES_DB", "pingpong"),
		RawQuery: "sslmode=disable&connect_timeout=5",
	}
	return u.String()
}

// initDB creates the table and its only row. It is safe to run on every
// start: if they already exist, the saved counter is left untouched.
func initDB(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS counter (
		id    INT PRIMARY KEY,
		value BIGINT NOT NULL
	)`); err != nil {
		return err
	}
	_, err := db.Exec(`INSERT INTO counter (id, value) VALUES (1, 0) ON CONFLICT (id) DO NOTHING`)
	return err
}

func main() {
	port := getEnv("PORT", "3000")

	// sql.Open does not connect yet, it only prepares the connection pool.
	db, err := sql.Open("postgres", databaseURL())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Kubernetes does not guarantee that Postgres starts before this app,
	// so we keep trying until the database accepts connections.
	for {
		err := initDB(db)
		if err == nil {
			break
		}
		log.Printf("database not ready, retrying in 2s: %v", err)
		time.Sleep(2 * time.Second)
	}
	log.Print("Connected to the database")

	mux := http.NewServeMux()

	// Public endpoint (through the Ingress): increments the counter.
	// A single UPDATE is atomic, so the mutex is no longer needed.
	mux.HandleFunc("GET /pingpong", func(w http.ResponseWriter, r *http.Request) {
		var n int64
		err := db.QueryRowContext(r.Context(),
			`UPDATE counter SET value = value + 1 WHERE id = 1 RETURNING value - 1`).Scan(&n)
		if err != nil {
			log.Printf("increment error: %v", err)
			http.Error(w, "database not available", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, "pong %d", n)
	})

	// Internal endpoint (used by Log output via the Service): returns the
	// number of pongs WITHOUT incrementing it.
	mux.HandleFunc("GET /pings", func(w http.ResponseWriter, r *http.Request) {
		var n int64
		err := db.QueryRowContext(r.Context(), `SELECT value FROM counter WHERE id = 1`).Scan(&n)
		if err != nil {
			log.Printf("read error: %v", err)
			http.Error(w, "database not available", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "%d", n)
	})

	log.Printf("Listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
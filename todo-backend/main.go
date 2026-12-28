package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "github.com/lib/pq" // registra el driver "postgres" en database/sql
)

// Todo es lo que se guarda y lo que viaja como JSON.
type Todo struct {
	ID      int    `json:"id"`
	Content string `json:"content"`
}

// store guarda los todos en PostgreSQL. El pod no conserva ningún estado.
type store struct {
	db *sql.DB
}

// init crea la tabla si no existe. Se puede ejecutar en cada arranque:
// si la tabla ya está, no toca los datos.
func (s *store) init() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS todos (
		id      INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		content TEXT NOT NULL
	)`)
	return err
}

func (s *store) list(ctx context.Context) ([]Todo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, content FROM todos ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	todos := []Todo{} // no nil: una lista vacía tiene que viajar como [] y no como null
	for rows.Next() {
		var t Todo
		if err := rows.Scan(&t.ID, &t.Content); err != nil {
			return nil, err
		}
		todos = append(todos, t)
	}
	return todos, rows.Err()
}

func (s *store) add(ctx context.Context, content string) (Todo, error) {
	t := Todo{Content: content}
	// $1 es un parámetro: el texto del usuario nunca se concatena al SQL
	// (evita SQL injection). RETURNING devuelve el id que generó la base.
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO todos (content) VALUES ($1) RETURNING id`, content).Scan(&t.ID)
	return t, err
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// mustEnv devuelve el valor de la variable o corta el arranque si falta.
// Toda la config viene de Kubernetes (Deployment / ConfigMap / Secret), no del código.
func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required environment variable %s", key)
	}
	return v
}

func mustInt(key string) int {
	n, err := strconv.Atoi(mustEnv(key))
	if err != nil || n <= 0 {
		log.Fatalf("invalid %s: must be a positive integer", key)
	}
	return n
}

// databaseURL arma postgres://user:password@host:port/db con las variables
// que vienen del ConfigMap y del Secret.
func databaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(mustEnv("POSTGRES_USER"), mustEnv("POSTGRES_PASSWORD")),
		Host:     net.JoinHostPort(mustEnv("POSTGRES_HOST"), mustEnv("POSTGRES_PORT")),
		Path:     mustEnv("POSTGRES_DB"),
		RawQuery: "sslmode=disable&connect_timeout=5",
	}
	return u.String()
}

func main() {
	port := mustEnv("PORT")                   // puerto HTTP del contenedor
	maxLength := mustInt("TODO_MAX_LENGTH")   // largo máximo de un todo
	maxBodyBytes := mustInt("MAX_BODY_BYTES") // tamaño máximo del body de un POST

	// sql.Open todavía no se conecta: solo prepara el pool de conexiones.
	db, err := sql.Open("postgres", databaseURL())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	s := &store{db: db}

	// Postgres puede tardar más que este pod en arrancar: se reintenta.
	for {
		err := s.init()
		if err == nil {
			break
		}
		log.Printf("database not ready, retrying in 2s: %v", err)
		time.Sleep(2 * time.Second)
	}
	log.Print("connected to the database")

	mux := http.NewServeMux()

	// GET /todos -> lista completa en JSON.
	mux.HandleFunc("GET /todos", func(w http.ResponseWriter, r *http.Request) {
		todos, err := s.list(r.Context())
		if err != nil {
			log.Printf("list error: %v", err)
			http.Error(w, "database not available", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusOK, todos)
	})

	// POST /todos con body {"content": "..."} -> crea un todo.
	mux.HandleFunc("POST /todos", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Content string `json:"content"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, int64(maxBodyBytes))
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
			return
		}
		content := strings.TrimSpace(body.Content)
		// Se valida también acá: la validación del navegador se puede saltear con curl.
		if content == "" || utf8.RuneCountInString(content) > maxLength {
			http.Error(w, fmt.Sprintf("content must be 1-%d characters", maxLength), http.StatusBadRequest)
			return
		}
		t, err := s.add(r.Context(), content)
		if err != nil {
			log.Printf("insert error: %v", err)
			http.Error(w, "database not available", http.StatusServiceUnavailable)
			return
		}
		log.Printf("todo created: %d %q", t.ID, t.Content)
		writeJSON(w, http.StatusCreated, t)
	})

	log.Printf("todo-backend listening on :%s (max length %d)", port, maxLength)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
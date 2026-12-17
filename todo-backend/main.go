package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Todo es lo que se guarda y lo que viaja como JSON.
type Todo struct {
	ID      int    `json:"id"`
	Content string `json:"content"`
}

// store guarda los todos en memoria (se pierden si el pod se reinicia;
// más adelante se reemplaza por una base de datos).
type store struct {
	mu     sync.Mutex
	todos  []Todo
	nextID int
}

func (s *store) list() []Todo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Todo, len(s.todos)) // copia: nadie toca el slice interno sin el lock
	copy(out, s.todos)
	return out
}

func (s *store) add(content string) Todo {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	t := Todo{ID: s.nextID, Content: content}
	s.todos = append(s.todos, t)
	return t
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// mustEnv devuelve el valor de la variable o corta el arranque si falta.
// Toda la config viene de Kubernetes (Deployment / ConfigMap), no del código.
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

func main() {
	port := mustEnv("PORT")                   // puerto HTTP del contenedor
	maxLength := mustInt("TODO_MAX_LENGTH")   // largo máximo de un todo
	maxBodyBytes := mustInt("MAX_BODY_BYTES") // tamaño máximo del body de un POST

	s := &store{todos: []Todo{}}
	mux := http.NewServeMux()

	// GET /todos -> lista completa en JSON.
	mux.HandleFunc("GET /todos", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.list())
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
		t := s.add(content)
		log.Printf("todo created: %d %q", t.ID, t.Content)
		writeJSON(w, http.StatusCreated, t)
	})

	log.Printf("todo-backend listening on :%s (max length %d)", port, maxLength)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
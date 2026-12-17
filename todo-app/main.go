package main

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

//go:embed static/index.html
var staticFiles embed.FS

// config reúne TODA la configuración de la app. Nada está escrito en el código:
// cada valor sale de una variable de entorno que define Kubernetes
// (en el Deployment o en el ConfigMap todo-app-config).
type config struct {
	Port         string        // PORT: puerto HTTP del contenedor
	ImageDir     string        // IMAGE_DIR: carpeta (volumen persistente) donde se cachea la imagen
	ImageURL     string        // IMAGE_URL: de dónde se descarga la imagen
	ImageTTL     time.Duration // IMAGE_TTL: cada cuánto se renueva la imagen
	FetchTimeout time.Duration // IMAGE_FETCH_TIMEOUT: timeout de la descarga
	TodosURL     string        // TODOS_API_URL: URL que usa el navegador para la API de todos
	MaxLength    int           // TODO_MAX_LENGTH: largo máximo de un todo (validación en el navegador)
}

// mustEnv devuelve el valor de la variable o corta el arranque si falta.
// Sin valores por defecto escondidos en el código: si falta config, el pod
// falla al arrancar y el error se ve enseguida en `kubectl logs`.
func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required environment variable %s", key)
	}
	return v
}

func mustDuration(key string) time.Duration {
	d, err := time.ParseDuration(mustEnv(key))
	if err != nil {
		log.Fatalf("invalid %s: %v", key, err)
	}
	return d
}

func mustInt(key string) int {
	n, err := strconv.Atoi(mustEnv(key))
	if err != nil || n <= 0 {
		log.Fatalf("invalid %s: must be a positive integer", key)
	}
	return n
}

func loadConfig() config {
	return config{
		Port:         mustEnv("PORT"),
		ImageDir:     mustEnv("IMAGE_DIR"),
		ImageURL:     mustEnv("IMAGE_URL"),
		ImageTTL:     mustDuration("IMAGE_TTL"),
		FetchTimeout: mustDuration("IMAGE_FETCH_TIMEOUT"),
		TodosURL:     mustEnv("TODOS_API_URL"),
		MaxLength:    mustInt("TODO_MAX_LENGTH"),
	}
}

// imageCache guarda la imagen en disco (dentro del volumen persistente).
// La "edad" de la imagen se toma del mtime del archivo, así sobrevive a reinicios del contenedor.
type imageCache struct {
	path       string
	url        string
	ttl        time.Duration
	client     *http.Client
	mu         sync.Mutex
	refreshing bool
}

// fetch descarga una imagen nueva y la escribe de forma atómica (tmp + rename),
// para que nunca se sirva un archivo a medio escribir.
func (c *imageCache) fetch() error {
	resp, err := c.client.Get(c.url) // picsum redirige; el cliente sigue el redirect solo
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("image source responded %s", resp.Status)
	}

	tmp := c.path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	log.Println("Nueva imagen descargada")
	return os.Rename(tmp, c.path)
}

// ensure decide qué hacer en cada request:
//   - si no hay imagen (primer arranque) -> la descarga y espera
//   - si la imagen venció -> sirve la vieja UNA vez más y descarga la nueva en segundo plano
//   - si no venció -> no hace nada
func (c *imageCache) ensure() error {
	info, err := os.Stat(c.path)
	if os.IsNotExist(err) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if _, err := os.Stat(c.path); err == nil {
			return nil // otro request ya la descargó
		}
		return c.fetch()
	}
	if err != nil {
		return err
	}

	if time.Since(info.ModTime()) > c.ttl {
		c.mu.Lock()
		if !c.refreshing {
			c.refreshing = true
			go func() {
				if err := c.fetch(); err != nil {
					log.Printf("Error renovando la imagen: %v", err)
				}
				c.mu.Lock()
				c.refreshing = false
				c.mu.Unlock()
			}()
		}
		c.mu.Unlock()
	}
	return nil
}

func (c *imageCache) handler(w http.ResponseWriter, r *http.Request) {
	if err := c.ensure(); err != nil {
		log.Printf("Error obteniendo la imagen: %v", err)
		http.Error(w, "image not available", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store") // que el navegador no la guarde por su cuenta
	http.ServeFile(w, r, c.path)
}

func main() {
	cfg := loadConfig()

	if err := os.MkdirAll(cfg.ImageDir, 0o755); err != nil {
		log.Fatal(err)
	}

	// El HTML es un template: el navegador no puede leer variables de entorno,
	// así que el servidor le "inyecta" la config (URL de la API, largo máximo).
	page := template.Must(template.ParseFS(staticFiles, "static/index.html"))

	cache := &imageCache{
		path:   filepath.Join(cfg.ImageDir, "image.jpg"),
		url:    cfg.ImageURL,
		ttl:    cfg.ImageTTL,
		client: &http.Client{Timeout: cfg.FetchTimeout},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(w, cfg); err != nil {
			log.Printf("template error: %v", err)
		}
	})
	mux.HandleFunc("/image", cache.handler)

	// Solo para pruebas: simula que el contenedor se cae.
	// Kubernetes lo reinicia y la imagen debería seguir siendo la misma.
	mux.HandleFunc("/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		log.Println("Apagando el contenedor (/shutdown)")
		w.Write([]byte("shutting down\n"))
		go func() {
			time.Sleep(100 * time.Millisecond)
			os.Exit(1)
		}()
	})

	log.Printf("Server started in port %s (images in %s from %s, TTL %s, todos API %s)",
		cfg.Port, cfg.ImageDir, cfg.ImageURL, cfg.ImageTTL, cfg.TodosURL)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		log.Fatal(err)
	}
}
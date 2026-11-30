package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed static
var staticFiles embed.FS

// Configurables por env para poder probar rápido (p. ej. IMAGE_TTL=30s).
var (
	imageURL = getenv("IMAGE_URL", "https://picsum.photos/1200")
	imageTTL = 10 * time.Minute
)

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// imageCache guarda la imagen en disco (dentro del volumen persistente).
// La "edad" de la imagen se toma del mtime del archivo, así sobrevive a reinicios del contenedor.
type imageCache struct {
	path       string
	mu         sync.Mutex
	refreshing bool
}

// fetch descarga una imagen nueva y la escribe de forma atómica (tmp + rename),
// para que nunca se sirva un archivo a medio escribir.
func (c *imageCache) fetch() error {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(imageURL) // picsum redirige; el cliente sigue el redirect solo
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("picsum respondió %s", resp.Status)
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

	if time.Since(info.ModTime()) > imageTTL {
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
	port := getenv("PORT", "8080")
	imageDir := getenv("IMAGE_DIR", "./files")
	if v := os.Getenv("IMAGE_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			log.Fatalf("IMAGE_TTL inválido: %v", err)
		}
		imageTTL = d
	}
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		log.Fatal(err)
	}

	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	cache := &imageCache{path: filepath.Join(imageDir, "image.jpg")}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(static)))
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

	log.Printf("Server started in port %s (images in %s, TTL %s)", port, imageDir, imageTTL)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
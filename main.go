package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

//go:embed frontend/dist
var frontend embed.FS

type serviceInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
}

type containerInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Image  string `json:"image"`
	Status string `json:"status"`
	State  string `json:"state"`
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
}

type availability[T any] struct {
	Available bool   `json:"available"`
	Message   string `json:"message,omitempty"`
	Items     []T    `json:"items"`
}

func main() {
	port := os.Getenv("ORIONF_PORT")
	if port == "" {
		port = "4173"
	}
	if value, err := strconv.Atoi(port); err != nil || value < 1 || value > 65535 {
		log.Fatal("ORIONF_PORT debe estar entre 1 y 65535")
	}
	collector := &collector{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/v1/metrics", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, collector.collect()) })
	mux.HandleFunc("GET /api/v1/system", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, collector.collect()) })
	mux.HandleFunc("GET /api/v1/services", servicesHandler)
	mux.HandleFunc("GET /api/v1/containers", containersHandler)
	mux.Handle("/", spaHandler())
	server := &http.Server{
		Addr: net.JoinHostPort("127.0.0.1", port), Handler: securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("OriónF disponible en http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "Host no permitido", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func spaHandler() http.Handler {
	content, err := fs.Sub(frontend, "frontend/dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(content))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/" {
			if _, err := fs.Stat(content, strings.TrimPrefix(r.URL.Path, "/")); err == nil {
				files.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFileFS(w, r, content, "index.html")
	})
}

func servicesHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, err := exec.LookPath("systemctl"); err != nil {
		writeJSON(w, availability[serviceInfo]{Message: "systemctl no está disponible en este sistema", Items: []serviceInfo{}})
		return
	}
	output, err := exec.CommandContext(ctx, "systemctl", "list-units", "--all", "--type=service", "--no-pager", "--output=json").Output()
	if err != nil {
		writeJSON(w, availability[serviceInfo]{Message: "No se pudo consultar systemd desde este entorno", Items: []serviceInfo{}})
		return
	}
	var raw []struct {
		Unit        string `json:"unit"`
		Description string `json:"description"`
		Load        string `json:"load"`
		Active      string `json:"active"`
		Sub         string `json:"sub"`
	}
	if err := json.Unmarshal(output, &raw); err != nil {
		writeJSON(w, availability[serviceInfo]{Message: "systemd devolvió una respuesta no compatible", Items: []serviceInfo{}})
		return
	}
	items := make([]serviceInfo, 0, len(raw))
	for _, item := range raw {
		items = append(items, serviceInfo{Name: item.Unit, Description: item.Description, Load: item.Load, Active: item.Active, Sub: item.Sub})
	}
	writeJSON(w, availability[serviceInfo]{Available: true, Items: items})
}

func containersHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if _, err := exec.LookPath("docker"); err != nil {
		writeJSON(w, availability[containerInfo]{Message: "Docker no está instalado", Items: []containerInfo{}})
		return
	}
	output, err := exec.CommandContext(ctx, "docker", "ps", "--all", "--no-trunc", "--format={{json .}}").Output()
	if err != nil {
		writeJSON(w, availability[containerInfo]{Message: "Docker no está disponible para este usuario", Items: []containerInfo{}})
		return
	}
	items := make([]containerInfo, 0)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line == "" {
			continue
		}
		var item struct {
			ID     string `json:"ID"`
			Names  string `json:"Names"`
			Image  string `json:"Image"`
			Status string `json:"Status"`
			State  string `json:"State"`
		}
		if json.Unmarshal([]byte(line), &item) == nil {
			items = append(items, containerInfo{ID: item.ID, Name: item.Names, Image: item.Image, Status: item.Status, State: item.State})
		}
	}
	statsOutput, statsErr := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format={{json .}}").Output()
	if statsErr == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(statsOutput)), "\n") {
			var stat struct {
				Name   string `json:"Name"`
				CPU    string `json:"CPUPerc"`
				Memory string `json:"MemUsage"`
			}
			if json.Unmarshal([]byte(line), &stat) != nil {
				continue
			}
			for i := range items {
				if items[i].Name == stat.Name {
					items[i].CPU = stat.CPU
					items[i].Memory = stat.Memory
				}
			}
		}
	}
	writeJSON(w, availability[containerInfo]{Available: true, Items: items})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("No se pudo serializar respuesta: %v", err)
	}
}

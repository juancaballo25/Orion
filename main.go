package main

import (
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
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
	processes := &processCollector{}
	market, err := newMarketplace(marketplaceStatePath())
	if err != nil {
		log.Fatalf("marketplace no disponible: %v", err)
	}
	diagnosticsEngine := newDiagnostics(orionStateDir())
	aiEngine := newAIBridge(orionStateDir())
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/v1/metrics", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, collector.collect()) })
	mux.HandleFunc("GET /api/v1/system", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, collector.collect()) })
	mux.HandleFunc("GET /api/v1/services", servicesHandler)
	mux.HandleFunc("POST /api/v1/services/{unit}/actions", serviceActionHandler)
	mux.HandleFunc("GET /api/v1/processes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, availability[processStats]{Available: true, Items: processes.list()})
	})
	mux.HandleFunc("POST /api/v1/processes/{pid}/actions", processActionHandler)
	mux.HandleFunc("GET /api/v1/docker", dockerOverviewHandler)
	mux.HandleFunc("GET /api/v1/containers", containersHandler)
	mux.HandleFunc("GET /api/v1/containers/{id}/details", containerDetailsHandler)
	mux.HandleFunc("GET /api/v1/containers/{id}/logs", containerLogsHandler)
	mux.HandleFunc("POST /api/v1/containers/{id}/actions", dockerActionHandler)
	mux.HandleFunc("GET /api/v1/images", imagesHandler)
	mux.HandleFunc("POST /api/v1/images/pull", imagePullHandler)
	mux.HandleFunc("POST /api/v1/images/{id}/actions", imageActionHandler)
	mux.HandleFunc("GET /api/v1/marketplace", market.overviewHandler)
	mux.HandleFunc("POST /api/v1/marketplace/{id}/actions", market.actionHandler)
	mux.HandleFunc("GET /api/v1/diagnostics", diagnosticsEngine.overviewHandler)
	mux.HandleFunc("GET /api/v1/diagnostics/history", diagnosticsEngine.historyHandler)
	mux.HandleFunc("POST /api/v1/diagnostics/run", diagnosticsEngine.runHandler)
	mux.HandleFunc("POST /api/v1/diagnostics/repairs", diagnosticsEngine.repairActionHandler)
	mux.HandleFunc("GET /api/v1/ai", aiEngine.overviewHandler)
	mux.HandleFunc("POST /api/v1/ai/config", aiEngine.configHandler)
	mux.HandleFunc("POST /api/v1/ai/chat", func(w http.ResponseWriter, r *http.Request) { aiEngine.chatHandler(diagnosticsEngine, w, r) })
	mux.HandleFunc("POST /api/v1/ai/cancel/{conversation}", aiEngine.cancelHandler)
	mux.Handle("/", spaHandler())
	server := &http.Server{
		Addr: net.JoinHostPort("127.0.0.1", port), Handler: securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("Orión disponible en http://%s", server.Addr)
	if slices.Contains(os.Args[1:], "--open") {
		go func() {
			time.Sleep(700 * time.Millisecond)
			if err := exec.Command("xdg-open", "http://"+server.Addr).Start(); err != nil {
				log.Printf("no se pudo abrir el navegador: %v", err)
			}
		}()
	}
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

type serviceActionRequest struct {
	Action  string `json:"action"`
	Confirm bool   `json:"confirm"`
}

var systemdServiceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@:-]{0,246}\.service$`)

func validServiceAction(action string) bool {
	switch action {
	case "start", "stop", "restart", "enable", "disable":
		return true
	default:
		return false
	}
}

func validSystemdServiceName(name string) bool { return systemdServiceName.MatchString(name) }

func sameOriginRequest(r *http.Request) bool {
	origin, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && origin.Scheme == "http" && origin.Host == r.Host && origin.Path == "" && origin.RawQuery == "" && origin.Fragment == "" && origin.User == nil
}

func serviceActionHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de Orión")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	unit := r.PathValue("unit")
	if !validSystemdServiceName(unit) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_SERVICE", "Nombre de servicio systemd no válido")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var input serviceActionRequest
	if err := decoder.Decode(&input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "La solicitud debe contener un único objeto JSON")
		return
	}
	if !validServiceAction(input.Action) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_ACTION", "Acción de servicio no permitida")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma la operación antes de continuar")
		return
	}
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "SYSTEMCTL_UNAVAILABLE", "systemctl no está disponible")
		return
	}

	log.Printf("systemd operation requested: %s %s", input.Action, unit)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	err = exec.CommandContext(ctx, systemctl, input.Action, unit).Run()
	if err != nil {
		log.Printf("systemd operation failed: %s %s", input.Action, unit)
		if ctx.Err() != nil {
			writeAPIError(w, http.StatusGatewayTimeout, "RESULT_UNKNOWN", "No se pudo confirmar el resultado. Actualiza el estado del servicio antes de repetir la acción")
			return
		}
		writeAPIError(w, http.StatusBadGateway, "ACTION_FAILED", "Systemd rechazó la operación o no se pudo autorizar. Comprueba el estado antes de volver a intentarlo")
		return
	}
	log.Printf("systemd operation completed: %s %s", input.Action, unit)
	writeJSON(w, map[string]any{"success": true, "unit": unit, "action": input.Action})
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}

type processActionRequest struct {
	Signal     string `json:"signal"`
	StartTicks uint64 `json:"startTicks"`
	Confirm    bool   `json:"confirm"`
}

func processActionHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de Orión")
		return
	}
	pid, ok := validProcessPID(r.PathValue("pid"))
	if !ok {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_PID", "PID no válido o protegido")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var input processActionRequest
	if err := decoder.Decode(&input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "La solicitud debe contener un único objeto JSON")
		return
	}
	signal, ok := validProcessSignal(input.Signal)
	if !ok || input.StartTicks == 0 {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_SIGNAL", "Se requiere SIGTERM o SIGKILL y la identidad actual del proceso")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma la terminación antes de continuar")
		return
	}
	log.Printf("process signal requested: pid=%d signal=%s", pid, input.Signal)
	if err := signalProcess(pid, input.StartTicks, signal); err != nil {
		status, code, message := processSignalError(err)
		log.Printf("process signal failed: pid=%d signal=%s err=%v", pid, input.Signal, err)
		writeAPIError(w, status, code, message)
		return
	}
	log.Printf("process signal sent: pid=%d signal=%s", pid, input.Signal)
	writeJSON(w, map[string]any{"success": true, "pid": pid, "signal": input.Signal})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("No se pudo serializar respuesta: %v", err)
	}
}

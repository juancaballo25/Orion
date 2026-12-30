package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Niveles de gravedad. "confirmed" se reserva para hechos objetivamente
// rotos; los umbrales de uso nunca se presentan como fallo confirmado.
const (
	severityConfirmed = "confirmed"
	severityWarning   = "warning"
	severitySuspicion = "suspicion"
)

// Estados de una comprobación individual.
const (
	checkOK          = "ok"          // comprobado, sin incidencias
	checkFindings    = "findings"    // comprobado, con incidencias
	checkUnavailable = "unavailable" // no se pudo comprobar (herramienta, permiso o sensor)
	checkSkipped     = "skipped"     // no aplica en este sistema
)

const (
	confidenceHigh   = "alta"
	confidenceMedium = "media"
	confidenceLow    = "baja"
)

// diagEvidence es un dato real que respalda el diagnóstico.
type diagEvidence struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

// diagRecommendation describe una reparación concreta o un paso manual.
// Las reparaciones ejecutables se registran en repairSpecs; si ID está vacío,
// la recomendación es solo informativa y el motor nunca la ejecutará.
type diagRecommendation struct {
	ID         string   `json:"id,omitempty"`
	Label      string   `json:"label"`
	Steps      []string `json:"steps"`
	Risks      []string `json:"risks,omitempty"`
	Backup     string   `json:"backup,omitempty"`
	Reversible bool     `json:"reversible"`
	Privileged bool     `json:"privileged"`
}

// finding es un problema detectado con evidencia, causa y remedios.
type finding struct {
	ID              string               `json:"id"`
	Category        string               `json:"category"`
	Severity        string               `json:"severity"`
	Title           string               `json:"title"`
	Scope           string               `json:"scope"`
	Evidence        []diagEvidence       `json:"evidence"`
	Cause           string               `json:"cause"`
	Confidence      string               `json:"confidence"`
	Consequences    []string             `json:"consequences"`
	Recommendations []diagRecommendation `json:"recommendations"`
	Detail          string               `json:"detail,omitempty"`
	DetectedAt      time.Time            `json:"detectedAt"`
}

// checkStatus informa del resultado de una comprobación, incluido el motivo
// por el que no pudo ejecutarse.
type checkStatus struct {
	Category string `json:"category"`
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
	TookMs   int64  `json:"tookMs"`
}

// diagRun es una ejecución completa del motor de diagnóstico.
type diagRun struct {
	ID         string         `json:"id"`
	StartedAt  time.Time      `json:"startedAt"`
	FinishedAt time.Time      `json:"finishedAt"`
	TookMs     int64          `json:"tookMs"`
	Findings   []finding      `json:"findings"`
	Checks     []checkStatus  `json:"checks"`
	Counts     map[string]int `json:"counts"`
}

type checkResult struct {
	Status   string
	Message  string
	Findings []finding
}

type diagCheck struct {
	Name     string
	Category string
	Run      func(ctx context.Context) checkResult
}

// diagCategoryLabels mantiene el orden de presentación en la interfaz.
var diagCategoryLabels = []struct{ ID, Label string }{
	{"cpu", "Procesador"},
	{"memory", "Memoria"},
	{"storage", "Almacenamiento"},
	{"temperature", "Temperatura"},
	{"network", "Red"},
	{"services", "Servicios systemd"},
	{"docker", "Docker"},
	{"system", "Sistema"},
	{"security", "Seguridad"},
}

var diagSeverityLabels = map[string]string{
	severityConfirmed: "Confirmado",
	severityWarning:   "Advertencia",
	severitySuspicion: "Sospecha",
}

func categoryLabel(id string) string {
	for _, item := range diagCategoryLabels {
		if item.ID == id {
			return item.Label
		}
	}
	return id
}

// orionStateDir devuelve el directorio de estado de Orión.
// Prioridad: ORIONF_DATA_DIR, XDG_STATE_HOME, ~/.local/state/orionf.
func orionStateDir() string {
	if dir := os.Getenv("ORIONF_DATA_DIR"); dir != "" {
		return dir
	}
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "orionf")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".orionf-state")
	}
	return filepath.Join(home, ".local", "state", "orionf")
}

const (
	maxDiagHistory = 10
	maxRepairLog   = 100
	maxFindings    = 60
)

// diagnosticsState es el estado persistido: últimas ejecuciones e historial
// de reparaciones (auditoría).
type diagnosticsState struct {
	Runs    []diagRun      `json:"runs"`
	Repairs []repairRecord `json:"repairs"`
}

type diagnostics struct {
	mu       sync.Mutex
	running  bool
	current  *diagRun
	runs     []diagRun
	repairs  []repairRecord
	stateDir string
	// checkSample permite inyectar una fuente de muestras en pruebas.
	procSampler func() []processStats
	now         func() time.Time
}

func newDiagnostics(stateDir string) *diagnostics {
	d := &diagnostics{stateDir: stateDir, now: time.Now}
	d.loadState()
	return d
}

func (d *diagnostics) statePath() string { return filepath.Join(d.stateDir, "diagnostics.json") }

func (d *diagnostics) loadState() {
	data, err := os.ReadFile(d.statePath())
	if err != nil {
		return
	}
	var stored diagnosticsState
	if err := json.Unmarshal(data, &stored); err != nil {
		log.Printf("diagnostics state unreadable: %v", err)
		return
	}
	d.runs = stored.Runs
	d.repairs = stored.Repairs
}

func (d *diagnostics) persistLocked() {
	data, err := json.MarshalIndent(diagnosticsState{Runs: d.runs, Repairs: d.repairs}, "", "  ")
	if err != nil {
		log.Printf("diagnostics state not serialized: %v", err)
		return
	}
	if err := os.MkdirAll(d.stateDir, 0o750); err != nil {
		log.Printf("diagnostics state dir not created: %v", err)
		return
	}
	temp := d.statePath() + ".tmp"
	if err := os.WriteFile(temp, data, 0o640); err != nil {
		log.Printf("diagnostics state not written: %v", err)
		return
	}
	if err := os.Rename(temp, d.statePath()); err != nil {
		log.Printf("diagnostics state not committed: %v", err)
	}
}

// diagChecks devuelve el registro de comprobaciones. Cada una es de solo
// lectura y está acotada en tiempo.
func (d *diagnostics) diagChecks() []diagCheck {
	return []diagCheck{
		{Name: "cpu", Category: "cpu", Run: checkCPU},
		{Name: "memory", Category: "memory", Run: checkMemory},
		{Name: "storage", Category: "storage", Run: checkStorage},
		{Name: "temperature", Category: "temperature", Run: checkTemperature},
		{Name: "network", Category: "network", Run: checkNetwork},
		{Name: "services", Category: "services", Run: checkServices},
		{Name: "docker", Category: "docker", Run: checkDocker},
		{Name: "system", Category: "system", Run: checkSystem},
		{Name: "security", Category: "security", Run: checkSecurity},
	}
}

const diagCheckTimeout = 12 * time.Second

// runDiagnostic ejecuta todas las comprobaciones y guarda el resultado.
func (d *diagnostics) runDiagnostic(parent context.Context) diagRun {
	started := d.now()
	run := diagRun{ID: fmt.Sprintf("run-%d", started.UnixNano()), StartedAt: started, Counts: map[string]int{}}
	for _, check := range d.diagChecks() {
		checkStart := time.Now()
		ctx, cancel := context.WithTimeout(parent, diagCheckTimeout)
		result := check.Run(ctx)
		cancel()
		if result.Status == "" {
			result.Status = checkOK
		}
		for i := range result.Findings {
			result.Findings[i].Category = check.Category
			if result.Findings[i].DetectedAt.IsZero() {
				result.Findings[i].DetectedAt = started
			}
		}
		if len(result.Findings) > 0 && result.Status == checkOK {
			result.Status = checkFindings
		}
		run.Findings = append(run.Findings, result.Findings...)
		run.Checks = append(run.Checks, checkStatus{
			Category: check.Category, Status: result.Status,
			Message: result.Message, TookMs: time.Since(checkStart).Milliseconds(),
		})
	}
	sortFindings(run.Findings)
	if len(run.Findings) > maxFindings {
		run.Findings = run.Findings[:maxFindings]
	}
	for _, item := range run.Findings {
		run.Counts[item.Severity]++
	}
	run.FinishedAt = d.now()
	run.TookMs = run.FinishedAt.Sub(started).Milliseconds()

	d.mu.Lock()
	d.runs = append([]diagRun{run}, d.runs...)
	if len(d.runs) > maxDiagHistory {
		d.runs = d.runs[:maxDiagHistory]
	}
	d.current = &run
	d.persistLocked()
	d.mu.Unlock()

	log.Printf("diagnostics run completed: %d findings in %d ms", len(run.Findings), run.TookMs)
	return run
}

func sortFindings(items []finding) {
	rank := map[string]int{severityConfirmed: 0, severityWarning: 1, severitySuspicion: 2}
	sort.SliceStable(items, func(i, j int) bool {
		if rank[items[i].Severity] != rank[items[j].Severity] {
			return rank[items[i].Severity] < rank[items[j].Severity]
		}
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		return items[i].Title < items[j].Title
	})
}

// start lanza un diagnóstico en segundo plano si no hay otro en curso.
func (d *diagnostics) start() bool {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return false
	}
	d.running = true
	d.current = nil
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.running = false
			d.mu.Unlock()
		}()
		run := d.runDiagnostic(context.Background())
		log.Printf("diagnostics finished: %s", run.ID)
	}()
	return true
}

type diagnosticsOverview struct {
	Running  bool             `json:"running"`
	LastRun  *diagRun         `json:"lastRun"`
	Runs     []diagRun        `json:"runs"`
	Repairs  []repairRecord   `json:"repairs"`
	Category []categoryStatus `json:"categories"`
}

type categoryStatus struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status,omitempty"`
}

func (d *diagnostics) overview() diagnosticsOverview {
	d.mu.Lock()
	defer d.mu.Unlock()
	overview := diagnosticsOverview{Running: d.running, Runs: d.runs, Repairs: d.repairs}
	if len(d.runs) > 0 {
		last := d.runs[0]
		overview.LastRun = &last
	}
	latest := map[string]checkStatus{}
	if len(d.runs) > 0 {
		for _, status := range d.runs[0].Checks {
			latest[status.Category] = status
		}
	}
	for _, item := range diagCategoryLabels {
		overview.Category = append(overview.Category, categoryStatus{
			ID: item.ID, Label: item.Label, Status: latest[item.ID].Status,
		})
	}
	return overview
}

// GET /api/v1/diagnostics
func (d *diagnostics) overviewHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, d.overview())
}

// POST /api/v1/diagnostics/run — solo lectura, sin confirmación.
func (d *diagnostics) runHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de Orión")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma el inicio del diagnóstico")
		return
	}
	if !d.start() {
		writeAPIError(w, http.StatusConflict, "DIAGNOSTICS_RUNNING", "Ya hay un diagnóstico en curso")
		return
	}
	log.Printf("diagnostics run requested")
	writeJSON(w, map[string]any{"started": true})
}

// GET /api/v1/diagnostics/history devuelve el historial de ejecuciones.
func (d *diagnostics) historyHandler(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	runs := append([]diagRun(nil), d.runs...)
	d.mu.Unlock()
	writeJSON(w, map[string]any{"items": runs})
}

// diagError permite devolver errores de ejecución como respuesta controlada.
var errDiagnosticsRunning = errors.New("diagnostics already running")

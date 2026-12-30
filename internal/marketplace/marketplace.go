package marketplace

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed manifests/*.json
var manifestFS embed.FS

// ... (rest of the file with adjusted exported names if needed)

type marketPort struct {
	Host      int    `json:"host"`
	Container int    `json:"container"`
	Protocol  string `json:"protocol"`
}

type marketVolume struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type marketInstall struct {
	Method    string            `json:"method"`
	Image     string            `json:"image"`
	Container string            `json:"container"`
	Ports     []marketPort      `json:"ports"`
	Volumes   []marketVolume    `json:"volumes"`
	Env       map[string]string `json:"env"`
	Memory    string            `json:"memory"`
}

type appManifest struct {
	Schema        int           `json:"schema"`
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	Developer     string        `json:"developer"`
	License       string        `json:"license"`
	Repository    string        `json:"repository"`
	Homepage      string        `json:"homepage"`
	Version       string        `json:"version"`
	Category      string        `json:"category"`
	Maintained    bool          `json:"maintained"`
	Compatibility string        `json:"compatibility"`
	Requirements  []string      `json:"requirements"`
	VerifiedOn    string        `json:"verifiedOn"`
	Install       marketInstall `json:"install"`
}

type marketState struct {
	Status    string    `json:"status"` // installed | installing | updating | uninstalling | failed
	Op        string    `json:"op,omitempty"`
	Version   string    `json:"version,omitempty"`
	Step      string    `json:"step,omitempty"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type marketEntry struct {
	App             *appManifest `json:"app"`
	State           marketState  `json:"state"`
	UpdateAvailable bool         `json:"updateAvailable"`
}

type marketplaceOverview struct {
	Available bool          `json:"available"`
	Message   string        `json:"message,omitempty"`
	Apps      []marketEntry `json:"apps"`
}

type marketActionRequest struct {
	Action  string `json:"action"`
	Confirm bool   `json:"confirm"`
	Purge   bool   `json:"purge"`
}

var (
	marketIDPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}$`)
	marketImagePattern     = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?(/[a-z0-9]([a-z0-9._-]*[a-z0-9])?)*(:[A-Za-z0-9_][A-Za-z0-9._-]{0,127})?$`)
	marketVolumePattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	marketContainerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	marketEnvKeyPattern    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	marketMemoryPattern    = regexp.MustCompile(`^[0-9]+[kmg]?$`)
	marketVersionPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	marketDatePattern      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	marketCategories       = map[string]bool{
		"monitorizacion": true, "utilidades": true, "medios": true,
		"productividad": true, "sincronizacion": true, "almacenamiento": true, "redes": true,
	}
	marketMethods     = map[string]bool{"docker": true}
	marketStartStatus = map[string]string{"install": "installing", "update": "updating", "uninstall": "uninstalling"}
)

func validMarketAction(action string) bool {
	switch action {
	case "install", "update", "uninstall":
		return true
	default:
		return false
	}
}

func validateManifest(app *appManifest) error {
	if app.Schema != 1 {
		return fmt.Errorf("schema no soportado: %d", app.Schema)
	}
	if !marketIDPattern.MatchString(app.ID) {
		return fmt.Errorf("id no válido: %q", app.ID)
	}
	for field, value := range map[string]string{
		"name": app.Name, "description": app.Description, "developer": app.Developer,
		"license": app.License, "compatibility": app.Compatibility,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s vacío", field)
		}
	}
	if !marketVersionPattern.MatchString(app.Version) {
		return fmt.Errorf("version no válida: %q", app.Version)
	}
	if !marketDatePattern.MatchString(app.VerifiedOn) {
		return fmt.Errorf("verifiedOn no válido: %q", app.VerifiedOn)
	}
	if !marketCategories[app.Category] {
		return fmt.Errorf("categoría no reconocida: %q", app.Category)
	}
	for _, url := range []string{app.Repository, app.Homepage} {
		if !strings.HasPrefix(url, "https://") {
			return fmt.Errorf("la URL debe usar https://: %q", url)
		}
	}
	if len(app.Requirements) == 0 {
		return errors.New("requirements vacío")
	}
	spec := app.Install
	if !marketMethods[spec.Method] {
		return fmt.Errorf("método de instalación no soportado: %q", spec.Method)
	}
	if !marketImagePattern.MatchString(spec.Image) {
		return fmt.Errorf("imagen no válida: %q", spec.Image)
	}
	imageName := spec.Image[strings.LastIndex(spec.Image, "/")+1:]
	if !strings.Contains(imageName, ":") || strings.HasSuffix(imageName, ":latest") {
		return fmt.Errorf("la imagen debe fijar una versión concreta (no latest): %q", spec.Image)
	}
	if !marketContainerPattern.MatchString(spec.Container) {
		return fmt.Errorf("nombre de contenedor no válido: %q", spec.Container)
	}
	if !marketMemoryPattern.MatchString(spec.Memory) {
		return fmt.Errorf("límite de memoria no válido: %q", spec.Memory)
	}
	if len(spec.Ports) == 0 {
		return errors.New("ports vacío")
	}
	seenPorts := make(map[string]bool)
	for _, port := range spec.Ports {
		if port.Host < 1 || port.Host > 65535 || port.Container < 1 || port.Container > 65535 {
			return fmt.Errorf("puerto fuera de rango: %d:%d", port.Host, port.Container)
		}
		if port.Protocol != "tcp" && port.Protocol != "udp" {
			return fmt.Errorf("protocolo no válido: %q", port.Protocol)
		}
		key := fmt.Sprintf("%d/%s", port.Host, port.Protocol)
		if seenPorts[key] {
			return fmt.Errorf("puerto duplicado: %s", key)
		}
		seenPorts[key] = true
	}
	if len(spec.Volumes) == 0 {
		return errors.New("volumes vacío")
	}
	seenVolumes := make(map[string]bool)
	for _, volume := range spec.Volumes {
		if !marketVolumePattern.MatchString(volume.Name) {
			return fmt.Errorf("nombre de volumen no válido: %q", volume.Name)
		}
		if !strings.HasPrefix(volume.Path, "/") || strings.Contains(volume.Path, "..") {
			return fmt.Errorf("ruta de volumen no válida: %q", volume.Path)
		}
		if seenVolumes[volume.Name] {
			return fmt.Errorf("volumen duplicado: %q", volume.Name)
		}
		seenVolumes[volume.Name] = true
	}
	for key, value := range spec.Env {
		if !marketEnvKeyPattern.MatchString(key) {
			return fmt.Errorf("clave de entorno no válida: %q", key)
		}
		if strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("valor de entorno no válido para %s", key)
		}
	}
	return nil
}

// marketplaceStatePath devuelve la ruta del archivo de estado instalado.
// ORIONF_DATA_DIR tiene prioridad; después XDG_STATE_HOME; por defecto ~/.local/state.
func marketplaceStatePath() string {
	if dir := os.Getenv("ORIONF_DATA_DIR"); dir != "" {
		return filepath.Join(dir, "marketplace.json")
	}
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "orionf", "marketplace.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".orionf-state", "marketplace.json")
	}
	return filepath.Join(home, ".local", "state", "orionf", "marketplace.json")
}

type marketplace struct {
	mu        sync.Mutex
	apps      []*appManifest
	byID      map[string]*appManifest
	states    map[string]marketState
	busy      map[string]bool
	statePath string
}

// loadMarketplaceCatalog lee y valida los manifiestos incrustados.
func loadMarketplaceCatalog() ([]*appManifest, error) {
	entries, err := manifestFS.ReadDir("manifests")
	if err != nil {
		return nil, err
	}
	apps := make([]*appManifest, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := manifestFS.ReadFile("manifests/" + entry.Name())
		if err != nil {
			return nil, err
		}
		var app appManifest
		if err := json.Unmarshal(data, &app); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		if err := validateManifest(&app); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		apps = append(apps, &app)
	}
	if len(apps) == 0 {
		return nil, errors.New("el catálogo está vacío")
	}
	sort.Slice(apps, func(i, j int) bool { return apps[i].Name < apps[j].Name })
	return apps, nil
}

func NewMarketplace(statePath string) (*marketplace, error) {
	apps, err := loadMarketplaceCatalog()
	if err != nil {
		return nil, err
	}
	m := &marketplace{
		apps:      apps,
		byID:      make(map[string]*appManifest, len(apps)),
		states:    make(map[string]marketState),
		busy:      make(map[string]bool),
		statePath: statePath,
	}
	for _, app := range apps {
		m.byID[app.ID] = app
	}
	m.loadState()
	return m, nil
}

func (m *marketplace) loadState() {
	data, err := os.ReadFile(m.statePath)
	if err != nil {
		return
	}
	var stored map[string]marketState
	if err := json.Unmarshal(data, &stored); err != nil {
		log.Printf("marketplace state unreadable: %v", err)
		return
	}
	for id, state := range stored {
		if _, ok := m.byID[id]; !ok {
			continue
		}
		// Una operación interrumpida por un reinicio queda como fallo honesto.
		switch state.Status {
		case "installing", "updating", "uninstalling":
			state.Status = "failed"
			state.Step = ""
			state.Error = "La operación se interrumpió al reiniciar Orión; comprueba el estado en la página Docker antes de repetirla"
			state.UpdatedAt = time.Now().UTC()
		}
		m.states[id] = state
	}
}

func (m *marketplace) persistLocked() {
	data, err := json.MarshalIndent(m.states, "", "  ")
	if err != nil {
		log.Printf("marketplace state not serialized: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(m.statePath), 0o750); err != nil {
		log.Printf("marketplace state dir not created: %v", err)
		return
	}
	temp := m.statePath + ".tmp"
	if err := os.WriteFile(temp, data, 0o640); err != nil {
		log.Printf("marketplace state not written: %v", err)
		return
	}
	if err := os.Rename(temp, m.statePath); err != nil {
		log.Printf("marketplace state not committed: %v", err)
	}
}

func (m *marketplace) setState(id, status, step, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.states[id]
	state.Status = status
	state.Step = step
	state.UpdatedAt = time.Now().UTC()
	if status == "installed" {
		state.Version = m.byID[id].Version
		state.Error = ""
		state.Step = ""
	}
	if message != "" {
		state.Error = message
	}
	if status == "failed" {
		state.Step = ""
	}
	m.states[id] = state
	m.persistLocked()
}

func (m *marketplace) setStep(id, step string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.states[id]
	state.Step = step
	state.UpdatedAt = time.Now().UTC()
	m.states[id] = state
}

func (m *marketplace) clearInstalled(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.states, id)
	m.persistLocked()
}

func (m *marketplace) stateOf(id string) marketState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.states[id]
}

func (m *marketplace) overviewHandler(w http.ResponseWriter, r *http.Request) {
	overview := marketplaceOverview{Apps: make([]marketEntry, 0, len(m.apps))}
	if err := requireDockerEngine(); err != nil {
		overview.Message = dockerFailureMessage(err)
	} else {
		overview.Available = true
	}
	m.mu.Lock()
	for _, app := range m.apps {
		state := m.states[app.ID]
		overview.Apps = append(overview.Apps, marketEntry{
			App:             app,
			State:           state,
			UpdateAvailable: state.Status == "installed" && state.Version != app.Version,
		})
	}
	m.mu.Unlock()
	writeJSON(w, overview)
}

func (m *marketplace) actionHandler(w http.ResponseWriter, r *http.Request) {
	const (
		busyMessage  = "Ya hay una operación en curso para esta aplicación"
		notInstalled = "La aplicación no está instalada"
	)
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de Orión")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	id := r.PathValue("id")
	if !marketIDPattern.MatchString(id) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_APP", "Identificador de aplicación no válido")
		return
	}
	var input marketActionRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if !validMarketAction(input.Action) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_ACTION", "Acción de marketplace no permitida")
		return
	}
	if input.Purge && input.Action != "uninstall" {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_REQUEST", "purge solo se admite al desinstalar")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma la operación antes de continuar")
		return
	}
	app, ok := m.byID[id]
	if !ok {
		writeAPIError(w, http.StatusNotFound, "MARKETPLACE_NOT_FOUND", "La aplicación no está en el catálogo")
		return
	}
	m.mu.Lock()
	if m.busy[id] {
		m.mu.Unlock()
		writeAPIError(w, http.StatusConflict, "OPERATION_IN_PROGRESS", busyMessage)
		return
	}
	state := m.states[id]
	switch input.Action {
	case "install":
		if state.Status == "installed" {
			m.mu.Unlock()
			writeAPIError(w, http.StatusConflict, "ALREADY_INSTALLED", "La aplicación ya está instalada; usa actualizar")
			return
		}
	case "update":
		// Reintento tras un fallo: solo si la versión instalada es conocida.
		ready := state.Status == "installed" || (state.Status == "failed" && state.Version != "")
		if !ready {
			m.mu.Unlock()
			writeAPIError(w, http.StatusConflict, "NOT_INSTALLED", notInstalled)
			return
		}
	case "uninstall":
		if state.Status != "installed" && state.Status != "failed" {
			m.mu.Unlock()
			writeAPIError(w, http.StatusConflict, "NOT_INSTALLED", notInstalled)
			return
		}
	}
	m.mu.Unlock()

	// La comprobación del motor se hace sin retener el bloqueo de estado.
	if err := requireDockerEngine(); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", dockerFailureMessage(err))
		return
	}

	m.mu.Lock()
	if m.busy[id] {
		m.mu.Unlock()
		writeAPIError(w, http.StatusConflict, "OPERATION_IN_PROGRESS", busyMessage)
		return
	}
	opID := fmt.Sprintf("%s-%d", input.Action, time.Now().UnixNano())
	m.states[id] = marketState{
		Status:    marketStartStatus[input.Action],
		Op:        opID,
		Version:   state.Version,
		Step:      "Preparando la operación",
		UpdatedAt: time.Now().UTC(),
	}
	m.persistLocked()
	m.busy[id] = true
	m.mu.Unlock()

	log.Printf("marketplace operation requested: %s %s", input.Action, id)
	go m.runOperation(app, input.Action, input.Purge)
	writeJSON(w, map[string]any{"started": true, "id": id, "action": input.Action, "op": opID})
}

func (m *marketplace) runOperation(app *appManifest, action string, purge bool) {
	ctx, cancel := context.WithTimeout(context.Background(), marketOpTimeout)
	defer cancel()
	step := func(text string) { m.setStep(app.ID, text) }
	var err error
	switch action {
	case "install":
		err = dockerAdapterInstance.Install(ctx, app, step)
	case "update":
		err = dockerAdapterInstance.Update(ctx, app, step)
	case "uninstall":
		err = dockerAdapterInstance.Uninstall(ctx, app, purge, step)
	}
	m.mu.Lock()
	m.busy[app.ID] = false
	m.mu.Unlock()
	if err != nil {
		log.Printf("marketplace operation failed: %s %s: %v", action, app.ID, err)
		m.setState(app.ID, "failed", "", marketplaceFailureMessage(err))
		return
	}
	log.Printf("marketplace operation completed: %s %s", action, app.ID)
	if action == "uninstall" {
		m.clearInstalled(app.ID)
		return
	}
	m.setState(app.ID, "installed", "", "")
}

func marketplaceFailureMessage(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "La operación superó el tiempo límite; comprueba el estado en la página Docker antes de repetirla"
	}
	return dockerFailureMessage(err)
}

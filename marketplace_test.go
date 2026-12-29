package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newTestMarketplace(t *testing.T) *marketplace {
	t.Helper()
	m, err := newMarketplace(filepath.Join(t.TempDir(), "marketplace.json"))
	if err != nil {
		t.Fatalf("newMarketplace: %v", err)
	}
	return m
}

func TestEmbeddedCatalogLoadsAndValidates(t *testing.T) {
	apps, err := loadMarketplaceCatalog()
	if err != nil {
		t.Fatalf("loadMarketplaceCatalog: %v", err)
	}
	if len(apps) < 5 {
		t.Fatalf("catálogo demasiado pequeño: %d apps", len(apps))
	}
	seen := map[string]bool{}
	for _, app := range apps {
		if seen[app.ID] {
			t.Errorf("id duplicado: %s", app.ID)
		}
		seen[app.ID] = true
		if app.Version == "" || app.Developer == "" || app.License == "" || app.Repository == "" {
			t.Errorf("%s: ficha incompleta", app.ID)
		}
		if strings.Contains(app.Install.Image, ":latest") {
			t.Errorf("%s: imagen sin versión fijada: %s", app.ID, app.Install.Image)
		}
		if app.Install.Method != "docker" {
			t.Errorf("%s: método inesperado %q", app.ID, app.Install.Method)
		}
	}
}

func TestValidateManifestRejectsUnsafeSpecs(t *testing.T) {
	base := appManifest{
		Schema: 1, ID: "demo", Name: "Demo", Description: "d", Developer: "dev",
		License: "MIT", Repository: "https://example.com/repo", Homepage: "https://example.com",
		Version: "1.0.0", Category: "utilidades", Maintained: true,
		Compatibility: "Linux", Requirements: []string{"Docker"}, VerifiedOn: "2026-12-28",
		Install: marketInstall{
			Method: "docker", Image: "example/demo:1.0.0", Container: "orionf-demo",
			Ports:   []marketPort{{Host: 8080, Container: 8080, Protocol: "tcp"}},
			Volumes: []marketVolume{{Name: "orionf-demo-data", Path: "/data"}},
			Env:     map[string]string{}, Memory: "256m",
		},
	}
	if err := validateManifest(&base); err != nil {
		t.Fatalf("manifiesto base rechazado: %v", err)
	}

	cases := map[string]func(a *appManifest){
		"latest":      func(a *appManifest) { a.Install.Image = "example/demo:latest" },
		"sin tag":     func(a *appManifest) { a.Install.Image = "example/demo" },
		"categoría":   func(a *appManifest) { a.Category = "malicia" },
		"http":        func(a *appManifest) { a.Repository = "http://example.com" },
		"sin puertos": func(a *appManifest) { a.Install.Ports = nil },
		"puerto 0":    func(a *appManifest) { a.Install.Ports = []marketPort{{Host: 0, Container: 80, Protocol: "tcp"}} },
		"protocolo":   func(a *appManifest) { a.Install.Ports[0].Protocol = "sctp" },
		"vol relativo": func(a *appManifest) {
			a.Install.Volumes = []marketVolume{{Name: "orionf-demo-data", Path: "data"}}
		},
		"vol traversal": func(a *appManifest) {
			a.Install.Volumes = []marketVolume{{Name: "orionf-demo-data", Path: "/data/../etc"}}
		},
		"contenedor": func(a *appManifest) { a.Install.Container = "demo; rm -rf /" },
		"memoria":    func(a *appManifest) { a.Install.Memory = "unlimited" },
		"schema":     func(a *appManifest) { a.Schema = 2 },
		"fecha":      func(a *appManifest) { a.VerifiedOn = "28-12-2026" },
		"env":        func(a *appManifest) { a.Install.Env = map[string]string{"BAD KEY": "v"} },
	}
	for name, mutate := range cases {
		app := base
		mutate(&app)
		if err := validateManifest(&app); err == nil {
			t.Errorf("%s: manifiesto inseguro aceptado", name)
		}
	}
}

func TestRunArgsAreBuiltFromManifestOnly(t *testing.T) {
	apps, err := loadMarketplaceCatalog()
	if err != nil {
		t.Fatalf("loadMarketplaceCatalog: %v", err)
	}
	app := apps[0]
	args := runArgs(app)
	if args[0] != "run" || args[len(args)-1] != app.Install.Image {
		t.Fatalf("argumentos inesperados: %v", args)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, fmt.Sprintf("-p %d:", app.Install.Ports[0].Host)) {
		t.Errorf("falta el mapeo de puertos: %s", joined)
	}
	if !strings.Contains(joined, "-m "+app.Install.Memory) {
		t.Errorf("falta el límite de memoria: %s", joined)
	}
	for _, flag := range []string{"--rm", "-v /", "--privileged"} {
		if strings.Contains(joined, flag) {
			t.Errorf("argumento no permitido presente: %s", flag)
		}
	}
	if got := runArgs(app); !reflect.DeepEqual(got, args) {
		t.Error("los argumentos no son deterministas")
	}
}

func TestMarketplaceStateSurvivesRestartAndInterruptedOpsFailHonestly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marketplace.json")
	interrupted := `{"uptime-kuma":{"status":"installing","step":"Descargando la imagen","updatedAt":"2026-12-28T00:00:00Z"},"navidrome":{"status":"installed","version":"0.66.0","updatedAt":"2026-12-28T00:00:00Z"}}`
	if err := os.WriteFile(path, []byte(interrupted), 0o600); err != nil {
		t.Fatalf("write state: %v", err)
	}
	m, err := newMarketplace(path)
	if err != nil {
		t.Fatalf("newMarketplace: %v", err)
	}
	if state := m.stateOf("uptime-kuma"); state.Status != "failed" || state.Error == "" {
		t.Errorf("operación interrumpida no quedó como fallo honesto: %+v", state)
	}
	if state := m.stateOf("navidrome"); state.Status != "installed" || state.Version != "0.66.0" {
		t.Errorf("estado instalado perdido: %+v", state)
	}
	if state := m.stateOf("invented-app"); state.Status != "" {
		t.Error("se conservó estado de una app que ya no está en el catálogo")
	}

	m.setState("navidrome", "installed", "", "")
	reloaded, err := newMarketplace(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if state := reloaded.stateOf("navidrome"); state.Status != "installed" {
		t.Errorf("estado no persistido: %+v", state)
	}
}

func marketRequest(t *testing.T, m *marketplace, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/marketplace/"+id+"/actions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:4173")
	req.Host = "127.0.0.1:4173"
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	m.actionHandler(rec, req)
	return rec
}

func errorCodes(t *testing.T, rec *httptest.ResponseRecorder) (int, string) {
	t.Helper()
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("respuesta no JSON: %s", rec.Body.String())
	}
	return rec.Code, payload.Error.Code
}

func TestMarketplaceActionValidation(t *testing.T) {
	m := newTestMarketplace(t)

	cases := []struct {
		name   string
		id     string
		body   string
		host   string
		origin string
		want   int
		code   string
	}{
		{"origen ajeno", "homepage", `{"action":"install","confirm":true}`, "127.0.0.1:4173", "http://evil.example", http.StatusForbidden, "ORIGIN_REJECTED"},
		{"app desconocida", "no-existe", `{"action":"install","confirm":true}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusNotFound, "MARKETPLACE_NOT_FOUND"},
		{"id inválido", "../../etc", `{"action":"install","confirm":true}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusUnprocessableEntity, "INVALID_APP"},
		{"acción inválida", "homepage", `{"action":"format","confirm":true}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusUnprocessableEntity, "INVALID_ACTION"},
		{"sin confirmación", "homepage", `{"action":"install"}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED"},
		{"purge indebido", "homepage", `{"action":"install","confirm":true,"purge":true}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"no instalada", "homepage", `{"action":"update","confirm":true}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusConflict, "NOT_INSTALLED"},
		{"JSON desconocido", "homepage", `{"action":"install","confirm":true,"root":true}`, "127.0.0.1:4173", "http://127.0.0.1:4173", http.StatusBadRequest, "INVALID_REQUEST"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/marketplace/"+tc.id+"/actions", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", tc.origin)
			req.Host = tc.host
			req.SetPathValue("id", tc.id)
			rec := httptest.NewRecorder()
			m.actionHandler(rec, req)
			status, code := errorCodes(t, rec)
			if status != tc.want || code != tc.code {
				t.Errorf("got %d/%s; want %d/%s", status, code, tc.want, tc.code)
			}
		})
	}
}

func TestMarketplaceActionRequiresDocker(t *testing.T) {
	m := newTestMarketplace(t)
	// Sin docker en el PATH la operación debe rechazarse, nunca simularse.
	t.Setenv("PATH", t.TempDir())
	rec := marketRequest(t, m, "homepage", `{"action":"install","confirm":true}`)
	status, code := errorCodes(t, rec)
	if status != http.StatusServiceUnavailable || code != "DOCKER_UNAVAILABLE" {
		t.Errorf("got %d/%s; want 503/DOCKER_UNAVAILABLE", status, code)
	}
	if state := m.stateOf("homepage"); state.Status != "" {
		t.Errorf("estado modificado sin llegar a ejecutar nada: %+v", state)
	}
}

func TestMarketplaceOverviewReportsCatalogAndState(t *testing.T) {
	m := newTestMarketplace(t)
	m.setState("uptime-kuma", "installed", "", "")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/marketplace", nil)
	rec := httptest.NewRecorder()
	m.overviewHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var overview marketplaceOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil {
		t.Fatalf("payload inválido: %v", err)
	}
	if len(overview.Apps) < 5 {
		t.Errorf("apps devueltas: %d", len(overview.Apps))
	}
	for _, entry := range overview.Apps {
		if entry.App == nil || entry.App.ID == "" {
			t.Error("entrada sin manifiesto")
		}
		switch entry.App.ID {
		case "uptime-kuma":
			if entry.State.Status != "installed" || entry.UpdateAvailable {
				t.Errorf("uptime-kuma: %+v", entry)
			}
		case "navidrome":
			if entry.UpdateAvailable {
				t.Error("navidrome no está instalada y no debe marcar actualización")
			}
		}
	}
	if overview.Apps[0].App.Name > overview.Apps[len(overview.Apps)-1].App.Name {
		t.Error("el catálogo no viene ordenado por nombre")
	}
}

func TestMarketplaceUpdateAvailableWhenInstalledVersionDiffers(t *testing.T) {
	m := newTestMarketplace(t)
	m.mu.Lock()
	m.states["uptime-kuma"] = marketState{Status: "installed", Version: "2.5.10"}
	m.mu.Unlock()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/marketplace", nil)
	rec := httptest.NewRecorder()
	m.overviewHandler(rec, req)
	var overview marketplaceOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil {
		t.Fatalf("payload inválido: %v", err)
	}
	found := false
	for _, entry := range overview.Apps {
		if entry.App.ID == "uptime-kuma" {
			found = true
			if !entry.UpdateAvailable {
				t.Error("debería marcar actualización disponible")
			}
		}
	}
	if !found {
		t.Fatal("uptime-kuma no aparece en el catálogo")
	}
}

func TestMarketplaceRejectsDuplicateOperations(t *testing.T) {
	m := newTestMarketplace(t)
	m.mu.Lock()
	m.busy["homepage"] = true
	m.mu.Unlock()
	t.Setenv("PATH", t.TempDir())

	rec := marketRequest(t, m, "homepage", `{"action":"install","confirm":true}`)
	status, code := errorCodes(t, rec)
	if status != http.StatusConflict || code != "OPERATION_IN_PROGRESS" {
		t.Errorf("got %d/%s; want 409/OPERATION_IN_PROGRESS", status, code)
	}
}

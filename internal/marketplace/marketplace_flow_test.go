package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeDocker instala un ejecutable "docker" falso en PATH para ejercitar el
// flujo completo del marketplace sin motor real. No sustituye a una prueba con
// Docker de verdad: cubre la orquestación, el estado y los argumentos.
func fakeDocker(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "` + log + `"
case "$1" in
  inspect) printf 'running\n' ;;
esac
exit 0
`
	bin := filepath.Join(dir, "docker")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("fake docker: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DOCKER_LOG", log)
	return log
}

func waitForStatus(t *testing.T, m *marketplace, id string, want ...string) marketState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		state := m.stateOf(id)
		for _, candidate := range want {
			if state.Status == candidate {
				return state
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	state := m.stateOf(id)
	t.Fatalf("estado final inesperado para %s: %+v (esperaba %v)", id, state, want)
	return state
}

func marketCall(t *testing.T, m *marketplace, id, body string) (int, string) {
	t.Helper()
	return errorCodes(t, marketRequest(t, m, id, body))
}

func TestMarketplaceInstallUpdateUninstallFlow(t *testing.T) {
	log := fakeDocker(t)
	m := newTestMarketplace(t)
	const id = "homepage"

	// Instalar
	if status, code := marketCall(t, m, id, `{"action":"install","confirm":true}`); status != http.StatusOK || code != "" {
		t.Fatalf("instalación rechazada: %d %s", status, code)
	}
	state := waitForStatus(t, m, id, "installed", "failed")
	if state.Status != "installed" {
		t.Fatalf("instalación fallida: %+v", state)
	}
	if state.Version != "2.11.0" || state.Op == "" {
		t.Errorf("estado instalado incompleto: %+v", state)
	}

	// Actualizar
	if status, code := marketCall(t, m, id, `{"action":"update","confirm":true}`); status != http.StatusOK || code != "" {
		t.Fatalf("actualización rechazada: %d %s", status, code)
	}
	if state := waitForStatus(t, m, id, "installed", "failed"); state.Status != "installed" {
		t.Fatalf("actualización fallida: %+v", state)
	}

	// Desinstalar conservando los datos
	if status, code := marketCall(t, m, id, `{"action":"uninstall","confirm":true}`); status != http.StatusOK || code != "" {
		t.Fatalf("desinstalación rechazada: %d %s", status, code)
	}
	waitForStatus(t, m, id, "")
	if state := m.stateOf(id); state.Status != "" {
		t.Errorf("la entrada debía borrarse: %+v", state)
	}

	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("log del docker falso: %v", err)
	}
	joined := string(calls)
	for _, want := range []string{
		"pull ghcr.io/gethomepage/homepage:v2.11.0",
		"volume create orionf-homepage-config",
		"run -d --name orionf-homepage --restart unless-stopped",
		"-p 3000:3000/tcp",
		"-v orionf-homepage-config:/app/config",
		"-m 512m",
		"rm -f orionf-homepage",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("falta la llamada %q en:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "volume rm") {
		t.Error("sin purga no debe eliminarse ningún volumen")
	}
	if strings.Contains(joined, "--privileged") || strings.Contains(joined, "sh -c") {
		t.Error("argumento peligroso en las llamadas a Docker")
	}
}

func TestMarketplaceUninstallPurgeRemovesVolumes(t *testing.T) {
	log := fakeDocker(t)
	m := newTestMarketplace(t)
	const id = "navidrome"

	if status, code := marketCall(t, m, id, `{"action":"install","confirm":true}`); status != http.StatusOK {
		t.Fatalf("instalación rechazada: %d %s", status, code)
	}
	if state := waitForStatus(t, m, id, "installed", "failed"); state.Status != "installed" {
		t.Fatalf("instalación fallida: %+v", state)
	}
	if status, code := marketCall(t, m, id, `{"action":"uninstall","confirm":true,"purge":true}`); status != http.StatusOK {
		t.Fatalf("purge rechazado: %d %s", status, code)
	}
	waitForStatus(t, m, id, "")

	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("log del docker falso: %v", err)
	}
	for _, want := range []string{"volume rm orionf-navidrome-data", "volume rm orionf-navidrome-music"} {
		if !strings.Contains(string(calls), want) {
			t.Errorf("falta %q en:\n%s", want, calls)
		}
	}
}

func TestMarketplaceRecordsProgressAndPersistsState(t *testing.T) {
	fakeDocker(t)
	m := newTestMarketplace(t)
	const id = "uptime-kuma"

	if status, code := marketCall(t, m, id, `{"action":"install","confirm":true}`); status != http.StatusOK {
		t.Fatalf("instalación rechazada: %d %s", status, code)
	}
	waitForStatus(t, m, id, "installed", "failed")

	data, err := os.ReadFile(m.statePath)
	if err != nil {
		t.Fatalf("estado no escrito: %v", err)
	}
	var stored map[string]marketState
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("estado ilegible: %v", err)
	}
	if stored[id].Status != "installed" || stored[id].Version != "2.5.13" {
		t.Errorf("estado persistido inesperado: %+v", stored[id])
	}

	// La interfaz reconsulta el mismo estado tras reiniciar el proceso.
	reloaded, err := newMarketplace(m.statePath)
	if err != nil {
		t.Fatalf("recarga: %v", err)
	}
	if state := reloaded.stateOf(id); state.Status != "installed" {
		t.Errorf("estado perdido tras recargar: %+v", state)
	}
}

func TestMarketplaceRejectsSecondOperationWhileBusy(t *testing.T) {
	fakeDocker(t)
	m := newTestMarketplace(t)
	const id = "syncthing"

	m.mu.Lock()
	m.busy[id] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.busy[id] = false
		m.mu.Unlock()
	}()

	status, code := marketCall(t, m, id, `{"action":"install","confirm":true}`)
	if status != http.StatusConflict || code != "OPERATION_IN_PROGRESS" {
		t.Errorf("got %d/%s; want 409/OPERATION_IN_PROGRESS", status, code)
	}
}

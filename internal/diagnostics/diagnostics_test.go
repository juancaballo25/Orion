package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidRepairRequest(t *testing.T) {
	valid := []repairRequest{
		{Action: "service-restart", Target: "nginx.service", Confirm: true},
		{Action: "docker-start", Target: "abcdef1234567890", Confirm: true},
		{Action: "docker-container-diagnostics", Target: "abcdef1234567890", Confirm: true},
		{Action: "packages-refresh-dpkg", Confirm: true},
	}
	for _, request := range valid {
		if !validRepairRequest(request) {
			t.Errorf("valid request rejected: %+v", request)
		}
	}

	invalid := []repairRequest{
		{Action: "service-restart", Target: "nginx;rm -rf /", Confirm: true},
		{Action: "shell", Target: "id", Confirm: true},
		{Action: "docker-start", Target: "../../root", Confirm: true},
		{Action: "packages-refresh-dpkg", Target: "apt update", Confirm: true},
	}
	for _, request := range invalid {
		if validRepairRequest(request) {
			t.Errorf("invalid request accepted: %+v", request)
		}
	}
}

func TestRepairRequiresExplicitConfirmation(t *testing.T) {
	d := newDiagnostics(t.TempDir())
	request := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/repairs", strings.NewReader(`{"action":"service-restart","target":"nginx.service","confirm":false}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://127.0.0.1:4173")
	request.Host = "127.0.0.1:4173"
	response := httptest.NewRecorder()
	d.repairActionHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422", response.Code)
	}
	if !strings.Contains(response.Body.String(), "CONFIRMATION_REQUIRED") {
		t.Errorf("missing confirmation code: %s", response.Body.String())
	}
}

func TestRepairRejectsUnknownFieldsAndForeignOrigin(t *testing.T) {
	d := newDiagnostics(t.TempDir())
	request := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/repairs", strings.NewReader(`{"action":"shell","target":"id","confirm":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://example.invalid")
	request.Host = "127.0.0.1:4173"
	response := httptest.NewRecorder()
	d.repairActionHandler(response, request)
	if response.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403", response.Code)
	}
}

func TestDiagnosticsControlledChecks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	memory := checkMemory(ctx)
	if memory.Status == "" {
		t.Error("memory check returned no status")
	}
	storage := checkStorage(ctx)
	if storage.Status == "" {
		t.Error("storage check returned no status")
	}
	temperature := checkTemperature(ctx)
	if temperature.Status == "" {
		t.Error("temperature check returned no status")
	}
	docker := checkDocker(ctx)
	if docker.Status != checkUnavailable && docker.Status != checkFindings && docker.Status != checkOK {
		t.Errorf("unexpected Docker status: %s", docker.Status)
	}
}

func TestDiagnosticsRunAndPersistence(t *testing.T) {
	d := newDiagnostics(t.TempDir())
	run := d.runDiagnostic(context.Background())
	if run.ID == "" || run.StartedAt.IsZero() || run.FinishedAt.IsZero() {
		t.Fatalf("incomplete run: %+v", run)
	}
	if len(run.Checks) != 9 {
		t.Errorf("got %d checks, want 9", len(run.Checks))
	}
	reloaded := newDiagnostics(d.stateDir)
	if len(reloaded.runs) == 0 {
		t.Error("diagnostic run was not persisted")
	}
}

func TestDiagnosticsRunRequiresConfirmation(t *testing.T) {
	d := newDiagnostics(t.TempDir())
	request := httptest.NewRequest(http.MethodPost, "/api/v1/diagnostics/run", strings.NewReader(`{"confirm":false}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://127.0.0.1:4173")
	request.Host = "127.0.0.1:4173"
	response := httptest.NewRecorder()
	d.runHandler(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422", response.Code)
	}
}

func TestSortFindingsNeverChangesConfirmedStatus(t *testing.T) {
	items := []finding{
		{Severity: severityWarning, Title: "A", Category: "cpu"},
		{Severity: severityConfirmed, Title: "B", Category: "memory"},
		{Severity: severitySuspicion, Title: "C", Category: "network"},
	}
	sortFindings(items)
	if items[0].Severity != severityConfirmed {
		t.Errorf("confirmed finding should sort first: %+v", items)
	}
}

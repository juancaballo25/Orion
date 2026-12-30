package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRedactAIText(t *testing.T) {
	text := `password=mi-clave token="abc123" Authorization: Bearer xyz.123.secret secret='no-compartir'`
	redacted := RedactAIText(text)
	for _, secret := range []string{"mi-clave", "abc123", "xyz.123.secret", "no-compartir"} {
		if strings.Contains(redacted, secret) {
			t.Errorf("secret leaked: %q in %q", secret, redacted)
		}
	}
	if !strings.Contains(redacted, "[REDACTADO]") {
		t.Errorf("missing redaction marker: %q", redacted)
	}
}

func TestValidLocalAIEndpoint(t *testing.T) {
	valid := []string{"http://127.0.0.1:4096/v1", "http://localhost:4096/v1", "https://127.0.0.1:4096/v1"}
	for _, endpoint := range valid {
		if !validLocalAIEndpoint(endpoint) {
			t.Errorf("valid endpoint rejected: %s", endpoint)
		}
	}
	invalid := []string{"https://example.com/v1", "http://0.0.0.0:4096/v1", "http://user:pass@127.0.0.1:4096/v1", "javascript:alert(1)", "file:///tmp/x"}
	for _, endpoint := range invalid {
		if validLocalAIEndpoint(endpoint) {
			t.Errorf("invalid endpoint accepted: %s", endpoint)
		}
	}
}

func TestOpenCodeProviderMissingAndStatus(t *testing.T) {
	provider := &openCodeProvider{baseURL: "http://127.0.0.1:1/v1", httpClient: &http.Client{Timeout: 100 * time.Millisecond}}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	status := provider.Status(ctx)
	if status.Available {
		t.Error("closed local endpoint marked available")
	}
	if status.Message == "" {
		t.Error("missing unavailable explanation")
	}
}

func TestOpenCodeProviderInvalidAndValidResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		if r.URL.Path == "/chat/completions" {
			var payload map[string]any
			_ = jsonDecoder(r, &payload)
			content := r.Header.Get("X-Test-Invalid")
			_ = content
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"test","choices":[{"message":{"content":"{\"summary\":\"Sin cambios confirmados\",\"facts\":[],\"hypotheses\":[\"Revisar ruta\"],\"recommendations\":[],\"commands\":[],\"evidenceRefs\":[]}"}}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	provider := &openCodeProvider{baseURL: server.URL, model: "test-model", httpClient: server.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	status := provider.Status(ctx)
	if !status.Available {
		t.Errorf("httptest provider unavailable: %+v", status)
	}
	response, err := provider.Chat(ctx, aiChatRequest{Message: "Explica el diagnóstico", Context: map[string]any{"check": "memory"}})
	if err != nil {
		t.Fatalf("valid response rejected: %v", err)
	}
	if response.Summary != "Sin cambios confirmados" {
		t.Errorf("unexpected response: %+v", response)
	}
	if len(response.Hypotheses) != 1 {
		t.Errorf("hypothesis lost: %+v", response)
	}
}

func jsonDecoder(r *http.Request, target any) error {
	return json.NewDecoder(r.Body).Decode(target)
}

func TestOpenCodeProviderRejectsInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Esto no es JSON"}}]}`))
	}))
	defer server.Close()
	provider := &openCodeProvider{baseURL: server.URL, httpClient: server.Client()}
	_, err := provider.Chat(context.Background(), aiChatRequest{Message: "hola", Context: map[string]any{}})
	if err == nil || !strings.Contains(err.Error(), "estructura inválida") {
		t.Errorf("invalid response accepted: %v", err)
	}
}

func TestAICannotExecuteSystemOperations(t *testing.T) {
	response := aiChatResponse{Summary: "Sugerencia", Commands: []aiCommandProposal{{Command: "systemctl restart nginx", Effect: "Reinicia nginx", Risk: "Interrupción", NeedsConfirmation: true}}}
	if !response.Commands[0].NeedsConfirmation {
		t.Error("AI command proposal is not marked as requiring confirmation")
	}
	if validRepairRequest(repairRequest{Action: "shell", Target: response.Commands[0].Command, Confirm: false}) {
		t.Error("AI output became a shell repair")
	}
}

func TestAIContextUsesOnlyDiagnosticData(t *testing.T) {
	d := newDiagnostics(t.TempDir())
	contextData := aiContextData(d, "network.no-route")
	contextDataText := mustJSON(t, contextData)
	for _, forbidden := range []string{"password", "authorization", "docker.sock", "vault", "private_key"} {
		if strings.Contains(strings.ToLower(contextDataText), forbidden) {
			t.Errorf("forbidden context: %s", forbidden)
		}
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	return string(data)
}

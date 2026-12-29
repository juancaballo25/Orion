package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// aiProvider define un proveedor desacoplado de la lógica de Orión.
// Los proveedores reciben únicamente contexto de lectura ya redactado.
type aiProvider interface {
	Status(ctx context.Context) aiStatus
	Chat(ctx context.Context, request aiChatRequest) (aiChatResponse, error)
}

type aiStatus struct {
	Configured bool   `json:"configured"`
	Available  bool   `json:"available"`
	Provider   string `json:"provider"`
	Endpoint   string `json:"endpoint,omitempty"`
	Message    string `json:"message,omitempty"`
}

type aiChatRequest struct {
	Message        string `json:"message"`
	Context        any    `json:"context,omitempty"`
	FindingID      string `json:"findingId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
}

type aiChatResponse struct {
	ID              string              `json:"id"`
	Summary         string              `json:"summary"`
	Facts           []string            `json:"facts,omitempty"`
	Hypotheses      []string            `json:"hypotheses,omitempty"`
	Recommendations []string            `json:"recommendations,omitempty"`
	Commands        []aiCommandProposal `json:"commands,omitempty"`
	EvidenceRefs    []string            `json:"evidenceRefs,omitempty"`
	Raw             string              `json:"-"`
}

type aiCommandProposal struct {
	Command           string `json:"command"`
	Effect            string `json:"effect"`
	Risk              string `json:"risk"`
	NeedsConfirmation bool   `json:"needsConfirmation"`
}

type aiMessage struct {
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Content   string          `json:"content,omitempty"`
	Response  *aiChatResponse `json:"response,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	Redacted  bool            `json:"redacted,omitempty"`
}

type aiConversation struct {
	ID        string      `json:"id"`
	Messages  []aiMessage `json:"messages"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

type aiState struct {
	Provider          string `json:"provider,omitempty"`
	BaseURL           string `json:"baseUrl,omitempty"`
	Model             string `json:"model,omitempty"`
	Enabled           bool   `json:"enabled"`
	SentContextNotice bool   `json:"sentContextNotice"`
}

// aiBridge gestiona el estado, historial local y cancelación.
type aiBridge struct {
	mu            sync.RWMutex
	state         aiState
	provider      aiProvider
	stateDir      string
	conversations map[string]*aiConversation
	busy          map[string]bool
	now           func() time.Time
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(password|passwd|token|secret|api[_-]?key|authorization)["']?\s*[:=]\s*("[^"]*"|'[^']*'|[^\s,"']+)`),
	regexp.MustCompile(`(?i)bearer\s+[a-z0-9._~-]+(?:\.[a-z0-9._~-]+)*`),
	regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----)[\s\S]*?(-----END [A-Z ]*PRIVATE KEY-----)`),
}

func RedactAIText(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	for _, pattern := range secretPatterns {
		value = pattern.ReplaceAllString(value, "[REDACTADO]")
	}
	value = regexp.MustCompile(`(?i)[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+){2,}`).ReplaceAllString(value, "[REDACTADO]")
	return strings.TrimSpace(value)
}

func newAIBridge(stateDir string) *aiBridge {
	b := &aiBridge{stateDir: stateDir, conversations: map[string]*aiConversation{}, busy: map[string]bool{}, now: time.Now}
	b.loadState()
	b.rebuildProvider()
	return b
}

func (b *aiBridge) statePath() string { return stateDirJoin(b.stateDir, "ai.json") }

func stateDirJoin(a, b string) string {
	if a == "" {
		return b
	}
	return a + string(os.PathSeparator) + b
}

func (b *aiBridge) loadState() {
	data, err := os.ReadFile(b.statePath())
	if err != nil {
		return
	}
	var stored aiState
	if json.Unmarshal(data, &stored) == nil {
		stored.BaseURL = ""
		stored.Model = ""
		b.state = stored
	}
	convData, err := os.ReadFile(stateDirJoin(b.stateDir, "ai-conversations.json"))
	if err != nil {
		return
	}
	var storedConversations []aiConversation
	if json.Unmarshal(convData, &storedConversations) == nil {
		for i := range storedConversations {
			b.conversations[storedConversations[i].ID] = &storedConversations[i]
		}
	}
}

func (b *aiBridge) persistLocked() {
	if err := os.MkdirAll(b.stateDir, 0o750); err != nil {
		log.Printf("ai state dir not created: %v", err)
		return
	}
	stateData, _ := json.MarshalIndent(b.state, "", "  ")
	_ = os.WriteFile(b.statePath()+".tmp", stateData, 0o640)
	_ = os.Rename(b.statePath()+".tmp", b.statePath())
	conversations := make([]aiConversation, 0, len(b.conversations))
	for _, conversation := range b.conversations {
		conversations = append(conversations, *conversation)
	}
	conversationData, _ := json.MarshalIndent(conversations, "", "  ")
	_ = os.WriteFile(stateDirJoin(b.stateDir, "ai-conversations.json")+".tmp", conversationData, 0o640)
	_ = os.Rename(stateDirJoin(b.stateDir, "ai-conversations.json")+".tmp", stateDirJoin(b.stateDir, "ai-conversations.json"))
}

func (b *aiBridge) rebuildProvider() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state.Provider == "opencode" && b.state.Enabled {
		b.provider = &openCodeProvider{baseURL: b.state.BaseURL, model: b.state.Model, httpClient: &http.Client{Timeout: 45 * time.Second}}
	} else {
		b.provider = nil
	}
}

// openCodeProvider usa un endpoint HTTP OpenAI-compatible local.
// No conoce rutas de ejecución ni herramientas: solo envía chat completions.
type openCodeProvider struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

func (p *openCodeProvider) Status(ctx context.Context) aiStatus {
	status := aiStatus{Configured: p.baseURL != "", Provider: "opencode", Endpoint: p.baseURL}
	if p.baseURL == "" {
		status.Message = "OpenCode no está configurado"
		return status
	}
	parsed, err := url.Parse(p.baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		status.Message = "La dirección de OpenCode no es válida"
		return status
	}
	if parsed.Scheme == "http" && parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost" && parsed.Hostname() != "::1" {
		status.Message = "Solo se permite HTTP hacia localhost"
		return status
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(p.baseURL, "/")+"/models", nil)
	if err != nil {
		status.Message = "No se pudo preparar la comprobación"
		return status
	}
	response, err := p.httpClient.Do(request)
	if err != nil {
		status.Message = "OpenCode no responde: " + sanitizeAIError(err)
		return status
	}
	defer response.Body.Close()
	if response.StatusCode == 404 {
		status.Message = "OpenCode respondió, pero el endpoint /models no está disponible"
		return status
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		status.Message = fmt.Sprintf("OpenCode respondió con HTTP %d", response.StatusCode)
		return status
	}
	status.Available = true
	status.Message = "OpenCode disponible"
	return status
}

func sanitizeAIError(err error) string {
	if err == nil {
		return ""
	}
	message := RedactAIText(err.Error())
	message = regexp.MustCompile(`(?i)(token|password|secret|authorization)=[^ ]+`).ReplaceAllString(message, "[REDACTADO]")
	if len(message) > 240 {
		message = message[:240]
	}
	return message
}

func (p *openCodeProvider) Chat(ctx context.Context, request aiChatRequest) (aiChatResponse, error) {
	if p.baseURL == "" {
		return aiChatResponse{}, errors.New("OpenCode no está configurado")
	}
	contextJSON, _ := json.Marshal(request.Context)
	contextText := RedactAIText(string(contextJSON))
	prompt := "Eres el asistente de lectura de Orión. Responde solo sobre el contexto proporcionado. " +
		"Distingue hechos comprobados, hipótesis y recomendaciones. No inventes datos. " +
		"No solicites ni realices operaciones. Propuestas deben estar separadas de acciones reales. " +
		"Responde con este JSON: {\"summary\":\"...\",\"facts\":[],\"hypotheses\":[],\"recommendations\":[],\"commands\":[{\"command\":\"...\",\"effect\":\"...\",\"risk\":\"...\",\"needsConfirmation\":true}],\"evidenceRefs\":[]}.\n" +
		"Contexto permitido:\n" + contextText + "\nPregunta:\n" + RedactAIText(request.Message)

	payload := map[string]any{
		"model":       p.model,
		"messages":    []map[string]string{{"role": "system", "content": "No tienes herramientas ni autorización para ejecutar comandos."}, {"role": "user", "content": prompt}},
		"temperature": 0.2,
		"stream":      false,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return aiChatResponse{}, err
	}
	endpoint := strings.TrimRight(p.baseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return aiChatResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	response, err := p.httpClient.Do(req)
	if err != nil {
		return aiChatResponse{}, fmt.Errorf("OpenCode no pudo responder: %s", sanitizeAIError(err))
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return aiChatResponse{}, errors.New("no se pudo leer la respuesta")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return aiChatResponse{}, fmt.Errorf("OpenCode respondió con HTTP %d", response.StatusCode)
	}
	var envelope struct {
		ID      string `json:"id"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || len(envelope.Choices) == 0 {
		return aiChatResponse{}, errors.New("respuesta de OpenCode inválida")
	}
	content := envelope.Choices[0].Message.Content
	content = RedactAIText(content)
	var parsed aiChatResponse
	if err := json.Unmarshal([]byte(extractJSON(content)), &parsed); err != nil {
		return aiChatResponse{}, errors.New("OpenCode devolvió una respuesta con estructura inválida")
	}
	if parsed.Summary == "" {
		return aiChatResponse{}, errors.New("OpenCode no incluyó un resumen válido")
	}
	for i := range parsed.Commands {
		parsed.Commands[i].NeedsConfirmation = true
	}
	parsed.ID = envelope.ID
	parsed.Raw = ""
	return parsed, nil
}

func extractJSON(value string) string {
	value = strings.TrimSpace(value)
	start := strings.Index(value, "{")
	end := strings.LastIndex(value, "}")
	if start >= 0 && end > start {
		return value[start : end+1]
	}
	return value
}

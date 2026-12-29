package main

import (
	"context"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// aiOverviewHandler devuelve estado del proveedor e historial local.
func (b *aiBridge) overviewHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	status := aiStatus{Configured: false, Provider: "none", Message: "Sin proveedor configurado"}
	b.mu.RLock()
	provider := b.provider
	state := b.state
	conversations := make([]aiConversation, 0, len(b.conversations))
	for _, conversation := range b.conversations {
		conversations = append(conversations, *conversation)
	}
	b.mu.RUnlock()
	if provider != nil {
		status = provider.Status(ctx)
	}
	publicState := aiPublicStateData(state)
	writeJSON(w, map[string]any{"status": status, "state": publicState, "conversations": conversations})
}

type aiPublicState struct {
	Provider          string `json:"provider,omitempty"`
	Enabled           bool   `json:"enabled"`
	Model             string `json:"model,omitempty"`
	SentContextNotice bool   `json:"sentContextNotice"`
}

func aiPublicStateData(state aiState) aiPublicState {
	return aiPublicState{Provider: state.Provider, Enabled: state.Enabled, Model: state.Model, SentContextNotice: state.SentContextNotice}
}

// aiConfigHandler configura/desconecta el proveedor OpenCode. No acepta URLs remotas HTTP.
func (b *aiBridge) configHandler(w http.ResponseWriter, r *http.Request) {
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
		Enabled bool   `json:"enabled"`
		BaseURL string `json:"baseUrl,omitempty"`
		Model   string `json:"model,omitempty"`
	}
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	input.BaseURL = strings.TrimSpace(input.BaseURL)
	input.Model = strings.TrimSpace(input.Model)
	if !input.Enabled {
		b.mu.Lock()
		b.state = aiState{Enabled: false, Provider: ""}
		b.provider = nil
		b.persistLocked()
		b.mu.Unlock()
		writeJSON(w, map[string]any{"configured": false, "enabled": false})
		return
	}
	if input.BaseURL == "" {
		writeAPIError(w, http.StatusUnprocessableEntity, "AI_CONFIG_REQUIRED", "Se requiere la URL local de OpenCode")
		return
	}
	if !validLocalAIEndpoint(input.BaseURL) {
		writeAPIError(w, http.StatusUnprocessableEntity, "AI_ENDPOINT_INVALID", "Solo se permite HTTP hacia 127.0.0.1, localhost o ::1")
		return
	}
	if len(input.Model) > 128 || strings.ContainsAny(input.Model, "\r\n\x00") {
		writeAPIError(w, http.StatusUnprocessableEntity, "AI_MODEL_INVALID", "Nombre de modelo no válido")
		return
	}
	b.mu.Lock()
	b.state = aiState{Provider: "opencode", BaseURL: input.BaseURL, Model: input.Model, Enabled: true, SentContextNotice: true}
	b.provider = &openCodeProvider{baseURL: input.BaseURL, model: input.Model, httpClient: &http.Client{Timeout: 45 * time.Second}}
	b.persistLocked()
	provider := b.provider
	b.mu.Unlock()
	status := provider.Status(r.Context())
	writeJSON(w, map[string]any{"configured": true, "enabled": true, "status": status})
}

func validLocalAIEndpoint(raw string) bool {
	parsed, err := neturlParse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	if parsed.Scheme == "http" {
		host := parsed.Hostname()
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	}
	return parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost" || parsed.Hostname() == "::1"
}

// neturlParse avoids leaking URL credentials from logs.
func neturlParse(raw string) (*neturlURL, error) { parsed, err := url.Parse(raw); return parsed, err }

type neturlURL = url.URL

func (b *aiBridge) chatHandler(d *diagnostics, w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de Orión")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	var input aiChatRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	input.Message = RedactAIText(input.Message)
	if len(input.Message) < 1 || len(input.Message) > 4000 || strings.ContainsRune(input.Message, '\x00') {
		writeAPIError(w, http.StatusUnprocessableEntity, "AI_MESSAGE_INVALID", "El mensaje no es válido o excede 4000 caracteres")
		return
	}
	b.mu.RLock()
	provider := b.provider
	busy := b.busy[input.ConversationID]
	b.mu.RUnlock()
	if provider == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "AI_PROVIDER_DISABLED", "No hay proveedor de IA configurado")
		return
	}
	if busy {
		writeAPIError(w, http.StatusConflict, "AI_REQUEST_RUNNING", "Ya hay una respuesta en curso en esta conversación")
		return
	}
	conversationID := input.ConversationID
	if conversationID == "" {
		conversationID = "ai-" + time.Now().Format("20060102-150405.000000")
	}
	if len(conversationID) > 128 || strings.ContainsAny(conversationID, "\r\n\x00") {
		writeAPIError(w, http.StatusUnprocessableEntity, "AI_CONVERSATION_INVALID", "Identificador de conversación no válido")
		return
	}

	b.mu.Lock()
	b.busy[conversationID] = true
	conversation := b.conversations[conversationID]
	if conversation == nil {
		conversation = &aiConversation{ID: conversationID, Messages: []aiMessage{}}
		b.conversations[conversationID] = conversation
	}
	conversation.Messages = append(conversation.Messages, aiMessage{ID: "m-" + time.Now().Format("150405.000000"), Role: "user", Content: input.Message, CreatedAt: time.Now(), Redacted: input.Message != RedactAIText(input.Message)})
	b.persistLocked()
	b.mu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	contextData := aiContextData(d, input.FindingID)
	input.Context = contextData
	response, err := provider.Chat(ctx, input)

	b.mu.Lock()
	delete(b.busy, conversationID)
	if err == nil {
		conversation.Messages = append(conversation.Messages, aiMessage{ID: "m-" + time.Now().Format("150405.000000"), Role: "assistant", Response: &response, CreatedAt: time.Now(), Redacted: true})
		conversation.UpdatedAt = time.Now()
		b.persistLocked()
	}
	b.mu.Unlock()
	if err != nil {
		log.Printf("ai chat failed: %s", sanitizeAIError(err))
		if ctx.Err() == context.DeadlineExceeded {
			writeAPIError(w, http.StatusGatewayTimeout, "AI_TIMEOUT", "OpenCode excedió el tiempo máximo de respuesta")
			return
		}
		if ctx.Err() == context.Canceled {
			writeAPIError(w, 499, "AI_CANCELLED", "La consulta fue cancelada")
			return
		}
		writeAPIError(w, http.StatusBadGateway, "AI_PROVIDER_ERROR", sanitizeAIError(err))
		return
	}
	writeJSON(w, map[string]any{"conversationId": conversationID, "response": response})
}

func aiContextData(d *diagnostics, findingID string) map[string]any {
	overview := d.overview()
	contextData := map[string]any{"diagnostics": overview.LastRun, "purpose": "analizar solo datos localmente disponibles"}
	if findingID != "" && overview.LastRun != nil {
		for _, finding := range overview.LastRun.Findings {
			if finding.ID == findingID {
				contextData["finding"] = finding
				break
			}
		}
	}
	return contextData
}

func (b *aiBridge) cancelHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("conversation")
	b.mu.Lock()
	delete(b.busy, id)
	b.mu.Unlock()
	writeJSON(w, map[string]any{"cancelled": true, "conversationId": id})
}

// openCodeExecutableStatus detects the standalone availability when possible.
func openCodeExecutableStatus() aiStatus {
	path, err := exec.LookPath("opencode")
	if err != nil {
		return aiStatus{Configured: false, Provider: "opencode", Available: false, Message: "OpenCode no está instalado o no está en PATH"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return aiStatus{Configured: false, Provider: "opencode", Available: false, Message: "OpenCode existe, pero no ofrece una interfaz compatible detectada"}
	}
	return aiStatus{Configured: false, Provider: "opencode", Available: true, Message: "OpenCode encontrado: " + RedactAIText(strings.TrimSpace(string(out)))}
}

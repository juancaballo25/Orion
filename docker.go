package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type containerInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	Status    string `json:"status"`
	State     string `json:"state"`
	CPU       string `json:"cpu"`
	Memory    string `json:"memory"`
	Ports     string `json:"ports"`
	CreatedAt string `json:"createdAt"`
}

type dockerEngineInfo struct {
	Version         string `json:"version"`
	OperatingSystem string `json:"operatingSystem"`
	Architecture    string `json:"architecture"`
	StorageDriver   string `json:"storageDriver"`
	Containers      int    `json:"containers"`
	Running         int    `json:"running"`
	Paused          int    `json:"paused"`
	Stopped         int    `json:"stopped"`
	Images          int    `json:"images"`
	CPUs            int    `json:"cpus"`
	MemoryBytes     uint64 `json:"memoryBytes"`
}

type dockerOverview struct {
	Available  bool             `json:"available"`
	Message    string           `json:"message,omitempty"`
	Engine     dockerEngineInfo `json:"engine"`
	Containers []containerInfo  `json:"containers"`
}

type dockerImageInfo struct {
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Size       string `json:"size"`
	CreatedAt  string `json:"createdAt"`
}

type dockerMountInfo struct {
	Type        string `json:"type"`
	Destination string `json:"destination"`
	ReadWrite   bool   `json:"readWrite"`
}

type containerDetails struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	CreatedAt     string            `json:"createdAt"`
	State         string            `json:"state"`
	StartedAt     string            `json:"startedAt"`
	FinishedAt    string            `json:"finishedAt"`
	ExitCode      int               `json:"exitCode"`
	User          string            `json:"user"`
	WorkingDir    string            `json:"workingDir"`
	Entrypoint    []string          `json:"entrypoint"`
	Command       []string          `json:"command"`
	Environment   []string          `json:"environmentKeys"`
	ExposedPorts  []string          `json:"exposedPorts"`
	Ports         []string          `json:"ports"`
	RestartPolicy string            `json:"restartPolicy"`
	Mounts        []dockerMountInfo `json:"mounts"`
}

type dockerActionRequest struct {
	Action  string `json:"action"`
	Confirm bool   `json:"confirm"`
}

type dockerPullRequest struct {
	Image   string `json:"image"`
	Confirm bool   `json:"confirm"`
}

var (
	dockerContainerIDPattern = regexp.MustCompile(`^[a-fA-F0-9]{12,64}$`)
	dockerImageIDPattern     = regexp.MustCompile(`^sha256:[a-fA-F0-9]{64}$`)
	dockerImageRefPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,254}$`)
)

func validContainerID(id string) bool   { return dockerContainerIDPattern.MatchString(id) }
func validDockerImageID(id string) bool { return dockerImageIDPattern.MatchString(id) }
func validDockerImageRef(image string) bool {
	return dockerImageRefPattern.MatchString(image) && !strings.Contains(image, "..") && !strings.Contains(image, "//")
}

func dockerActionArgs(action, id string) ([]string, bool) {
	if !validContainerID(id) {
		return nil, false
	}
	switch action {
	case "start", "stop", "restart", "pause", "unpause":
		return []string{action, id}, true
	case "remove":
		return []string{"rm", id}, true
	default:
		return nil, false
	}
}

func redactEnvironment(environment []string) []string {
	keys := make([]string, 0, len(environment))
	for _, entry := range environment {
		key, _, _ := strings.Cut(entry, "=")
		if key != "" {
			keys = append(keys, key+"=•••")
		}
	}
	sort.Strings(keys)
	return keys
}

func dockerBinary() (string, error) { return exec.LookPath("docker") }

func dockerFailureMessage(err error) string {
	if errors.Is(err, exec.ErrNotFound) {
		return "Docker no está instalado"
	}
	return "Docker está instalado, pero el motor no responde o el usuario no tiene permiso para consultarlo"
}

func loadDockerOverview(ctx context.Context) dockerOverview {
	docker, err := dockerBinary()
	if err != nil {
		return dockerOverview{Message: dockerFailureMessage(err), Containers: []containerInfo{}}
	}
	infoOutput, err := exec.CommandContext(ctx, docker, "info", "--format={{json .}}").Output()
	if err != nil {
		return dockerOverview{Message: dockerFailureMessage(err), Containers: []containerInfo{}}
	}
	var info struct {
		ServerVersion     string `json:"ServerVersion"`
		OperatingSystem   string `json:"OperatingSystem"`
		Architecture      string `json:"Architecture"`
		Driver            string `json:"Driver"`
		Containers        int    `json:"Containers"`
		ContainersRunning int    `json:"ContainersRunning"`
		ContainersPaused  int    `json:"ContainersPaused"`
		ContainersStopped int    `json:"ContainersStopped"`
		Images            int    `json:"Images"`
		NCPU              int    `json:"NCPU"`
		MemTotal          uint64 `json:"MemTotal"`
	}
	if err := json.Unmarshal(infoOutput, &info); err != nil {
		return dockerOverview{Message: "Docker devolvió información del motor en un formato no compatible", Containers: []containerInfo{}}
	}
	engine := dockerEngineInfo{
		Version: info.ServerVersion, OperatingSystem: info.OperatingSystem, Architecture: info.Architecture,
		StorageDriver: info.Driver, Containers: info.Containers, Running: info.ContainersRunning,
		Paused: info.ContainersPaused, Stopped: info.ContainersStopped, Images: info.Images,
		CPUs: info.NCPU, MemoryBytes: info.MemTotal,
	}
	containersOutput, err := exec.CommandContext(ctx, docker, "ps", "--all", "--no-trunc", "--format={{json .}}").Output()
	if err != nil {
		return dockerOverview{Engine: engine, Message: "No se pudieron consultar los contenedores Docker", Containers: []containerInfo{}}
	}
	items := make([]containerInfo, 0)
	for _, line := range strings.Split(strings.TrimSpace(string(containersOutput)), "\n") {
		if line == "" {
			continue
		}
		var item struct {
			ID        string `json:"ID"`
			Names     string `json:"Names"`
			Image     string `json:"Image"`
			Status    string `json:"Status"`
			State     string `json:"State"`
			Ports     string `json:"Ports"`
			CreatedAt string `json:"CreatedAt"`
		}
		if json.Unmarshal([]byte(line), &item) == nil && validContainerID(item.ID) {
			items = append(items, containerInfo{ID: item.ID, Name: item.Names, Image: item.Image, Status: item.Status, State: item.State, Ports: item.Ports, CreatedAt: item.CreatedAt})
		}
	}
	statsOutput, statsErr := exec.CommandContext(ctx, docker, "stats", "--no-stream", "--format={{json .}}").Output()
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
	return dockerOverview{Available: true, Engine: engine, Containers: items}
}

func dockerOverviewHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	writeJSON(w, loadDockerOverview(ctx))
}

func containersHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	overview := loadDockerOverview(ctx)
	writeJSON(w, availability[containerInfo]{Available: overview.Available, Message: overview.Message, Items: overview.Containers})
}

func imagesHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	docker, err := dockerBinary()
	if err != nil {
		writeJSON(w, availability[dockerImageInfo]{Message: dockerFailureMessage(err), Items: []dockerImageInfo{}})
		return
	}
	output, err := exec.CommandContext(ctx, docker, "images", "--no-trunc", "--format={{json .}}").Output()
	if err != nil {
		writeJSON(w, availability[dockerImageInfo]{Message: dockerFailureMessage(err), Items: []dockerImageInfo{}})
		return
	}
	items := make([]dockerImageInfo, 0)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line == "" {
			continue
		}
		var item struct {
			ID         string `json:"ID"`
			Repository string `json:"Repository"`
			Tag        string `json:"Tag"`
			Size       string `json:"Size"`
			CreatedAt  string `json:"CreatedAt"`
		}
		if json.Unmarshal([]byte(line), &item) == nil && validDockerImageID(item.ID) {
			items = append(items, dockerImageInfo{ID: item.ID, Repository: item.Repository, Tag: item.Tag, Size: item.Size, CreatedAt: item.CreatedAt})
		}
	}
	writeJSON(w, availability[dockerImageInfo]{Available: true, Items: items})
}

func containerDetailsHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validContainerID(id) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_CONTAINER", "Identificador de contenedor no válido")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	docker, err := dockerBinary()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", dockerFailureMessage(err))
		return
	}
	output, err := exec.CommandContext(ctx, docker, "inspect", id).Output()
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "INSPECT_FAILED", "No se pudo inspeccionar el contenedor; comprueba su estado y los permisos Docker")
		return
	}
	var raw []struct {
		ID      string   `json:"Id"`
		Name    string   `json:"Name"`
		Image   string   `json:"Image"`
		Created string   `json:"Created"`
		Path    string   `json:"Path"`
		Args    []string `json:"Args"`
		Config  struct {
			Image        string                     `json:"Image"`
			User         string                     `json:"User"`
			WorkingDir   string                     `json:"WorkingDir"`
			Entrypoint   []string                   `json:"Entrypoint"`
			Cmd          []string                   `json:"Cmd"`
			Env          []string                   `json:"Env"`
			ExposedPorts map[string]json.RawMessage `json:"ExposedPorts"`
		} `json:"Config"`
		State struct {
			Status     string `json:"Status"`
			StartedAt  string `json:"StartedAt"`
			FinishedAt string `json:"FinishedAt"`
			ExitCode   int    `json:"ExitCode"`
		} `json:"State"`
		HostConfig struct {
			RestartPolicy struct {
				Name string `json:"Name"`
			} `json:"RestartPolicy"`
		} `json:"HostConfig"`
		NetworkSettings struct {
			Ports map[string][]struct {
				HostIP   string `json:"HostIp"`
				HostPort string `json:"HostPort"`
			} `json:"Ports"`
		} `json:"NetworkSettings"`
		Mounts []struct {
			Type        string `json:"Type"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
	}
	if err := json.Unmarshal(output, &raw); err != nil || len(raw) != 1 {
		writeAPIError(w, http.StatusBadGateway, "INSPECT_INVALID", "Docker devolvió una inspección no válida")
		return
	}
	item := raw[0]
	ports := make([]string, 0)
	for containerPort, bindings := range item.NetworkSettings.Ports {
		for _, binding := range bindings {
			ports = append(ports, binding.HostIP+":"+binding.HostPort+" → "+containerPort)
		}
	}
	sort.Strings(ports)
	exposed := make([]string, 0, len(item.Config.ExposedPorts))
	for port := range item.Config.ExposedPorts {
		exposed = append(exposed, port)
	}
	sort.Strings(exposed)
	mounts := make([]dockerMountInfo, 0, len(item.Mounts))
	for _, mount := range item.Mounts {
		mounts = append(mounts, dockerMountInfo{Type: mount.Type, Destination: mount.Destination, ReadWrite: mount.RW})
	}
	writeJSON(w, containerDetails{
		ID: item.ID, Name: strings.TrimPrefix(item.Name, "/"), Image: item.Config.Image, CreatedAt: item.Created,
		State: item.State.Status, StartedAt: item.State.StartedAt, FinishedAt: item.State.FinishedAt, ExitCode: item.State.ExitCode,
		User: item.Config.User, WorkingDir: item.Config.WorkingDir, Entrypoint: redactDockerArgs(item.Config.Entrypoint),
		Command: redactDockerArgs(append([]string{item.Path}, item.Args...)), Environment: redactEnvironment(item.Config.Env),
		ExposedPorts: exposed, Ports: ports, RestartPolicy: item.HostConfig.RestartPolicy.Name, Mounts: mounts,
	})
}

func redactDockerArgs(args []string) []string {
	out := make([]string, len(args))
	redactNext := false
	for i, arg := range args {
		if redactNext {
			out[i] = "[REDACTED]"
			redactNext = false
			continue
		}
		key, _, hasValue := strings.Cut(arg, "=")
		lower := strings.ToLower(key)
		sensitive := strings.Contains(lower, "password") || strings.Contains(lower, "passwd") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.Contains(lower, "api_key") || strings.Contains(lower, "api-key") || strings.Contains(lower, "credential")
		if sensitive && hasValue {
			out[i] = key + "=[REDACTED]"
		} else {
			out[i] = arg
			redactNext = sensitive
		}
	}
	return out
}

func containerLogsHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validContainerID(id) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_CONTAINER", "Identificador de contenedor no válido")
		return
	}
	tail := 120
	if requested := r.URL.Query().Get("tail"); requested != "" {
		value, err := strconv.Atoi(requested)
		if err != nil || value < 1 || value > 500 {
			writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_TAIL", "tail debe estar entre 1 y 500")
			return
		}
		tail = value
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	docker, err := dockerBinary()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", dockerFailureMessage(err))
		return
	}
	buffer := &limitedBuffer{limit: 512 * 1024}
	command := exec.CommandContext(ctx, docker, "logs", "--timestamps", "--tail", strconv.Itoa(tail), id)
	command.Stdout, command.Stderr = buffer, buffer
	if err := command.Run(); err != nil {
		writeAPIError(w, http.StatusBadGateway, "LOGS_FAILED", "No se pudieron leer los logs; comprueba el contenedor y los permisos Docker")
		return
	}
	writeJSON(w, map[string]string{"logs": strings.ToValidUTF8(buffer.String(), "�")})
}

type limitedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
	limit  int
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	written := len(data)
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if len(data) > remaining {
			data = data[:remaining]
		}
		_, _ = b.buffer.Write(data)
	}
	return written, nil
}

func (b *limitedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buffer.String() }

func dockerActionHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de OriónF")
		return
	}
	id := r.PathValue("id")
	if !validContainerID(id) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_CONTAINER", "Identificador de contenedor no válido")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	var input dockerActionRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	args, ok := dockerActionArgs(input.Action, id)
	if !ok {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_ACTION", "Acción Docker no permitida")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma la operación antes de continuar")
		return
	}
	runDockerMutation(w, r, input.Action, id, args)
}

func imageActionHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de OriónF")
		return
	}
	id := r.PathValue("id")
	if !validDockerImageID(id) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_IMAGE", "Identificador de imagen no válido")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	var input dockerActionRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if input.Action != "remove" {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_ACTION", "Acción de imagen no permitida")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma la eliminación de la imagen")
		return
	}
	runDockerMutation(w, r, "remove image", id, []string{"image", "rm", id})
}

func imagePullHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de OriónF")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	var input dockerPullRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if !validDockerImageRef(input.Image) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_IMAGE_REF", "Referencia de imagen no válida")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma la descarga de la imagen")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	docker, err := dockerBinary()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", dockerFailureMessage(err))
		return
	}
	log.Printf("docker image pull requested: %s", input.Image)
	if err := exec.CommandContext(ctx, docker, "pull", input.Image).Run(); err != nil {
		log.Printf("docker image pull failed: %s", input.Image)
		if ctx.Err() != nil {
			writeAPIError(w, http.StatusGatewayTimeout, "PULL_TIMEOUT", "La descarga superó el tiempo límite; comprueba la lista de imágenes antes de repetirla")
			return
		}
		writeAPIError(w, http.StatusBadGateway, "PULL_FAILED", "Docker no pudo descargar la imagen; comprueba el repositorio, la red y los permisos")
		return
	}
	log.Printf("docker image pull completed: %s", input.Image)
	writeJSON(w, map[string]any{"success": true, "image": input.Image})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("multiple JSON values")
	}
	return nil
}

func runDockerMutation(w http.ResponseWriter, r *http.Request, action, id string, args []string) {
	docker, err := dockerBinary()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", dockerFailureMessage(err))
		return
	}
	log.Printf("docker action requested: %s %s", action, id)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, docker, args...).Run(); err != nil {
		log.Printf("docker action failed: %s %s", action, id)
		if ctx.Err() != nil {
			writeAPIError(w, http.StatusGatewayTimeout, "RESULT_UNKNOWN", "No se pudo confirmar el resultado; actualiza el estado antes de repetir la acción")
			return
		}
		writeAPIError(w, http.StatusBadGateway, "DOCKER_ACTION_FAILED", "Docker rechazó la operación o faltan permisos. Comprueba el estado actual antes de repetirla")
		return
	}
	log.Printf("docker action completed: %s %s", action, id)
	writeJSON(w, map[string]any{"success": true, "action": action, "id": id})
}

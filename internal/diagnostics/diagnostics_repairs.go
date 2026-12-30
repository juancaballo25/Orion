package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// repairRecord es una entrada auditable de una reparación, sin datos sensibles.
type repairRecord struct {
	ID           string    `json:"id"`
	StartedAt    time.Time `json:"startedAt"`
	FinishedAt   time.Time `json:"finishedAt,omitempty"`
	Action       string    `json:"action"`
	Target       string    `json:"target"`
	Status       string    `json:"status"`
	Message      string    `json:"message,omitempty"`
	Verified     bool      `json:"verified"`
	Confirmation bool      `json:"confirmation"`
}

var systemdUnitPattern = regexp.MustCompile(`^[A-Za-z0-9_.@:-]{1,128}$`)

// repairRequest acepta exclusivamente acciones y objetivos enumerados.
type repairRequest struct {
	Action  string `json:"action"`
	Target  string `json:"target,omitempty"`
	Confirm bool   `json:"confirm"`
}

func validRepairRequest(r repairRequest) bool {
	switch r.Action {
	case "service-restart":
		return systemdUnitPattern.MatchString(r.Target)
	case "docker-start":
		return validContainerID(r.Target)
	case "docker-container-diagnostics":
		return validContainerID(r.Target)
	case "packages-refresh-dpkg":
		return r.Target == ""
	default:
		return false
	}
}

// repairActionHandler aplica reparaciones limitadas y verificables.
func (d *diagnostics) repairActionHandler(w http.ResponseWriter, r *http.Request) {
	if !sameOriginRequest(r) {
		writeAPIError(w, http.StatusForbidden, "ORIGIN_REJECTED", "La solicitud debe proceder de la interfaz local de Orión")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Se requiere application/json")
		return
	}
	var input repairRequest
	if err := decodeJSONBody(w, r, &input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Solicitud JSON no válida")
		return
	}
	if !validRepairRequest(input) {
		writeAPIError(w, http.StatusUnprocessableEntity, "INVALID_REPAIR", "Acción o objetivo no permitido")
		return
	}
	if !input.Confirm {
		writeAPIError(w, http.StatusUnprocessableEntity, "CONFIRMATION_REQUIRED", "Confirma antes de modificar el sistema")
		return
	}

	record := repairRecord{ID: fmt.Sprintf("repair-%d", time.Now().UnixNano()), StartedAt: time.Now(), Action: input.Action, Target: input.Target, Status: "running", Confirmation: true}
	d.mu.Lock()
	d.repairs = append([]repairRecord{record}, d.repairs...)
	if len(d.repairs) > maxRepairLog {
		d.repairs = d.repairs[:maxRepairLog]
	}
	d.persistLocked()
	d.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	verified, message := d.executeRepair(ctx, input)
	record.FinishedAt = time.Now()
	record.Verified = verified
	if verified {
		record.Status = "completed"
	} else {
		record.Status = "failed"
	}
	record.Message = message

	d.mu.Lock()
	for i := range d.repairs {
		if d.repairs[i].ID == record.ID {
			d.repairs[i] = record
			break
		}
	}
	d.persistLocked()
	d.mu.Unlock()
	log.Printf("repair completed: action=%s target=%s verified=%t", input.Action, input.Target, verified)
	writeJSON(w, record)
}

func (d *diagnostics) executeRepair(ctx context.Context, input repairRequest) (bool, string) {
	switch input.Action {
	case "service-restart":
		bin, err := exec.LookPath("systemctl")
		if err != nil {
			return false, "systemctl no está disponible"
		}
		if err := exec.CommandContext(ctx, bin, "restart", input.Target).Run(); err != nil {
			return false, "systemd rechazó el reinicio o faltan permisos"
		}
		out, err := exec.CommandContext(ctx, bin, "is-active", "--quiet", input.Target).Output()
		if err != nil {
			return false, "el reinicio terminó, pero el servicio no pudo verificarse como activo"
		}
		_ = out
		return true, "Servicio reiniciado y verificado como activo"
	case "docker-start":
		bin, err := exec.LookPath("docker")
		if err != nil {
			return false, "Docker no está disponible"
		}
		if err := exec.CommandContext(ctx, bin, "start", input.Target).Run(); err != nil {
			return false, "Docker rechazó el inicio o faltan permisos"
		}
		out, err := exec.CommandContext(ctx, bin, "inspect", "--format={{.State.Status}}", input.Target).Output()
		if err == nil && strings.TrimSpace(string(out)) == "running" {
			return true, "Contenedor iniciado y verificado como running"
		}
		return false, "El inicio terminó, pero no se pudo verificar el estado running"
	case "docker-container-diagnostics":
		bin, err := exec.LookPath("docker")
		if err != nil {
			return false, "Docker no está disponible"
		}
		out, err := exec.CommandContext(ctx, bin, "inspect", "--format={{json .State}}", input.Target).Output()
		if err != nil {
			return false, "No se pudo inspeccionar el contenedor"
		}
		var state map[string]any
		if json.Unmarshal(out, &state) != nil {
			return false, "El estado del contenedor no pudo interpretarse"
		}
		return true, "Estado del contenedor consultado sin modificarlo"
	case "packages-refresh-dpkg":
		bin, err := exec.LookPath("dpkg")
		if err != nil {
			return false, "dpkg no está disponible"
		}
		out, err := exec.CommandContext(ctx, bin, "--audit").CombinedOutput()
		if err != nil {
			return false, "No se pudo consultar el estado de paquetes"
		}
		if len(strings.TrimSpace(string(out))) == 0 {
			return true, "dpkg verificó que no hay paquetes pendientes"
		}
		return false, "dpkg encontró paquetes pendientes; requieren reparación manual con privilegios"
	default:
		return false, "Acción no implementada"
	}
}

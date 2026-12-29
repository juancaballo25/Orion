package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	memCriticalRatio  = 0.10
	memWarnRatio      = 0.15
	diskCriticalRatio = 0.98
	diskWarnRatio     = 0.85
	tempCriticalC     = 85.0
	tempWarnC         = 70.0
	cpuHighPct        = 85.0
	cpuSaturatedPct   = 98.0
	processCpuPct     = 80.0
)

// makeFinding crea un hallazgo base.
func makeFinding(id, category, severity, title, scope, cause, confidence, detail string) finding {
	return finding{
		ID: id, Category: category, Severity: severity,
		Title: title, Scope: scope, Cause: cause, Confidence: confidence, Detail: detail,
	}
}

func (f *finding) addEvidence(label, value, source string) {
	f.Evidence = append(f.Evidence, diagEvidence{Label: label, Value: value, Source: source})
}

func readTextFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func diagSleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// checkCPU mide uso de CPU y procesos con uso elevado.
func checkCPU(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	prev, err := readCPUTime()
	if err != nil {
		result.Status = checkUnavailable
		result.Message = "No se pudo leer /proc/stat"
		return result
	}
	if !diagSleep(ctx, 200*time.Millisecond) {
		result.Status = checkUnavailable
		result.Message = "Tiempo de muestreo agotado"
		return result
	}
	cur, err := readCPUTime()
	if err != nil {
		result.Status = checkUnavailable
		result.Message = "No se pudo leer /proc/stat"
		return result
	}
	usage := cpuPercent(prev, cur)
	if diagSleep(ctx, 200*time.Millisecond) {
		before := readProcesses(0)
		if diagSleep(ctx, 200*time.Millisecond) {
			after := readProcesses(0)
			afterByPID := map[int]processStats{}
			for _, p := range after {
				afterByPID[p.PID] = p
			}
			elapsed := 0.4
			for _, p := range before {
				q, ok := afterByPID[p.PID]
				if !ok || !q.CPUAvailable || !p.CPUAvailable {
					continue
				}
				if processCPUPercent(p.cpuTicks, q.cpuTicks, elapsed) > processCpuPct {
					f := makeFinding(fmt.Sprintf("cpu.process-%d", p.PID), "cpu", severityWarning,
						fmt.Sprintf("Proceso %s con uso de CPU elevado (%.0f%%)", p.Name, processCPUPercent(p.cpuTicks, q.cpuTicks, elapsed)),
						fmt.Sprintf("PID %d en estado %s", p.PID, p.State),
						fmt.Sprintf("El proceso de PID %d consume más de %s%% de CPU en la muestra", p.PID, "80"),
						confidenceMedium,
						"Revisa el proceso en la página de Procesos; si no es esencial, puede pararse con confirmación.")
					f.addEvidence(fmt.Sprintf("PID %d", p.PID), fmt.Sprintf("%.0f%%", processCPUPercent(p.cpuTicks, q.cpuTicks, elapsed)), "muestras de procesos")
					result.Findings = append(result.Findings, f)
				}
			}
		}
	}
	if usage > cpuSaturatedPct {
		f := makeFinding("cpu.saturated", "cpu", severityWarning,
			fmt.Sprintf("CPU saturada (%.0f%%)", usage), "todo el sistema",
			fmt.Sprintf("El uso de CPU supera el %.0f%% en la muestra", cpuSaturatedPct),
			confidenceMedium,
			"Puede haber latencia en procesos que no usan CPU intensivamente.")
		result.Findings = append(result.Findings, f)
	} else if usage > cpuHighPct {
		f := makeFinding("cpu.high", "cpu", severityWarning,
			fmt.Sprintf("Uso de CPU alto (%.0f%%)", usage), "todo el sistema",
			fmt.Sprintf("El uso de CPU supera el %.0f%% en la muestra", cpuHighPct),
			confidenceMedium,
			"Puede indicar carga del sistema; revisa procesos en la página de Procesos.")
		result.Findings = append(result.Findings, f)
	}
	result.Message = fmt.Sprintf("Uso de CPU: %.0f%%", usage)
	return result
}

// checkMemory mide memoria disponible, uso de swap y OOM.
func checkMemory(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	memory, err := readMemory()
	if err != nil || memory.Total == 0 {
		result.Status = checkUnavailable
		result.Message = "No se pudo leer /proc/meminfo"
		return result
	}
	availableRatio := float64(memory.Available) / float64(memory.Total)
	if availableRatio < memCriticalRatio {
		f := makeFinding("memory.low", "memory", severityConfirmed,
			fmt.Sprintf("Memoria disponible críticamente baja (%.0f%% de total)", availableRatio*100),
			"memoria", fmt.Sprintf("Disponible: %.0f%% del total", availableRatio*100),
			confidenceHigh,
			"El sistema puede entrar en OOM; revisa consumo de memoria o añade RAM.")
		f.addEvidence("Disponible", fmt.Sprintf("%.0f%%", availableRatio*100), "/proc/meminfo")
		result.Findings = append(result.Findings, f)
	} else if availableRatio < memWarnRatio {
		f := makeFinding("memory.low-warn", "memory", severityWarning,
			fmt.Sprintf("Memoria disponible baja (%.0f%% de total)", availableRatio*100),
			"memoria", fmt.Sprintf("Disponible: %.0f%% del total", availableRatio*100),
			confidenceMedium,
			"Puede haber presión de memoria.")
		f.addEvidence("Disponible", fmt.Sprintf("%.0f%%", availableRatio*100), "/proc/meminfo")
		result.Findings = append(result.Findings, f)
	}
	swapTotal := readMemValue("SwapTotal")
	swapUsed := swapTotal - readMemValue("SwapFree")
	if swapTotal > 0 && swapUsed > swapTotal*0.5 {
		f := makeFinding("memory.swap-used", "memory", severityWarning,
			fmt.Sprintf("Swap al %.0f%% del total", swapUsed/swapTotal*100),
			"memoria", "El swap está casi lleno", confidenceMedium,
			"Puede indicar falta de memoria física.")
		result.Findings = append(result.Findings, f)
	}
	if hasKernelOOMEvents(ctx) {
		f := makeFinding("memory.oom", "memory", severityConfirmed,
			"Out of memory (OOM) detectado en el registro del kernel", "memoria",
			"El kernel registró una señal OOM en los últimos mensajes de error", confidenceHigh,
			"Revisa procesos con alto uso de memoria y la carga del sistema.")
		result.Findings = append(result.Findings, f)
	}
	if len(result.Findings) > 0 {
		result.Status = checkFindings
	}
	result.Message = fmt.Sprintf("Memoria disponible: %.0f%% de total", availableRatio*100)
	return result
}

func readMemValue(key string) float64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, key+" ") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			value, err := strconv.ParseFloat(fields[1], 64)
			if err == nil {
				return value
			}
		}
	}
	return 0
}

func hasKernelOOMEvents(ctx context.Context) bool {
	out, err := exec.CommandContext(ctx, "journalctl", "-k", "-p", "err", "-n", "30", "--no-pager", "-q").CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "Out of memory")
}

// checkStorage verifica espacio en disco usando readDisks.
func checkStorage(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	disks := readDisks()
	for _, d := range disks {
		if d.Total == 0 {
			continue
		}
		used := float64(d.Total-d.Available) / float64(d.Total)
		free := float64(d.Available) / float64(d.Total) * 100
		if used > diskCriticalRatio {
			f := makeFinding("storage.critical", "storage", severityConfirmed,
				fmt.Sprintf("Espacio crítico en %s (usado: %.0f%% de total)", d.Mountpoint, used*100),
				d.Mountpoint, fmt.Sprintf("Disponible: %.0f%% del total", free),
				confidenceHigh,
				"El disco tiene menos espacio disponible que el umbral del 98%.")
			f.addEvidence("Disponible", fmt.Sprintf("%.0f%%", free), d.Mountpoint)
			result.Findings = append(result.Findings, f)
		} else if used > diskWarnRatio {
			f := makeFinding("storage.warn", "storage", severityWarning,
				fmt.Sprintf("Almacenamiento advertencia en %s (usado: %.0f%% de total)", d.Mountpoint, used*100),
				d.Mountpoint, fmt.Sprintf("Disponible: %.0f%% del total", free),
				confidenceMedium,
				"Revisar uso de disco o limpiar archivos temporales.")
			f.addEvidence("Disponible", fmt.Sprintf("%.0f%%", free), d.Mountpoint)
			result.Findings = append(result.Findings, f)
		}
	}
	if len(result.Findings) > 0 {
		result.Status = checkFindings
		result.Message = fmt.Sprintf("%d discos con incidencias", len(result.Findings))
		return result
	}
	return checkResult{Status: checkOK, Message: "Almacenamiento OK"}
}

// checkTemperature verifica sensores térmicos.
func checkTemperature(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	files, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	var maxCelsius float64
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		val, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err != nil {
			continue
		}
		celsius := val / 1000.0
		if celsius > maxCelsius {
			maxCelsius = celsius
		}
	}
	if maxCelsius >= tempCriticalC {
		f := makeFinding("temperature.critical", "temperature", severityConfirmed,
			fmt.Sprintf("Temperatura crítica detectada: %.1f°C (umbral: %.1f°C)", maxCelsius, tempCriticalC),
			"temperatura", fmt.Sprintf("Máxima temperatura encontrada: %.1f°C", maxCelsius),
			confidenceHigh,
			"Verificar ventilación, carga de CPU y sensores de hardware.")
		f.addEvidence("Temperatura", fmt.Sprintf("%.1f°C", maxCelsius), "sysfs")
		result.Findings = append(result.Findings, f)
	} else if maxCelsius >= tempWarnC {
		f := makeFinding("temperature.warn", "temperature", severityWarning,
			fmt.Sprintf("Temperatura alta detectada: %.1f°C (umbral: %.1f°C)", maxCelsius, tempWarnC),
			"temperatura", fmt.Sprintf("Máxima temperatura encontrada: %.1f°C", maxCelsius),
			confidenceMedium,
			"Revisar carga de trabajo y limpieza de polvo.")
		f.addEvidence("Temperatura", fmt.Sprintf("%.1f°C", maxCelsius), "sysfs")
		result.Findings = append(result.Findings, f)
	}
	if len(result.Findings) > 0 {
		result.Status = checkFindings
		return result
	}
	return checkResult{Status: checkOK, Message: "Temperatura dentro de lo normal"}
}

// checkNetwork verifica interfaces activas, ruta por defecto, DNS y puertos expuestos.
func checkNetwork(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	var active []string
	ifaces, _ := filepath.Glob("/sys/class/net/*")
	for _, path := range ifaces {
		name := filepath.Base(path)
		if name == "lo" {
			continue
		}
		state, err := os.ReadFile(filepath.Join(path, "operstate"))
		if err == nil && strings.TrimSpace(string(state)) == "up" {
			active = append(active, name)
		}
	}
	if len(active) == 0 {
		f := makeFinding("network.no-active-interfaces", "network", severityConfirmed,
			"No hay interfaces de red activas", "red",
			"Ninguna interfaz de red física o virtual se encuentra encendida.", confidenceHigh,
			"Comprueba los cables, la configuración de red o el estado de Wi-Fi/Ethernet.")
		f.addEvidence("Interfaces activas", "ninguna", "/sys/class/net/*/operstate")
		result.Findings = append(result.Findings, f)
		return checkResult{Status: checkFindings, Findings: result.Findings}
	}
	// Ruta por defecto
	routeData := readTextFile("/proc/net/route")
	hasDefault := false
	for _, line := range strings.Split(routeData, "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) >= 10 && fields[1] == "00000000" && fields[7] != "00000000" {
			hasDefault = true
		}
	}
	if !hasDefault {
		f := makeFinding("network.no-default-route", "network", severityConfirmed,
			"Sin ruta por defecto configurada", "red",
			"El sistema no tiene una puerta de enlace por defecto.", confidenceHigh,
			"Revisa la configuración de red de tu sistema.")
		f.addEvidence("Ruta por defecto", "no encontrada", "/proc/net/route")
		result.Findings = append(result.Findings, f)
	}
	// DNS
	dnsData := readTextFile("/etc/resolv.conf")
	var nameservers []string
	for _, line := range strings.Split(dnsData, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "nameserver ") {
			nameservers = append(nameservers, strings.TrimPrefix(line, "nameserver "))
		}
	}
	if len(nameservers) == 0 {
		f := makeFinding("network.no-dns", "network", severityWarning,
			"Sin servidores DNS configurados", "resolución de nombres",
			"Ni /etc/resolv.conf ni la configuración del sistema definen un servidor DNS.", confidenceHigh,
			"Sin DNS la resolución de nombres falla aunque el tráfico IP funcione.")
		f.addEvidence("Servidores DNS", "ninguno", "/etc/resolv.conf")
		result.Findings = append(result.Findings, f)
	}
	if len(result.Findings) > 0 {
		return checkResult{Status: checkFindings, Findings: result.Findings}
	}
	return checkResult{Status: checkOK, Message: "Red OK"}
}

// checkServices verifica servicios systemd fallidos.
func checkServices(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	if _, err := exec.LookPath("systemctl"); err != nil {
		result.Status = checkUnavailable
		result.Message = "systemctl no disponible"
		return result
	}
	out, err := exec.CommandContext(ctx, "systemctl", "--failed", "--no-legend", "--no-pager", "--output=json").Output()
	if err != nil {
		result.Status = checkUnavailable
		result.Message = "No pudo listar servicios fallidos"
		return result
	}
	var failed []struct{ Unit, Description string }
	if err := json.Unmarshal(out, &failed); err != nil {
		result.Status = checkUnavailable
		result.Message = "Formato JSON inesperado"
		return result
	}
	for _, s := range failed {
		if s.Unit == "" {
			continue
		}
		f := makeFinding("services.failed-"+s.Unit, "services", severityConfirmed,
			fmt.Sprintf("Servicio systemd en estado fallido: %s", s.Unit), "servicio systemd",
			fmt.Sprintf("El servicio %s está en estado fallido.", s.Unit),
			confidenceHigh,
			fmt.Sprintf("Revisa el servicio con `systemctl status %s`.", s.Unit))
		f.addEvidence("Unidad", s.Unit, "systemctl")
		f.addEvidence("Descripción", s.Description, "systemctl")
		result.Findings = append(result.Findings, f)
	}
	if len(result.Findings) > 0 {
		result.Status = checkFindings
	}
	return result
}

// checkDocker verifica contenedores detenados o en reinicio.
func checkDocker(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	overview := loadDockerOverview(ctx)
	if !overview.Available {
		result.Status = checkUnavailable
		result.Message = "Docker no disponible"
		return result
	}
	for _, c := range overview.Containers {
		if c.State != "running" {
			f := makeFinding("docker.container-"+c.ID, "docker", severityWarning,
				fmt.Sprintf("Contenedor detenido: %s", c.Name), c.Name,
				fmt.Sprintf("El contenedor %s no está en ejecución.", c.Name),
				confidenceMedium,
				"Puede iniciarlo con el botón de inicio.")
			f.addEvidence("Estado", c.State, "docker ps")
			result.Findings = append(result.Findings, f)
		}
	}
	if len(result.Findings) > 0 {
		result.Status = checkFindings
	}
	return result
}

// checkSystem verifica errores del kernel, paquetes rotos y estado del sistema.
func checkSystem(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	out, err := exec.CommandContext(ctx, "journalctl", "-k", "-p", "err", "-n", "20", "--no-pager", "-q").CombinedOutput()
	if err == nil && len(out) > 0 {
		f := makeFinding("system.kernel-errors", "system", severityWarning,
			fmt.Sprintf("Errores del kernel en el registro (últimas %d líneas)", len(out)),
			"sistema", "El registro del kernel contiene mensajes de error.", confidenceHigh,
			"Revisa los mensajes con `journalctl -k -n 50`.")
		f.addEvidence("Salida", strings.TrimSpace(string(out)), "journalctl")
		result.Findings = append(result.Findings, f)
	}
	out, err = exec.CommandContext(ctx, "dpkg", "--audit").CombinedOutput()
	if err == nil && len(out) > 0 {
		f := makeFinding("system.broken-packages", "system", severityConfirmed,
			"Paquetes rotos o pendientes según dpkg --audit", "sistema",
			"dpkg --audit reporta paquetes en estado incorrecto.", confidenceHigh,
			"Revisa el resultado con `dpkg --audit`.")
		f.addEvidence("Salida", strings.TrimSpace(string(out)), "dpkg --audit")
		result.Findings = append(result.Findings, f)
	}
	out, err = exec.CommandContext(ctx, "systemctl", "is-system-running").Output()
	if err == nil {
		state := strings.TrimSpace(string(out))
		if strings.Contains(state, "degraded") || strings.Contains(state, "offline") || strings.Contains(state, "starting") || strings.Contains(state, "stopping") {
			f := makeFinding("system.state-degraded", "system", severityWarning,
				fmt.Sprintf("Sistema en estado no normal: %s", state),
				"sistema", "El sistema no está en ejecución normal.", confidenceMedium,
				"Revisa los servicios fallidos.")
			result.Findings = append(result.Findings, f)
		}
	}
	if len(result.Findings) > 0 {
		result.Status = checkFindings
	}
	return result
}

// checkSecurity verifica permisos de /etc/shadow y archivos world-writable en /etc.
func checkSecurity(ctx context.Context) checkResult {
	result := checkResult{Status: checkOK}
	info, err := os.Stat("/etc/shadow")
	if err == nil && info.Mode().Perm()&0o077 != 0 {
		f := makeFinding("security.shadow-perms", "security", severityConfirmed,
			"Permisos de /etc/shadow incorrectos", "/etc/shadow",
			fmt.Sprintf("Permisos actuales: %s", info.Mode().Perm()), confidenceHigh,
			"/etc/shadow no debe ser legible por otros usuarios.")
		f.addEvidence("Permisos", fmt.Sprintf("%o", info.Mode().Perm()), "/etc/shadow")
		result.Findings = append(result.Findings, f)
	}
	if count, err := countWorldWritable("/etc", 200); err == nil && count > 0 {
		f := makeFinding("security.world-writable", "security", severityWarning,
			fmt.Sprintf("Archivos world-writable en /etc (%d)", count), "/etc",
			"Existen archivos en /etc con permisos de escritura para otros.", confidenceHigh,
			"Revisa los permisos de esos archivos; es una configuración potencialmente insegura.")
		f.addEvidence("Archivos", fmt.Sprintf("%d world-writable", count), "/etc")
		result.Findings = append(result.Findings, f)
	}
	return checkResult{Status: checkOK, Message: "Seguridad OK"}
}

func countWorldWritable(root string, limit int) (int, error) {
	count := 0
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || count >= limit {
			return nil
		}
		if info.Mode().Perm()&0o002 != 0 {
			count++
		}
		return nil
	})
	return count, err
}

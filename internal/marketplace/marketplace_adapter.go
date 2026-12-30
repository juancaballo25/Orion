package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// installerAdapter aísla el método real de instalación. Hoy existe el adaptador
// de Docker; permite añadir otros métodos (binarios, paquetes del sistema)
// sin tocar los manifiestos ni los controladores HTTP.
type installerAdapter interface {
	// step notifica el progreso de la operación en curso.
	Install(ctx context.Context, app *appManifest, step func(string)) error
	Update(ctx context.Context, app *appManifest, step func(string)) error
	Uninstall(ctx context.Context, app *appManifest, purge bool, step func(string)) error
}

const (
	marketOpTimeout     = 15 * time.Minute
	marketPullTimeout   = 10 * time.Minute
	marketDockerTimeout = 2 * time.Minute
)

// dockerAdapter instala aplicaciones del catálogo como contenedores.
// Los argumentos se construyen exclusivamente desde el manifiesto validado:
// no se ejecuta ningún shell y no se aceptan parámetros libres del cliente.
type dockerAdapter struct{}

// runDocker ejecuta un subcomando Docker con el motor local y devuelve su
// detalle. El texto proviene del motor Docker y no contiene secretos.
func runDocker(ctx context.Context, args ...string) error {
	docker, err := dockerBinary()
	if err != nil {
		return err
	}
	output, err := exec.CommandContext(ctx, docker, args...).CombinedOutput()
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		detail = err.Error()
	}
	return fmt.Errorf("docker %s: %s", args[0], detail)
}

// runArgs construye los argumentos de "docker run" desde el manifiesto.
func runArgs(app *appManifest) []string {
	spec := app.Install
	args := []string{"run", "-d", "--name", spec.Container, "--restart", "unless-stopped"}
	for _, port := range spec.Ports {
		args = append(args, "-p", fmt.Sprintf("%d:%d/%s", port.Host, port.Container, port.Protocol))
	}
	for _, volume := range spec.Volumes {
		args = append(args, "-v", volume.Name+":"+volume.Path)
	}
	keys := make([]string, 0, len(spec.Env))
	for key := range spec.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys) // orden estable: los argumentos deben ser deterministas
	for _, key := range keys {
		args = append(args, "-e", key+"="+spec.Env[key])
	}
	if spec.Memory != "" {
		args = append(args, "-m", spec.Memory)
	}
	return append(args, spec.Image)
}

// pullImage descarga la imagen con su propio límite de tiempo y notifica el paso.
func pullImage(ctx context.Context, image string, step func(string)) error {
	step("Descargando la imagen " + image)
	pullCtx, cancel := context.WithTimeout(ctx, marketPullTimeout)
	defer cancel()
	return runDocker(pullCtx, "pull", image)
}

func (dockerAdapter) Install(ctx context.Context, app *appManifest, step func(string)) error {
	spec := app.Install
	if err := pullImage(ctx, spec.Image, step); err != nil {
		return err
	}
	step("Creando los volúmenes de datos")
	for _, volume := range spec.Volumes {
		if err := runDocker(ctx, "volume", "create", volume.Name); err != nil {
			return err
		}
	}
	step("Creando y arrancando el contenedor " + spec.Container)
	if err := runDocker(ctx, runArgs(app)...); err != nil {
		return err
	}
	return verifyContainerRunning(ctx, app)
}

func (dockerAdapter) Update(ctx context.Context, app *appManifest, step func(string)) error {
	spec := app.Install
	if err := pullImage(ctx, spec.Image, step); err != nil {
		return err
	}
	step("Reemplazando el contenedor " + spec.Container)
	// Los volúmenes con nombre se conservan: los datos sobreviven a la actualización.
	// Se tolera que el contenedor no exista (reintento tras un fallo previo).
	if err := runDocker(ctx, "rm", "-f", spec.Container); err != nil && !strings.Contains(err.Error(), "No such container") {
		return err
	}
	step("Arrancando la nueva versión")
	if err := runDocker(ctx, runArgs(app)...); err != nil {
		return err
	}
	return verifyContainerRunning(ctx, app)
}

func (dockerAdapter) Uninstall(ctx context.Context, app *appManifest, purge bool, step func(string)) error {
	spec := app.Install
	step("Deteniendo y eliminando el contenedor " + spec.Container)
	removeCtx, cancel := context.WithTimeout(ctx, marketDockerTimeout)
	defer cancel()
	if err := runDocker(removeCtx, "rm", "-f", spec.Container); err != nil && !strings.Contains(err.Error(), "No such container") {
		return err
	}
	if !purge {
		step("Conservando los volúmenes de datos")
		return nil
	}
	step("Eliminando los volúmenes de datos")
	for _, volume := range spec.Volumes {
		if err := runDocker(ctx, "volume", "rm", volume.Name); err != nil && !strings.Contains(err.Error(), "No such volume") {
			return err
		}
	}
	return nil
}

// verifyContainerRunning confirma que el contenedor creado arrancó de verdad;
// si no, el fallo es honesto en lugar de dar por buena la instalación.
func verifyContainerRunning(ctx context.Context, app *appManifest) error {
	docker, err := dockerBinary()
	if err != nil {
		return err
	}
	inspectCtx, cancel := context.WithTimeout(ctx, marketDockerTimeout)
	defer cancel()
	output, err := exec.CommandContext(inspectCtx, docker, "inspect", "--format", "{{.State.Status}}", app.Install.Container).Output()
	if err != nil {
		return errors.New("el contenedor se creó pero no se puede consultar su estado")
	}
	status := strings.TrimSpace(string(output))
	if status != "running" {
		return fmt.Errorf("el contenedor quedó en estado %q en lugar de arrancar; revisa la página Docker", status)
	}
	return nil
}

// requireDockerEngine comprueba que el motor de Docker esté disponible antes
// de aceptar o lanzar una operación.
func requireDockerEngine() error {
	docker, err := dockerBinary()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, docker, "info").Run()
}

// dockerAdapterInstance es el adaptador activo del marketplace.
var dockerAdapterInstance installerAdapter = dockerAdapter{}

# OriónF

OriónF es una aplicación local para supervisar y administrar un servidor Linux. El backend en Go sirve la interfaz React compilada y una API REST en `127.0.0.1`; no necesita cuentas ni servicios cloud. Las acciones administrativas (servicios, procesos, Docker) piden confirmación explícita, se registran en el backend y conservan los permisos del usuario: OriónF no guarda contraseñas ni ofrece shell root.

## Ejecutar la versión compilada

En este checkout, si ya existe `dist/orionf`:

```sh
./run.sh
```

Abre [http://127.0.0.1:4173](http://127.0.0.1:4173). Para detener OriónF, pulsa `Ctrl+C` en la terminal.

## Compilar en Debian 13

Se necesita Go 1.22 o posterior y Node.js 20.19 o posterior con npm. En Debian puedes instalarlos con:

```sh
sudo apt update
sudo apt install golang-go nodejs npm make
```

Desde la carpeta del proyecto:

```sh
make build
./run.sh
```

La primera compilación descarga las dependencias de frontend. Después, OriónF se ejecuta como un único binario y no necesita Node.js para funcionar.

## Desarrollo

En dos terminales, inicia el backend y Vite:

```sh
make backend-dev
```

```sh
make frontend-dev
```

Abre [http://127.0.0.1:5173](http://127.0.0.1:5173). El servidor Go escucha en `127.0.0.1:4173`; se puede cambiar el puerto con `ORIONF_PORT=puerto`.

## Qué consulta y administra

- CPU, memoria, tiempo encendido, interfaces y contadores de tráfico desde `/proc`.
- Sistemas de archivos montados, temperatura cuando Linux expone un sensor y procesos con mayor uso de memoria.
- Servicios consultados con `systemctl list-units`; iniciar, detener, reiniciar, habilitar o deshabilitar pide confirmación explícita y usa la autorización de PolicyKit de systemd cuando se requiera.
- Procesos en vivo con búsqueda y ordenación; terminar con SIGTERM/SIGKILL mediante `pidfd` (evita la carrera de reutilización de PID), protegiendo PID 1, procesos críticos y procesos de otros usuarios.
- Docker: motor, contenedores, imágenes, inspección (con secretos y variables de entorno redactados), logs limitados y acciones permitidas (start/stop/restart/pause/unpause/rm, pull/imagen rm) siempre con confirmación. Si Docker no está instalado, la interfaz lo indica sin inventar resultados.

OriónF no guarda contraseñas ni abre una shell root. Las acciones de servicios pasan por systemd/PolicyKit; el acceso a Docker conserva los permisos que ya tenga el usuario y la aplicación no expone comandos Docker arbitrarios.

## Paquete Debian (`.deb`)

```sh
make deb          # compila frontend + backend y crea dist/orionf_0.1.0_amd64.deb
sudo dpkg -i dist/orionf_0.1.0_amd64.deb
```

El paquete instala:

- `/usr/bin/orionf` — binario único con la interfaz incrustada (no necesita Go ni Node en ejecución).
- `/usr/lib/systemd/system/orionf.service` — servicio que arranca, se habilita y se registra en el journal. Corre **sin privilegios** como el usuario del sistema `orionf` (se crea en la instalación), con `NoNewPrivileges`, `ProtectSystem=full` y `ProtectHome=yes`.
- `/etc/orionf/orionf.env` — conffile con `ORIONF_PORT` (se conserva entre actualizaciones).
- `/var/lib/orionf/` — directorio de estado (se conserva al desinstalar; se borra con `sudo dpkg --purge orionf`).
- Menú de aplicaciones e icono (`orionf.desktop` → `orionf --open`, abre la interfaz en el navegador).

Desinstalar: `sudo apt remove orionf` (conserva estado y configuración) o `sudo apt purge orionf` (borra ambos). El usuario `orionf` solo se elimina en el purge.

Limitación honesta del servicio empaquetado: al correr como usuario del sistema `orionf`, las *consultas* de systemd y Docker funcionan, pero las *acciones* requieren autorización propia (PolicyKit / grupo `docker`) que ese usuario no tiene por defecto. Para administración completa, ejecuta OriónF manualmente como tu usuario (`./run.sh`) o ajusta el servicio con `sudo systemctl edit orionf` y declara `User=` con tu usuario.

## Plataforma

- **Linux (probado)**: Debian 13 amd64. Todas las funciones están probadas aquí.
- **Windows (preparado, no probado)**: el código específico de Linux (pidfd, `statfs`, rutas `/proc`) vive tras archivos con build tags (`signal_*.go`, `diskusage_*.go`) y `GOOS=windows go build .` compila. **No hay ejecutador ni interfaz probados en Windows**: sin ese entorno no se afirma compatibilidad. En Windows, señales a procesos y discos quedan como "no disponibles".

## Secciones

Dashboard, Sistema, Servicios, Docker, Marketplace informativo, espacio de asistente aún no conectado y Ajustes con tema oscuro/claro. La preferencia de tema se guarda en el almacenamiento local del navegador.

# Orión

> **Estado: Alpha candidata.** Esta versión es un candidato técnico para pruebas locales; no está recomendada para producción ni para exposición fuera de `127.0.0.1`. Algunas funciones dependen del sistema operativo, permisos, Docker y un proveedor de IA compatible.

Orión es una aplicación local para supervisar y administrar un servidor Linux. El backend en Go sirve la interfaz React compilada y una API REST en `127.0.0.1`; no necesita cuentas ni servicios cloud. Las acciones administrativas (servicios, procesos, Docker, Marketplace) piden confirmación explícita, se registran en el backend y conservan los permisos del usuario: Orión no guarda contraseñas ni ofrece shell root.

## Ejecutar la versión compilada

En este checkout, si ya existe `dist/orionf`:

```sh
./run.sh
```

Abre [http://127.0.0.1:4173](http://127.0.0.1:4173). Para detener Orión, pulsa `Ctrl+C` en la terminal.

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

La primera compilación descarga las dependencias de frontend. Después, Orión se ejecuta como un único binario y no necesita Node.js para funcionar.

## Diagnósticos y reparaciones

Orión incluye un módulo de diagnóstico local que no depende de IA:

- Ejecuta comprobaciones reales de CPU, memoria, almacenamiento, temperatura disponible, red, systemd, Docker, sistema y seguridad.
- Clasifica hallazgos como confirmados, advertencias o sospechas, con evidencias, causa probable, alcance y recomendaciones.
- Funciona sin Docker y sin sensores; muestra `no disponible` o `sin sensor` cuando una comprobación no puede ejecutarse.
- Guarda las últimas ejecuciones y el historial de reparaciones en el directorio de estado de Orión.
- Las reparaciones están separadas del diagnóstico y requieren confirmación explícita. Solo permite reiniciar unidades systemd válidas, iniciar contenedores Docker válidos e inspeccionar paquetes o contenedores.
- El motor no acepta shell arbitrario, scripts externos, objetivos libres ni cambios sin autorización.
- Las operaciones sensibles deben ejecutarse con los permisos controlados del usuario o mecanismos locales de autorización; la aplicación no se ejecuta como root.

## Asistente IA

Orión incluye un puente opcional de lectura hacia un proveedor compatible con OpenCode/OpenAI:

- OpenCode se detecta como proveedor externo, pero Orión no lo instala ni inicia servicios del host.
- La configuración admite únicamente endpoints HTTP o HTTPS hacia `127.0.0.1`, `localhost` o `::1`.
- El contexto enviado se limita al último resultado del diagnóstico y, si se solicita, al hallazgo seleccionado.
- Los secretos detectados en mensajes, errores y contexto se redactan antes de enviar o persistir.
- El agente no tiene herramientas, sockets Docker, credenciales, acceso a archivos ni autoridad para ejecutar operaciones.
- Toda respuesta se estructura como hechos, hipótesis y recomendaciones; los comandos son propuestas que nunca se ejecutan automáticamente.
- Las operaciones siguen usando los módulos de control existentes, con confirmación, auditoría y verificación.

## Limitaciones conocidas de Alpha

- Debian 13 amd64 y el paquete `.deb` requieren prueba de instalación real en una VM limpia antes de publicar; la compilación y la inspección del archivo no sustituyen `dpkg -i`.
- Docker no está instalado en el entorno de desarrollo. Las operaciones reales de Marketplace, Docker y diagnósticos Docker quedan pendientes de un entorno aislado.
- OpenCode se integra como proveedor local compatible con `/models` y `/chat/completions`, pero no se ha validado una respuesta live de un servidor OpenCode compatible.
- Windows solo compila; no hay ejecución Windows verificada.
- El servicio systemd empaquetado corre como el usuario `orionf`; las operaciones privilegiadas requieren autorización del usuario o mecanismos locales configurados por el administrador.
- Las reparaciones de diagnóstico no incluyen limpieza automática de archivos temporales ni cambios arbitrarios de red/DNS/paquetes.
- La redacción de secretos es defensiva, pero no sustituye revisión humana ni secreto de un sistema de gestión de credenciales.

## Diseño y accesibilidad

La interfaz usa la paleta de Orión con fondo oscuro predeterminado y tema claro accesible, tipografías locales/fallback sin CDN y navegación adaptada a escritorio y móvil. Los controles de escritura mantienen confirmación y los estados de disponibilidad muestran claramente cuándo falta Docker, sensores o un proveedor de IA. Los botones y campos incluyen foco visible, etiquetas accesibles y objetivos táctiles compatibles con teclado y móvil.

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
- Marketplace: catálogo curado de aplicaciones con ficha completa (desarrollador, licencia, repositorio, versión, compatibilidad, requisitos y estado de mantenimiento), búsqueda, filtros por categoría e estado, e instalación, actualización y desinstalación reales mediante Docker.

Orión no guarda contraseñas ni abre una shell root. Las acciones de servicios pasan por systemd/PolicyKit; el acceso a Docker conserva los permisos que ya tenga el usuario y la aplicación no expone comandos Docker arbitrarios.

## Marketplace

El catálogo vive en `manifests/*.json`, se incrusta en el binario y se valida al arrancar (esquema, identificador, categoría, URL https, imagen con versión fijada —nunca `latest`—, rangos de puerto, rutas de volumen absolutas y claves de entorno). Un manifiesto inválido impide arrancar en lugar de instalar algo inesperado.

- **Estado**: se guarda en `$ORIONF_DATA_DIR/marketplace.json` o, si no existe, en `$XDG_STATE_HOME/orionf/marketplace.json` (por defecto `~/.local/state/orionf/`). Registra estado (`installing`/`installed`/`updating`/`uninstalling`/`failed`), versión instalada, paso en curso, error y un identificador de operación que permite a la interfaz reconsultar el progreso. Una operación interrumpida por un reinicio queda como fallo honesto, nunca como instalada.
- **Adaptadores**: la capa `installerAdapter` aísla el método real. El único adaptador hoy es Docker (`marketplace_adapter.go`); los argumentos de `docker run` se construyen solo desde el manifiesto validado, sin shell y sin subcomandos arbitrarios.
- **Datos**: al desinstalar los volúmenes se conservan por defecto; solo se eliminan si marcas explícitamente la opción de purga.
- **Límites**: las operaciones requieren Docker disponible y la identidad del usuario actual (sin root ni shell). El catálogo es curado y sin publicación comunitaria.

## Paquete Debian (`.deb`)

```sh
make deb          # compila frontend + backend y crea dist/orionf_0.1.0-alpha.1_amd64.deb
sudo dpkg -i dist/orionf_0.1.0-alpha.1_amd64.deb
```

## Actualización y desinstalación

- Actualizar: `sudo apt install ./dist/orionf_0.1.0-alpha.1_amd64.deb` conserva `/etc/orionf/orionf.env` y `/var/lib/orionf/`.
- Desinstalar: `sudo apt remove orionf` conserva estado, configuración y datos de usuario.
- Purga explícita: `sudo apt purge orionf` elimina `/var/lib/orionf/` y el usuario `orionf`; no se recomienda en datos útiles.

El paquete instala:

- `/usr/bin/orionf` — binario único con la interfaz incrustada (no necesita Go ni Node en ejecución).
- `/usr/lib/systemd/system/orionf.service` — servicio que arranca, se habilita y se registra en el journal. Corre **sin privilegios** como el usuario del sistema `orionf` (se crea en la instalación), con `NoNewPrivileges`, `ProtectSystem=full` y `ProtectHome=yes`.
- `/etc/orionf/orionf.env` — conffile con `ORIONF_PORT` (se conserva entre actualizaciones).
- `/var/lib/orionf/` — directorio de estado (se conserva al desinstalar; se borra con `sudo dpkg --purge orionf`).
- Menú de aplicaciones e icono (`orionf.desktop` → `orionf --open`, abre la interfaz en el navegador).

Desinstalar: `sudo apt remove orionf` (conserva estado y configuración) o `sudo apt purge orionf` (borra ambos). El usuario `orionf` solo se elimina en el purge.

Limitación honesta del servicio empaquetado: al correr como usuario del sistema `orionf`, las *consultas* de systemd y Docker funcionan, pero las *acciones* requieren autorización propia (PolicyKit / grupo `docker`) que ese usuario no tiene por defecto. Para administración completa, ejecuta Orión manualmente como tu usuario (`./run.sh`) o ajusta el servicio con `sudo systemctl edit orionf` y declara `User=` con tu usuario.

## Plataforma

- **Linux verificado parcialmente**: el binario y las pruebas Go/frontend se ejecutan en el equipo Debian actual; la instalación real del `.deb` en Debian 13 limpio, Docker real y OpenCode live siguen pendientes.
- **Windows (preparado, no probado)**: el código específico de Linux (pidfd, `statfs`, rutas `/proc`) vive tras archivos con build tags (`signal_*.go`, `diskusage_*.go`) y `GOOS=windows go build .` compila. **No hay ejecutador ni interfaz probados en Windows**: sin ese entorno no se afirma compatibilidad. En Windows, señales a procesos y discos quedan como "no disponibles".

## Secciones

Dashboard, Sistema, Servicios, Docker, Marketplace, espacio de asistente aún no conectado y Ajustes con tema oscuro/claro. La preferencia de tema se guarda en el almacenamiento local del navegador.

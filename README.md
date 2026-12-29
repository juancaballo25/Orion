# OriónF

OriónF es una aplicación local de solo lectura para supervisar un servidor Linux. El backend en Go sirve la interfaz React compilada y una API REST en `127.0.0.1`; no necesita cuentas ni servicios cloud.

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

## Qué consulta

- CPU, memoria, tiempo encendido, interfaces y contadores de tráfico desde `/proc`.
- Sistemas de archivos montados, temperatura cuando Linux expone un sensor y procesos con mayor uso de memoria.
- Servicios mediante `systemctl list-units` y contenedores mediante consultas fijas de solo lectura a Docker.
- Si systemd, Docker o un sensor no están disponibles para el usuario, la interfaz lo indica sin sustituirlo por datos simulados.

OriónF no ofrece inicio, parada, instalación ni eliminación de servicios o contenedores. No pide privilegios de administrador. El acceso al daemon Docker, si existe en el sistema, conserva los permisos que ya tenga el usuario; la aplicación no expone comandos Docker arbitrarios.

## Secciones

Dashboard, Sistema, Servicios, Docker, Marketplace informativo, espacio de asistente aún no conectado y Ajustes con tema oscuro/claro. La preferencia de tema se guarda en el almacenamiento local del navegador.

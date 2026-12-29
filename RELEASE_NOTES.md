# Orión v0.1.0-alpha.1

Candidato Alpha local para Debian 13 amd64.

## Incluye

- Monitorización real de CPU, memoria, discos, red y procesos.
- Administración confirmada de systemd, Docker y procesos.
- Marketplace curado con manifiestos versionados y adaptación Docker.
- Diagnóstico local con hallazgos confirmados, advertencias y sospechas.
- Reparaciones limitadas con confirmación, auditoría y verificación posterior.
- AI Bridge opcional con endpoint local compatible con OpenCode/OpenAI.
- Temas oscuro y claro, navegación responsive y controles accesibles.

## Advertencias

- Orión escucha únicamente en `127.0.0.1`.
- No tiene autenticación ni cuenta central; el entorno local es el límite previsto.
- Docker, systemd, sensores y permisos dependen del sistema instalado.
- La integración con IA no otorga autoridad de ejecución y no ha sido verificada en vivo con un servidor compatible.
- El Marketplace no ha sido probado contra Docker real en esta fase.
- El `.deb` requiere instalación real en una VM Debian 13 limpia antes de considerar el artefacto listo para distribución pública.

## Artefactos

- `dist/orionf_0.1.0-alpha.1_amd64.deb`
- `dist/orionf` (binario Linux local)

## Actualización

Los archivos `/etc/orionf/orionf.env` y `/var/lib/orionf/` se conservan al actualizar o desinstalar. `dpkg --purge` elimina explícitamente `/var/lib/orionf/` y el usuario del servicio.

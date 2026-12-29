# Seguridad de Orión

## Alcance

Orión es una consola local para administración de Linux. Por defecto escucha solo en `127.0.0.1` y no ofrece autenticación multiusuario. No debe exponerse a una interfaz pública ni tratarse como un servicio compartido.

## Controles

- Las rutas mutables verifican el mismo origen HTTP y el tipo JSON.
- Las entradas de systemd, procesos, Docker y Marketplace usan allowlists o identificadores estrictos.
- El servicio systemd usa un usuario dedicado, `NoNewPrivileges=yes`, `ProtectSystem=full` y `ProtectHome=yes`.
- Las operaciones privilegiadas no se ejecutan como root desde el proceso web.
- Las respuestas de IA son contenido no confiable y no pueden ejecutar acciones.
- El contexto enviado a IA se limita al diagnóstico y a un hallazgo concreto.
- Los secretos detectados se redactan en mensajes, errores y registros.
- Marketplace valida esquemas, imágenes fijadas, puertos, volúmenes y variables antes de operar.
- Al desinstalar aplicaciones se conservan volúmenes salvo purge explícito.

## Limitaciones conocidas

- El origen HTTP es una protección local; no sustituye autenticación si otros procesos pueden usar el navegador del usuario.
- No se debe compartir el puerto con LAN o proxies reversos.
- Docker requiere permisos explícitos del usuario; Orión no obtiene acceso privilegiado automático.
- Las operaciones systemd pueden depender de PolicyKit o autorización local.
- El paquete no contiene una política completa de auditoría externa para todas las operaciones.
- OpenCode y otros proveedores externos pueden recibir contexto permitido; el usuario debe revisar el endpoint antes de conectar.

## Reportar vulnerabilidades

No publiques credenciales ni datos privados. Publica una descripción técnica limitada y abre un issue privado si GitHub lo permite.

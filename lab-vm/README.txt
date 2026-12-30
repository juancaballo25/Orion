VM aislada Debian 13 — orion-lab-phase1

Host: 192.168.122.28
Usuario: mittest
Alias local: debian-vm
Clave privada: ~/.ssh/id_ed25519_vm
Clave pública: ~/.ssh/id_ed25519_vm.pub

Entrada desde el host:
  ssh debian-vm

Entrada directa:
  ssh -i ~/.ssh/id_ed25519_vm -o IdentitiesOnly=yes mittest@192.168.122.28

Alias SSH:
  ~/.ssh/config → Host debian-vm

OpenCode dentro de la VM:
  version: opencode-rune 2.7.0 (stable)
  proceso CLI: /home/mittest/.local/share/rune-opencode.stable/cli/2.7.0-x64-bf3ddd8cf109/opencode-cli serve --service
  servicios locales observados: 127.0.0.1:8080 (orion-core), 127.0.0.1:49374 (opencode-cli)

Nota:
  No se encontraron rutas probadas /v1/models ni /v1/chat/completions.
  No se guardaron contraseñas ni tokens.

#!/bin/sh
# Construye dist/orionf_<version>_amd64.deb a partir de dist/orionf.
# Uso: packaging/build-deb.sh [version]
set -eu

VERSION="${1:-0.1.0-alpha.1}"
ARCH=amd64
ROOT=build/debroot
BINARY=dist/orionf
DEB="dist/orionf_${VERSION}_${ARCH}.deb"

if [ ! -x "$BINARY" ]; then
  echo "falta $BINARY; ejecuta 'make build' antes" >&2
  exit 1
fi

rm -rf "$ROOT"
install -Dm755 "$BINARY" "$ROOT/usr/bin/orionf"
install -Dm644 packaging/orionf.desktop "$ROOT/usr/share/applications/orionf.desktop"
install -Dm644 packaging/orionf.svg "$ROOT/usr/share/icons/hicolor/scalable/apps/orionf.svg"
install -Dm644 packaging/orionf.service "$ROOT/usr/lib/systemd/system/orionf.service"
install -Dm644 packaging/orionf.env "$ROOT/etc/orionf/orionf.env"
install -d -m755 "$ROOT/var/lib/orionf"
printf 'Estado de Orión: marketplace y operaciones administrativas.\n' > "$ROOT/var/lib/orionf/README"

install -Dm755 packaging/postinst "$ROOT/DEBIAN/postinst"
install -Dm755 packaging/prerm "$ROOT/DEBIAN/prerm"
install -Dm755 packaging/postrm "$ROOT/DEBIAN/postrm"
printf '/etc/orionf/orionf.env\n' > "$ROOT/DEBIAN/conffiles"

SIZE=$(du -sk "$ROOT" | cut -f1)
cat > "$ROOT/DEBIAN/control" <<EOF
Package: orionf
Version: $VERSION
Section: utils
Priority: optional
Architecture: $ARCH
Maintainer: Orión <orionf@localhost>
Installed-Size: $SIZE
Depends: libc6
Recommends: xdg-utils
Description: Local Linux server administration console
 Orión gathers real system metrics from the local machine and offers
 confirmed administration of systemd services, processes, Docker, diagnostics, AI proposals and a
 curated application marketplace through a web interface bound to
 127.0.0.1.
 .
 The background service runs unprivileged as the dedicated "orionf" user.
 Administrative actions require the operator's own authorisation
 (PolicyKit or Docker group permissions); Orión never stores credentials.
EOF

rm -f "$DEB"
dpkg-deb --build --root-owner-group "$ROOT" "$DEB"
dpkg-deb --info "$DEB"
echo "OK: $DEB"

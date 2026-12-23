#!/bin/sh
# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# build-server-deb.sh VERSION DIR: the server package
# DIR/palaver-server_VERSION_amd64.deb from build/release/palaverd
# (make server-release), client/dist/web (make web) and deploy/palaver-server/.
# Its Debian version is VERSION with "-" as "~", as electron-builder does for
# the client: 0.3.2-rc.1 becomes 0.3.2~rc.1, which sorts before 0.3.2.
# Run by the release build after make server-release web.
set -eu

version=${1:?usage: build-server-deb.sh VERSION DIR}
out=${2:?usage: build-server-deb.sh VERSION DIR}
src=deploy/palaver-server
deb="$out/palaver-server_${version}_amd64.deb"
debversion=$(printf %s "$version" | tr - '~')

[ -x build/release/palaverd ] || { echo "build/release/palaverd missing (make server-release)" >&2; exit 1; }
[ -f client/dist/web/index.html ] || { echo "client/dist/web missing (make web)" >&2; exit 1; }

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
umask 022
chmod 755 "$root"

install -d "$root/DEBIAN" "$root/opt/palaver/bin" "$root/usr/lib/systemd/system" \
	"$root/etc/nginx/snippets" "$root/etc/logrotate.d" "$root/etc/systemd" \
	"$root/usr/share/doc/palaver-server"
install -m 755 build/release/palaverd "$root/opt/palaver/bin/palaverd"
cp -R client/dist/web "$root/opt/palaver/web"
chmod -R u=rwX,go=rX "$root/opt/palaver/web"
install -m 644 "$src/palaverd.service" "$src/palaverd@.service" "$root/usr/lib/systemd/system/"
install -m 644 "$src/palaver-web.conf" "$root/etc/nginx/snippets/palaver-web.conf"
install -m 644 "$src/logrotate" "$root/etc/logrotate.d/palaver"
install -m 644 "$src/journald@palaver.conf" "$root/etc/systemd/journald@palaver.conf"
install -m 755 "$src/postinst" "$src/prerm" "$src/postrm" "$root/DEBIAN/"

{
	cat <<EOF
Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Upstream-Name: Palaver
Upstream-Contact: lasse tech <lars@lasse-tech.de>
Source: https://palaver.social

Files: *
Copyright: 2026 lasse tech, Lars Gossard
License: AGPL-3.0-or-later
 Licenses of the web client's third-party code: /opt/palaver/web/licenses/

License: AGPL-3.0-or-later
EOF
	sed 's/^$/./; s/^/ /' LICENSE
} > "$root/usr/share/doc/palaver-server/copyright"
chmod 644 "$root/usr/share/doc/palaver-server/copyright"

(cd "$root" && find etc -type f | sed 's|^|/|' | sort) > "$root/DEBIAN/conffiles"

cat > "$root/DEBIAN/control" <<EOF
Package: palaver-server
Version: $debversion
Architecture: amd64
Maintainer: lasse tech <lars@lasse-tech.de>
Installed-Size: $(du -sk --exclude=DEBIAN "$root" | cut -f1)
Depends: passwd
Recommends: palaver-livekit, postgresql, nginx
Section: net
Priority: optional
Homepage: https://palaver.social
Description: Palaver server (palaverd) and web client
 Voice, text and screen chat for gamers: the app server palaverd, the web
 client, systemd units, the nginx snippet palaver-web.conf, log rotation and
 the journal namespace palaver. LiveKit comes with palaver-livekit. Database,
 configuration, nginx site and certificate are set up by hand (INSTALL.md).
EOF

mkdir -p "$out"
dpkg-deb --root-owner-group -Zxz --build "$root" "$deb"

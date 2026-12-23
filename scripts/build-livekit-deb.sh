#!/bin/sh
# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# build-livekit-deb.sh DIR [PRERELEASE]: the package
# DIR/palaver-livekit_VERSION-REVISION_amd64.deb from LiveKit's own release
# binary, pinned by version and checksum in deploy/palaver-livekit/release.conf.
# PRERELEASE (Palaver's version, 0.7.0-rc.1) is appended as "~0.7.0~rc.1":
# it sorts before the final package and stays out of the suite stable.
#
# Environment: PALAVER_CACHE_DIR keeps the download (default ~/.cache/palaver).
set -eu

out=${1:?usage: build-livekit-deb.sh DIR [PRERELEASE]}
pre=${2:-}
src=deploy/palaver-livekit
# shellcheck source=deploy/palaver-livekit/release.conf
. "$src/release.conf"

debversion="$LIVEKIT_VERSION-$PACKAGE_REVISION${pre:+~$(printf %s "$pre" | tr - '~')}"
deb="$out/palaver-livekit_$(printf %s "$debversion" | tr '~' -)_amd64.deb"
cache=${PALAVER_CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/palaver}
archive="livekit_${LIVEKIT_VERSION}_linux_amd64.tar.gz"

verify() { echo "$LIVEKIT_SHA256  $1" | sha256sum --check --status; }

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
umask 022
chmod 755 "$root"

mkdir -p "$cache"
if ! { [ -f "$cache/$archive" ] && verify "$cache/$archive"; }; then
	curl -fsSL --retry 3 -o "$cache/$archive.part" \
		"https://github.com/livekit/livekit/releases/download/v$LIVEKIT_VERSION/$archive"
	verify "$cache/$archive.part" || { echo "$archive: checksum differs from $src/release.conf" >&2; exit 1; }
	mv "$cache/$archive.part" "$cache/$archive"
fi

doc="$root/usr/share/doc/palaver-livekit"
install -d "$root/DEBIAN" "$root/opt/palaver/bin" "$root/usr/lib/systemd/system" "$doc"
tar -xzf "$cache/$archive" -C "$root/opt/palaver/bin" --no-same-owner livekit-server
chmod 755 "$root/opt/palaver/bin/livekit-server"
install -m 644 "$src/livekit.service" "$root/usr/lib/systemd/system/"
install -m 755 "$src/postinst" "$src/prerm" "$src/postrm" "$root/DEBIAN/"

{
	cat <<END
Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Upstream-Name: LiveKit
Source: https://github.com/livekit/livekit
Comment: unmodified release binary v$LIVEKIT_VERSION

Files: *
Copyright: LiveKit, Inc.
License: Apache-2.0

Files: usr/lib/systemd/system/livekit.service
Copyright: 2026 lasse tech, Lars Gossard
License: AGPL-3.0-or-later

License: Apache-2.0
END
	tar -xzOf "$cache/$archive" LICENSE | sed 's/^[[:space:]]*$/./; s/^/ /'
	printf '\nLicense: AGPL-3.0-or-later\n'
	sed 's/^$/./; s/^/ /' LICENSE
} > "$doc/copyright"
chmod 644 "$doc/copyright"

cat > "$root/DEBIAN/control" <<END
Package: palaver-livekit
Version: $debversion
Architecture: amd64
Maintainer: lasse tech <lars@lasse-tech.de>
Installed-Size: $(du -sk --exclude=DEBIAN "$root" | cut -f1)
Depends: palaver-server
Section: net
Priority: optional
Homepage: https://livekit.io
Description: LiveKit media server for Palaver
 Voice, video and screen sharing for palaver-server: LiveKit's release binary
 in the version tested with Palaver, and the systemd unit livekit.service.
 Its configuration /opt/palaver/etc/livekit.yaml is set up by hand
 (INSTALL.md). Updating restarts LiveKit; calls in progress drop.
END

mkdir -p "$out"
dpkg-deb --root-owner-group -Zxz --build "$root" "$deb"

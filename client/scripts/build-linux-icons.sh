#!/bin/sh
# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Renders the Linux icon set into resources/linux/ (committed; run `make
# linux-icons` after replacing the app icon) from resources/palaver-app-icon.svg.
# electron-builder installs each <size>x<size>.png into the matching hicolor
# directory of the .deb; hicolor has no 1024x1024, so the set ends at 512.
# Needs rsvg-convert.
set -eu
cd "$(dirname "$0")/../resources"
mkdir -p linux
for size in 16 24 32 48 64 128 256 512; do
	rsvg-convert -w "$size" -h "$size" palaver-app-icon.svg -o "linux/${size}x${size}.png"
done

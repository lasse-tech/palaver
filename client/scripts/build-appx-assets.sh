#!/bin/sh
# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Renders the Store package's tile images into resources/appx/ (electron-builder's
# appx assets folder) from the Palaver mark and app icon. Tiles sit on the
# package's backgroundColor (coal), so they carry the mark alone; the Store
# logo and the unplated taskbar icons carry the whole app icon. Needs
# rsvg-convert; the result is committed.
set -eu
cd "$(dirname "$0")/.."
out=resources/appx
mark=resources/palaver-mark.svg
icon=resources/palaver-app-icon.svg
coal='#232830'
rm -rf "$out" && mkdir -p "$out"

# mark W H SIZE FILE: the mark SIZE px high, centred on a transparent W×H canvas.
mark() {
	rsvg-convert -w "$3" -h "$3" "$mark" -o "$out/.m.png"
	convert -size "$1x$2" xc:none "$out/.m.png" -gravity center -composite "$out/$4"
	rm "$out/.m.png"
}

for scale in 100 200; do
	f=$((scale / 100))
	mark $((150 * f)) $((150 * f)) $((84 * f)) "Square150x150Logo.scale-$scale.png"
	mark $((44 * f)) $((44 * f)) $((32 * f)) "Square44x44Logo.scale-$scale.png"
	mark $((310 * f)) $((150 * f)) $((84 * f)) "Wide310x150Logo.scale-$scale.png"
	rsvg-convert -w $((50 * f)) -h $((50 * f)) "$icon" -o "$out/StoreLogo.scale-$scale.png"
done
for size in 16 24 32 48 256; do
	rsvg-convert -w "$size" -h "$size" "$icon" -o "$out/Square44x44Logo.targetsize-${size}_altform-unplated.png"
done
echo "tiles on $coal written to $out"

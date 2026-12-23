#!/bin/sh
# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# check-guides.sh: INSTALL-TARBALL.md must carry the files of the packages
# palaver-server and palaver-livekit (deploy/) unchanged, without their comment
# lines, and the LiveKit version and checksum of the package. Run by make lint.
set -eu

guide=$(cat INSTALL-TARBALL.md)
status=0
for f in palaver-server/palaverd.service palaver-server/journald@palaver.conf palaver-server/logrotate \
	palaver-server/palaver-web.conf palaver-livekit/livekit.service; do
	want=$(grep -v '^#' "deploy/$f")
	case $guide in
	*"$want"*) ;;
	*)
		echo "INSTALL-TARBALL.md: block differs from deploy/$f" >&2
		status=1
		;;
	esac
done

# shellcheck source=deploy/palaver-livekit/release.conf
. deploy/palaver-livekit/release.conf
case $guide in
*"$LIVEKIT_SHA256  livekit_${LIVEKIT_VERSION}_linux_amd64.tar.gz"*) ;;
*)
	echo "INSTALL-TARBALL.md: LiveKit version or checksum differs from deploy/palaver-livekit/release.conf" >&2
	status=1
	;;
esac
exit $status

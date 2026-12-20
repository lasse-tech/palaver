#!/bin/sh
# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# check-guides.sh: INSTALL-TARBALL.md must carry the files of the package
# palaver-server (deploy/palaver-server) unchanged, without their comment
# lines. Run by make lint.
set -eu

guide=$(cat INSTALL-TARBALL.md)
status=0
for f in palaverd.service journald@palaver.conf logrotate palaver-web.conf; do
	want=$(grep -v '^#' "deploy/palaver-server/$f")
	case $guide in
	*"$want"*) ;;
	*)
		echo "INSTALL-TARBALL.md: block differs from deploy/palaver-server/$f" >&2
		status=1
		;;
	esac
done
exit $status

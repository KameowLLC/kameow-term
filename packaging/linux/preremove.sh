#!/bin/sh
# Runs before removal and before an upgrade. Stops the running instances only
# on removal (deb: "remove"; rpm: 0 packages left), so an upgrade does not end
# open shells.
set -e
case "$1" in
remove | 0)
	if [ -d /run/systemd/system ]; then
		systemctl stop 'kameow-term@*.service' || true
	fi
	;;
esac

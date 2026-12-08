#!/bin/sh
# Runs after removal and after an upgrade: forget the removed unit file.
set -e
if [ -d /run/systemd/system ]; then
	systemctl daemon-reload || true
fi

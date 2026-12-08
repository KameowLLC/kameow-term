#!/bin/sh
# Runs after install and upgrade (deb and rpm). Loads the unit file but starts
# nothing: the user enables an instance once it is configured.
set -e
if [ -d /run/systemd/system ]; then
	systemctl daemon-reload || true
fi

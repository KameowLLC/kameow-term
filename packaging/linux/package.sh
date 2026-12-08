#!/bin/sh
# Builds the .deb and .rpm for one architecture from a Linux binary of
# kameow-term. The release and CI workflows both run it, so CI checks the
# packaging the release will use.
#
# Usage, from the repository root:
#   packaging/linux/package.sh <version> <arch> <binary> <output dir>
#   packaging/linux/package.sh 0.1.0 amd64 dist/kameow-term dist
#
# go run checks the pinned nfpm version against the Go checksum database.
set -eu
version=$1 arch=$2 binary=$3 out=$4
mkdir -p build "$out"
cp "$binary" build/kameow-term
for format in deb rpm; do
	VERSION="$version" GOARCH="$arch" go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.46.3 \
		package -f packaging/linux/nfpm.yaml -p "$format" -t "$out/"
done

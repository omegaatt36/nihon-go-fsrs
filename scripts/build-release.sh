#!/bin/sh
# Builds the binaries Dockerfile.buildx copies into the image. The release and
# the tests both run it, so a build that breaks shows up before a release.
set -eu

for arch in amd64 arm64; do
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -ldflags="-s -w" -o "nihon-go-fsrs-$arch" ./cmd/bot
done

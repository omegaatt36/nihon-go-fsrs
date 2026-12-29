#!/bin/sh
set -eu

for arch in amd64 arm64; do
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -ldflags="-s -w" -o "nihon-go-fsrs-$arch" ./cmd/bot
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -ldflags="-s -w" -o "english-web-$arch" ./cmd/english-web
done

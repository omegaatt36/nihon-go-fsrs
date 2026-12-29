#!/bin/sh
set -eu

image=nihon-go-fsrs:smoke
name=nihon-go-fsrs-smoke
DOCKER_BUILDKIT=1 docker build --quiet -f Dockerfile.buildx -t "$image" .
trap 'docker logs "$name"; docker rm --force --volumes "$name" >/dev/null' EXIT

smoke() {
  binary=$1
  shift
  docker run --detach --name "$name" --publish 127.0.0.1::7003 --env DB_PATH=/data/progress.db --volume /data "$@" "$image"
  address=$(docker port "$name" 7003/tcp)
  curl --fail --silent --show-error --retry 20 --retry-delay 1 --retry-all-errors "http://$address/ui/health"
  curl --fail --silent --show-error "http://$address/ui/" | grep -q '<html'
  docker exec "$name" "$binary" sign-in-code

  docker stop --time 20 "$name" >/dev/null
  code=$(docker inspect --format '{{.State.ExitCode}}' "$name")
  if [ "$code" -ne 0 ]; then
    echo "$binary exited with $code after SIGTERM" >&2
    exit 1
  fi
}

smoke /nihon-go-fsrs
docker rm --volumes "$name" >/dev/null
smoke /english-web --entrypoint /english-web --env UI_LISTEN=:7003

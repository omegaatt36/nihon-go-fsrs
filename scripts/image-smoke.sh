#!/bin/sh
# Builds the container image for this computer from what build-release.sh made,
# starts it the way docs/getting-started.md does and stops it again, so that an
# image that cannot start is never published.
set -eu

image=nihon-go-fsrs:smoke
name=nihon-go-fsrs-smoke
DOCKER_BUILDKIT=1 docker build --quiet -f Dockerfile.buildx -t "$image" .
docker run --detach --name "$name" --publish 127.0.0.1::7003 --env DB_PATH=/data/nihon-go.db --volume /data "$image"
trap 'docker logs "$name"; docker rm --force --volumes "$name" >/dev/null' EXIT

address=$(docker port "$name" 7003/tcp)
curl --fail --silent --show-error --retry 20 --retry-delay 1 --retry-all-errors "http://$address/ui/health"
curl --fail --silent --show-error "http://$address/ui/" | grep -q '<html'
# Reads and writes the database beside the running server.
docker exec "$name" /nihon-go-fsrs sign-in-code

docker stop --time 20 "$name" >/dev/null
code=$(docker inspect --format '{{.State.ExitCode}}' "$name")
if [ "$code" -ne 0 ]; then
  echo "the server exited with $code after SIGTERM" >&2
  exit 1
fi

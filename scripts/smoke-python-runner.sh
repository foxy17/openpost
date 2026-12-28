#!/usr/bin/env bash
# Start the Python runner as it runs in production and test it from inside.
set -euo pipefail
image="${1:?usage: smoke-python-runner.sh IMAGE TEST_BINARY}"
tests="${2:?usage: smoke-python-runner.sh IMAGE TEST_BINARY}"
folder="$(cd "$(dirname "$0")/../deploy/python-runner" && pwd)"
export OPENPOST_PYTHON_RUNNER_IMAGE="$image"
stub="$(mktemp)"
printf 'services: {openpost: {image: "%s"}}\n' "$image" > "$stub"
compose() { docker compose --project-name "openpost-python-smoke" -f "$stub" -f "$folder/compose.yml" "$@"; }
cleanup() {
  compose logs python-runner python-proxy || true
  compose down --volumes --timeout 1 >/dev/null 2>&1 || true
  rm -f "$stub"
}
trap cleanup EXIT
compose up -d python-runner python-proxy
# The tests take the place of OpenPost: its user, and only the shared socket.
docker run --rm --user 1000:1000 --network none --volume "$tests:/tests:ro" \
  --volume openpost-python-smoke_openpost_python_socket:/run/openpost-python \
  --entrypoint sh "$image" -c 'for _ in $(seq 20); do [ -S /run/openpost-python/runner.sock ] && break; sleep 0.5; done; [ -S /run/openpost-python/runner.sock ] && exec /tests -test.v -test.timeout 4m'

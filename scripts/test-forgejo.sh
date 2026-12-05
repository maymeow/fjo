#!/usr/bin/env bash
# Run fjo's integration tests against real Forgejo 15 and 17 containers.
#
# Requires Docker and network access to codeberg.org (first run pulls images).
# Usage:
#   ./scripts/test-forgejo.sh
#   FJO_TEST_FORGEJO_VERSIONS="15.0.11" ./scripts/test-forgejo.sh
#
# A Forgejo runner container (label "docker", host execution) is started next
# to each instance so workflow runs finish. FJO_TEST_RUNNER=0 skips it; the
# tests that need a runner are then skipped. FJO_TEST_RUNNER_IMAGE changes the
# image.
set -euo pipefail

cd "$(dirname "$0")/.."

IMAGE="${FJO_TEST_FORGEJO_IMAGE:-codeberg.org/forgejo/forgejo}"
VERSIONS="${FJO_TEST_FORGEJO_VERSIONS:-15.0.11 17.0.1}"
RUNNER_IMAGE="${FJO_TEST_RUNNER_IMAGE:-code.forgejo.org/forgejo/runner:12}"
WITH_RUNNER="${FJO_TEST_RUNNER:-1}"
USERNAME="fjo-test"
PASSWORD="Fjo-Test-Passw0rd!"

containers=()
networks=()

cleanup() {
  for name in "${containers[@]}"; do
    docker rm -f "$name" >/dev/null 2>&1 || true
  done
  for name in "${networks[@]}"; do
    docker network rm "$name" >/dev/null 2>&1 || true
  done
}

# start_runner registers a host-mode runner with the "docker" label on the
# instance and waits until it is declared. It prints "1" when a runner is up.
start_runner() {
  local instance="$1" network="$2" runner="$3"
  local secret
  secret="$(head -c 20 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  docker exec -u git "$instance" forgejo forgejo-cli actions register \
    --secret "$secret" --scope "$USERNAME" --name fjo-test-runner >/dev/null
  docker run -d --name "$runner" --network "$network" --user 0 --entrypoint sh "$RUNNER_IMAGE" -c "
    cd /tmp
    forgejo-runner create-runner-file --instance http://$instance:3000 --secret $secret --name fjo-test-runner
    forgejo-runner generate-config > config.yml
    sed -i 's/^  labels:.*/  labels: [\"docker:host\"]/' config.yml
    exec forgejo-runner daemon --config config.yml" >/dev/null
  for _ in $(seq 1 60); do
    if docker logs "$runner" 2>&1 | grep -q "declared successfully"; then
      echo 1
      return
    fi
    sleep 1
  done
  docker logs "$runner" >&2 || true
  echo "the runner for $instance did not start" >&2
  return 1
}
trap cleanup EXIT

for version in $VERSIONS; do
  name="fjo-forgejo-${version//./-}"
  network="$name-net"
  containers+=("$name")
  networks+=("$network")
  docker network create "$network" >/dev/null

  echo "==> Forgejo $version"
  # The host port must be known before start: ROOT_URL has to match it so the
  # clone URLs returned by the API work from the host (fjo repo clone).
  port=""
  for _ in 1 2 3 4 5; do
    candidate=$((20000 + RANDOM % 20000))
    if docker run -d --name "$name" --network "$network" -p "127.0.0.1:$candidate:3000" \
      -e FORGEJO__security__INSTALL_LOCK=true \
      -e FORGEJO__database__DB_TYPE=sqlite3 \
      -e FORGEJO__service__DISABLE_REGISTRATION=true \
      -e FORGEJO__server__ROOT_URL="http://127.0.0.1:$candidate/" \
      "$IMAGE:$version" >/dev/null 2>&1; then
      port="$candidate"
      break
    fi
    docker rm -f "$name" >/dev/null 2>&1 || true
  done
  if [ -z "$port" ]; then
    echo "cannot start $name on a free port" >&2
    exit 1
  fi
  url="http://127.0.0.1:$port"

  ready=false
  for _ in $(seq 1 60); do
    if curl -fsS "$url/api/v1/version" >/dev/null 2>&1; then
      ready=true
      break
    fi
    sleep 1
  done
  if [ "$ready" != true ]; then
    echo "Forgejo $version did not become ready" >&2
    docker logs "$name" >&2 || true
    exit 1
  fi

  docker exec -u git "$name" forgejo admin user create \
    --admin --username "$USERNAME" --password "$PASSWORD" \
    --email "$USERNAME@example.com" --must-change-password=false >/dev/null

  token="$(docker exec -u git "$name" forgejo admin user generate-access-token \
    --username "$USERNAME" --token-name fjo-integration --scopes all --raw)"

  with_runner=0
  if [ "$WITH_RUNNER" = 1 ]; then
    runner="$name-runner"
    containers+=("$runner")
    with_runner="$(start_runner "$name" "$network" "$runner")"
  fi

  FJO_TEST_RUNNER="$with_runner" \
  FJO_TEST_FORGEJO_URL="$url" \
  FJO_TEST_FORGEJO_TOKEN="$token" \
  FJO_TEST_FORGEJO_VERSION="$version" \
    go test -tags=integration ./test/integration -count=1 -v

  docker rm -f "$name" >/dev/null
  docker rm -f "$name-runner" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
done

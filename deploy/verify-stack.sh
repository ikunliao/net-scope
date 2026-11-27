#!/bin/sh
set -eu

compose_file="${COMPOSE_FILE:-deploy/docker-compose.yml}"

sh deploy/verify-backend.sh

frontend_id="$(docker compose -f "$compose_file" ps -q frontend)"
if [ -z "$frontend_id" ]; then
  echo "frontend container is not running" >&2
  exit 1
fi

image_id="$(docker inspect --format '{{.Image}}' "$frontend_id")"
architecture="$(docker image inspect --format '{{.Architecture}}' "$image_id")"
os_name="$(docker image inspect --format '{{.Os}}' "$image_id")"
runtime_user="$(docker inspect --format '{{.Config.User}}' "$frontend_id")"
network_mode="$(docker inspect --format '{{.HostConfig.NetworkMode}}' "$frontend_id")"
readonly_root="$(docker inspect --format '{{.HostConfig.ReadonlyRootfs}}' "$frontend_id")"

[ "$architecture" = "amd64" ] || { echo "unexpected frontend architecture: $architecture" >&2; exit 1; }
[ "$os_name" = "linux" ] || { echo "unexpected frontend image OS: $os_name" >&2; exit 1; }
case "$runtime_user" in
  ""|0|0:0|root|root:root) echo "frontend is running as root" >&2; exit 1 ;;
esac
[ "$network_mode" = "host" ] || { echo "frontend network mode is not host: $network_mode" >&2; exit 1; }
[ "$readonly_root" = "true" ] || { echo "frontend root filesystem is writable" >&2; exit 1; }

attempt=0
health=""
while [ "$attempt" -lt 30 ]; do
  health="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}missing{{end}}' "$frontend_id")"
  [ "$health" = "healthy" ] && break
  attempt=$((attempt + 1))
  sleep 2
done
[ "$health" = "healthy" ] || { echo "frontend health is $health" >&2; exit 1; }

docker exec "$frontend_id" nginx -t >/dev/null
wget -qO- http://127.0.0.1:8088/healthz | grep -q '^ok$'
wget -qO- http://127.0.0.1:8088/ | grep -qi '<div id="root"></div>'
wget -qO- 'http://127.0.0.1:8088/api/v1/flows?limit=1' | grep -q '"items"'

echo "NetScope stack verification passed"
echo "frontend image: linux/amd64"
echo "frontend user: $runtime_user"
echo "frontend network: host"
echo "frontend root filesystem: read-only"
echo "frontend health: healthy"
echo "same-origin REST proxy: healthy"
echo "Web UI: http://<router-lan-ip>:8088/"
echo "WebSocket: verify /api/v1/ws returns 101 in browser developer tools"

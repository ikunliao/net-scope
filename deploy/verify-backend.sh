#!/bin/sh
set -eu

compose_file="${COMPOSE_FILE:-deploy/docker-compose.yml}"
container_id="$(docker compose -f "$compose_file" ps -q backend)"

if [ -z "$container_id" ]; then
  echo "backend container is not running" >&2
  exit 1
fi

image_id="$(docker inspect --format '{{.Image}}' "$container_id")"
architecture="$(docker image inspect --format '{{.Architecture}}' "$image_id")"
os_name="$(docker image inspect --format '{{.Os}}' "$image_id")"
runtime_user="$(docker inspect --format '{{.Config.User}}' "$container_id")"
network_mode="$(docker inspect --format '{{.HostConfig.NetworkMode}}' "$container_id")"

[ "$architecture" = "amd64" ] || { echo "unexpected architecture: $architecture" >&2; exit 1; }
[ "$os_name" = "linux" ] || { echo "unexpected image OS: $os_name" >&2; exit 1; }
case "$runtime_user" in
  ""|0|0:0|root|root:root) echo "backend is running as root" >&2; exit 1 ;;
esac
[ "$network_mode" = "host" ] || { echo "network mode is not host: $network_mode" >&2; exit 1; }

data_rw="$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.RW}}{{end}}{{end}}' "$container_id")"
ca_rw="$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/run/netscope-ca"}}{{.RW}}{{end}}{{end}}' "$container_id")"
[ "$data_rw" = "true" ] || { echo "/data is not a writable persistent mount" >&2; exit 1; }
[ "$ca_rw" = "false" ] || { echo "CA mount is missing or writable" >&2; exit 1; }

docker exec "$container_id" sh -c 'test "$(id -u)" != 0 && test -w /data && test ! -w /run/netscope-ca'

attempt=0
health=""
while [ "$attempt" -lt 30 ]; do
  health="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}missing{{end}}' "$container_id")"
  [ "$health" = "healthy" ] && break
  attempt=$((attempt + 1))
  sleep 2
done
[ "$health" = "healthy" ] || { echo "backend health is $health" >&2; exit 1; }

docker exec "$container_id" wget -qO- http://127.0.0.1:9000/healthz >/dev/null

echo "backend Docker verification passed"
echo "image: linux/amd64"
echo "user: $runtime_user"
echo "network: host"
echo "/data: writable persistent volume"
echo "CA: read-only"
echo "health: healthy"


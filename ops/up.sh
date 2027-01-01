#!/usr/bin/env bash
#
# Start or update Long-Lewis Ops beside the current dashboard.
#
#   ./up.sh          build and start, or rebuild after an update
#   ./up.sh down     stop and remove it; the current dashboard is not touched
#
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"

PORT="${OPS_PORT:-8090}"
ENV_FILE=../.env
[ -f "$ENV_FILE" ] || ENV_FILE=/dev/null

# The network the current dashboard is on. Joining it is how this app reaches
# http://gatus:8080 without going out through the host and its firewall.
GATUS_NETWORK="$(docker inspect -f '{{range $name, $_ := .NetworkSettings.Networks}}{{println $name}}{{end}}' gatus 2>/dev/null | head -n 1 || true)"
if [ -z "$GATUS_NETWORK" ]; then
  if [ "${1:-}" != "down" ]; then
    echo "The current dashboard (container \"gatus\") is not running, and this one reads from it."
    echo "Start that first:  cd .. && docker compose up -d"
    exit 1
  fi
  GATUS_NETWORK=unused
fi
OPS_VERSION="$(git rev-list --count HEAD 2>/dev/null || echo dev)"
export GATUS_NETWORK OPS_VERSION

compose() { docker compose --env-file "$ENV_FILE" -f docker-compose.yml "$@"; }

if [ "${1:-}" = "down" ]; then
  compose down
  exit 0
fi

compose up -d --build

echo "Waiting for it to answer..."
for _ in $(seq 1 45); do
  state="$(docker inspect -f '{{.State.Health.Status}}' ll-ops 2>/dev/null || true)"
  if [ "$state" = "healthy" ]; then
    ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
    echo
    echo "  Running.  http://${ip:-<box-ip>}:${PORT}"
    echo "  TV wall:  http://${ip:-<box-ip>}:${PORT}/wall"
    echo
    if [ -z "$(compose config 2>/dev/null | sed -n 's/^ *S1_API_TOKEN: *"\{0,1\}\([^"]*\)"\{0,1\}$/\1/p')" ]; then
      echo "  S1_BASE_URL or S1_API_TOKEN is not in ../.env, so the computer and"
      echo "  vulnerability lists will be empty."
    fi
    exit 0
  fi
  sleep 1
done
echo "It started but is not answering. The last lines of its log:"
docker logs --tail 30 ll-ops
exit 1

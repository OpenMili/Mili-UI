#!/bin/sh
# Test the actual archive without binding any ports or contacting external services.
set -eu
release=${1:-dist/mili-release}
image="${MILI_IMAGE_REPO:-ghcr.io/openmili/mili-ui}:$(cat "$release/version.txt")-amd64"
docker load -i "$release/mili-docker-linux-amd64.tar.gz"
name="mili-test-$$"
volume=$(docker volume create)
container=''
cleanup() {
  if [ -n "$container" ]; then docker rm -f "$container" >/dev/null; fi
  docker volume rm "$volume" >/dev/null
}
trap cleanup EXIT
container=$(docker run -d --network none --name "$name" -v "$volume:/var/lib/openmili-vpn/data" "$image")
verify() {
  for n in $(seq 1 45); do
    if docker exec "$container" wget -q -T 3 -O - http://127.0.0.1:8080/api/v1/health 2>/dev/null | grep -Fq '"core":"applied"'; then
      [ "$(docker exec "$container" openmili-panel --edition)" = full ]
      docker exec "$container" mili info | grep '· full' >/dev/null
      printf '0\n' | docker exec -i "$container" mili --lang zh-CN | grep -Fq '内核状态  ● 运行中'
      docker exec "$container" openmili-panel --show-info | grep -qx 'NODES_TOTAL=0'
      docker exec "$container" openmili-panel --show-info | grep -qx 'SUBS_TOTAL=0'
      return 0
    fi
    sleep 1
  done
  echo 'Container failed readiness checks.' >&2
  return 1
}
verify
docker exec "$container" openmili-panel --set-path /smoke-test >/dev/null
docker restart "$container" >/dev/null
verify
docker exec "$container" wget -qO- http://127.0.0.1:8080/api/v1/auth/status | grep -Fq '"webPath":"/smoke-test"'
echo 'Docker installation, core, CLI and persistence OK'

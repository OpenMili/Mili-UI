#!/bin/sh
# Pull a prebuilt full image. Publish no new ports on an existing container.
set -eu
image=${MILI_IMAGE:-ghcr.io/openmili/mili-ui:latest}
name=${MILI_CONTAINER_NAME:-mili-ui}
volume=${MILI_VOLUME:-mili-ui-data}
port=${MILI_PORT:-8080}
case "$port" in ''|*[!0-9]*|??????*) echo 'MILI_PORT must be 1-65535' >&2; exit 1;; esac
[ "$port" -gt 0 ] && [ "$port" -le 65535 ] || { echo 'MILI_PORT must be 1-65535' >&2; exit 1; }
for id in "$name" "$volume"; do
  case "$id" in ''|[!a-zA-Z0-9]*|*[!a-zA-Z0-9_.-]*) echo 'Invalid container or volume name' >&2; exit 1;; esac
done
[ "$(uname -s)" = Linux ] || { echo 'Linux Docker host required.' >&2; exit 1; }
command -v docker >/dev/null || { echo '请先安装 Docker Engine。Install Docker Engine first.' >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo 'Docker 未就绪，请启动 Docker 并检查权限。' >&2; exit 1; }
if docker container inspect "$name" >/dev/null 2>&1; then
  printf '容器 %s 已存在，未替换。查看面板信息：docker exec %s mili info\n' "$name" "$name" >&2
  exit 1
fi
if [ "${MILI_PULL:-always}" != never ] && ! docker pull "$image"; then
  [ -z "${MILI_IMAGE:-}" ] || exit 1
  echo 'GHCR 暂不可用，正在从 GitHub Release 下载并校验镜像。' >&2
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;;
    armv7*) arch=armv7 ;; i[3-6]86|x86) arch=386 ;; *) exit 1 ;;
  esac
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  base=https://github.com/OpenMili/Mili-UI/releases
  version=$(curl -fsSL --retry 2 "$base/latest/download/version.txt")
  printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || exit 1
  asset="mili-docker-linux-$arch.tar.gz"
  curl -fsSL --retry 2 "$base/download/$version/checksums.txt" -o "$tmp/checksums.txt"
  digest=$(awk -v file="$asset" '$2==file || $2==("*" file) {sum=$1;n++} END{if(n!=1 || length(sum)!=64 || sum ~ /[^0-9a-f]/)exit 1;print sum}' "$tmp/checksums.txt")
  curl -fsSL --retry 2 "$base/download/$version/$asset" -o "$tmp/$asset"
  (cd "$tmp" && printf '%s  %s\n' "$digest" "$asset" | sha256sum -c -)
  image="ghcr.io/openmili/mili-ui:$version-$arch"
  docker load -i "$tmp/$asset"
  docker image inspect "$image" >/dev/null
fi
# Initialize the persistent volume before launching the service. Initial credentials
# are returned here, not in the long-running container's logs. Never reset existing data.
init=$(docker run --rm --network host -i -v "$volume:/var/lib/openmili-vpn/data" --entrypoint /bin/sh "$image" -ec '
  d=/var/lib/openmili-vpn/data
  if [ -f "$d/openmili.db" ]; then
    existing=$(openmili-panel --data-dir "$d" --show-info | sed -n "s/^LISTEN_PORT=//p")
    openmili-panel --check-port "$existing" >/dev/null || exit 1
  else
    openmili-panel --check-port "$1" >/dev/null || { echo "面板端口 $1 已占用，请设置 MILI_PORT。" >&2; exit 1; }
    printf "\n" | openmili-panel --data-dir "$d" --set-admin-stdin admin
    openmili-panel --data-dir "$d" --set-port "$1"
  fi
  openmili-panel --data-dir "$d" --show-info
' sh "$port" </dev/null)
field() { printf '%s\n' "$init" | sed -n "s/^$1=//p" | head -n 1; }
port=$(field LISTEN_PORT)
path=$(field WEB_PATH)
[ -n "$port" ] && [ -n "$path" ] || { echo 'Invalid panel metadata' >&2; exit 1; }
# Host networking makes subsequently configured TCP and UDP inbounds reachable.
if ! docker run -d --name "$name" --restart unless-stopped --network host \
    -v "$volume:/var/lib/openmili-vpn/data" "$image" >/dev/null; then
  printf '启动失败，数据卷已保留：%s\n' "$volume" >&2
  exit 1
fi
ready=0
for n in $(seq 1 45); do
  health=$(docker exec "$name" wget -q -T 2 -O - "http://127.0.0.1:$port/api/v1/health" 2>/dev/null || true)
  if [ "$(docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null)" = true ] && printf '%s' "$health" | grep -q '"edition":"full"'; then ready=1; break; fi
  sleep 1
done
ip=$(hostname -I 2>/dev/null | awk '{print $1}')
case "$ip" in *:*) ip="[$ip]" ;; '') ip=127.0.0.1 ;; esac
printf '\nMili-UI · Docker 完整版\n面板地址  http://%s:%s%s\n账号      %s\n' "$ip" "$port" "$path" "$(field USERNAME)"
if [ -n "$(field PASSWORD)" ]; then printf '初始密码  %s\n' "$(field PASSWORD)"; else echo '密码      沿用原密码'; fi
printf '管理菜单  docker exec -it %s mili\n' "$name"
if [ "$ready" != 1 ]; then printf '面板未就绪，请查看 docker logs %s\n' "$name" >&2;exit 1;fi
if ! printf '%s' "$health" | grep -q '"core":"applied"'; then
  echo '面板可用，内核未启动。请检查 443、9090 是否被占用及内核日志。' >&2
  exit 1
fi

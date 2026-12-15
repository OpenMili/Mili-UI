#!/bin/sh
# Mili-UI Docker host menu
# This installer saves a standalone, non-secret copy as mili-docker. No Docker
# socket is mounted into the panel. Existing native commands are never replaced.
set -eu
umask 077
saved_name=
saved_volume=
saved_image=
saved_network=
network=${saved_network:-${MILI_NETWORK:-host}}
case "$network" in host|none) ;; *) printf 'MILI_NETWORK must be host or none.\n' >&2;exit 1;; esac
name=${saved_name:-${MILI_CONTAINER_NAME:-mili-ui}}
volume=${saved_volume:-${MILI_VOLUME:-mili-ui-data}}
official=ghcr.io/openmili/mili-ui
source_image=${saved_image:-${MILI_IMAGE:-$official:latest}}
data=/var/lib/openmili-vpn/data
port=${MILI_PORT:-}
base=https://github.com/OpenMili/Mili-UI/releases
bin_dir=${MILI_BIN_DIR:-/usr/local/bin}
if [ -n "$saved_name" ]; then
  bin_dir=$(dirname "$(readlink -f "$0")")
elif [ -z "${MILI_BIN_DIR:-}" ] && [ "$(id -u)" -ne 0 ] && [ ! -w "$bin_dir" ]; then
  bin_dir=$HOME/.local/bin
fi
# Color is a property of the host terminal. docker exec -i does not allocate a TTY.
color=0 accent='' reset='' cyan='' warning=''
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != dumb ]; then
  color=1 accent='\033[95m' reset='\033[0m' cyan='\033[36m' warning='\033[31m'
fi
controller=$bin_dir/mili-docker
alias_path=$bin_dir/mili
error() { printf 'Mili-UI · %s\n' "$*" >&2; }
fail() { error "$@"; exit 1; }
exists() { [ -e "$1" ] || [ -L "$1" ]; }
confirm() {
  printf '%s [y/N] ' "$1" >&2
  IFS= read -r answer || return 1
  case "$answer" in y|Y|yes|YES) return 0;; *) return 1;; esac
}
help_text() {
  if [ -z "$saved_name" ]; then
    printf '%s\n' 'sh install-docker.sh [--menu-only]' '默认安装 Docker 完整版。已有标准容器时只修复菜单。' \
      '可设置 MILI_CONTAINER_NAME、MILI_VOLUME、MILI_PORT、MILI_IMAGE 和 MILI_BIN_DIR。'
  else
    printf '%s\n' 'mili-docker [info|host|passwd|reset-admin|https|status|logs|start|stop|restart|reload]' \
      'mili-docker check-updates | update [--yes] | backup [主机文件] | restore <主机文件> | uninstall'
  fi
}
case "${1:-}" in help|-h|--help) help_text;exit 0;; esac
for id in "$name" "$volume"; do
  case "$id" in ''|[!a-zA-Z0-9]*|*[!a-zA-Z0-9_.-]*) fail '容器名或数据卷名无效。';; esac
done
case "$source_image" in ''|[!a-zA-Z0-9]*|*[!a-zA-Z0-9./_:@-]*) fail '无效的 Docker 镜像名。';; esac
case "$bin_dir" in /*) ;; *) fail '菜单目录须使用绝对路径。';; esac
[ "$(uname -s)" = Linux ] || fail '需要 Linux Docker 主机。'
command -v docker >/dev/null || fail '请先安装 Docker Engine。'
docker info >/dev/null 2>&1 || fail 'Docker 未就绪，请启动 Docker 并检查权限。'

# Never act on a different container that happens to reuse the saved name.
inspect() { docker container inspect -f "$1" "$cid"; }
bind_container() {
  cid=$(docker container inspect -f '{{.Id}}' "$name") || fail "找不到容器 $name。"
  expected="/$name Mili-UI /usr/local/bin/openmili-panel 0 $network unless-stopped 1 volume $volume $data true"
  actual=$(inspect '{{.Name}} {{index .Config.Labels "org.opencontainers.image.title"}} {{.Path}} {{len .Args}} {{.HostConfig.NetworkMode}} {{.HostConfig.RestartPolicy.Name}} {{len .Mounts}} {{range .Mounts}}{{.Type}} {{.Name}} {{.Destination}} {{.RW}}{{end}}')
  [ "$actual" = "$expected" ] || fail "容器 $name 与标准安装不符，请核对名称和数据卷。未修改。"
  [ -z "$(inspect '{{index .Config.Labels "com.docker.compose.project"}}')" ] || fail '该容器由 Compose 管理，请使用原方式维护。'
  old_image=$(inspect '{{.Image}}')
  check_image "$old_image"
  configured_image=$(inspect '{{.Config.Image}}')
  if [ "$source_image" = "$official:latest" ]; then
    case "$configured_image" in "$official":*) ;; *) fail '自定义镜像请指定原 MILI_IMAGE。';; esac
  elif [ "$configured_image" != "$source_image" ]; then
    fail '镜像与原实例不匹配，请核对 MILI_IMAGE。'
  fi
}
check_image() {
  title=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.title"}} {{json .Config.Entrypoint}}' "$1") || return 1
  [ "$title" = 'Mili-UI ["/usr/local/bin/openmili-panel"]' ] || { error '镜像不是 Mili-UI 面板。';return 1; }
}
state() { inspect '{{.State.Status}}'; }
require_running() { [ "$(state)" = running ] || fail '容器未运行，请先执行 mili-docker start。'; }
# Only the host can see the 1Panel firewall chains.
onepanel=0
if command -v iptables >/dev/null 2>&1 && iptables -S INPUT 2>/dev/null | grep -Eq ' -j 1PANEL_BASIC(_BEFORE|_AFTER)?$'; then onepanel=1; fi
inside() {
  require_running
  if [ -t 0 ] && [ -t 1 ]; then
    docker exec -it -e NO_COLOR="${NO_COLOR:-}" -e MILI_1PANEL="$onepanel" "$cid" mili "$@"
  elif [ "$#" -eq 0 ] || [ "$1" = passwd ] || [ "$1" = host ]; then
    docker exec -i -e MILI_1PANEL="$onepanel" "$cid" mili "$@"
  else
    docker exec -e MILI_1PANEL="$onepanel" "$cid" mili "$@"
  fi
}
metadata() { docker exec "$cid" openmili-panel --show-info; }
field() { printf '%s\n' "$1" | sed -n "s/^$2=//p" | head -n 1; }
wait_ready() {
  for _ in $(seq 1 45); do
    case "$(state)" in exited|dead|restarting) break;; esac
    health=$(docker exec "$cid" wget -q -T 2 -O - "http://127.0.0.1:$port/api/v1/health" 2>/dev/null || true)
    if printf '%s' "$health" | grep -Fq '"edition":"full"' && printf '%s' "$health" | grep -Fq '"core":"applied"'; then return 0; fi
    sleep 1
  done
  error "面板或内核未就绪。请检查端口并查看 docker logs $name。"
  return 1
}
service() {
  case "$1" in
    stop) docker stop "$cid" >/dev/null; echo '容器已停止。';return;;
    start|restart) docker "$1" "$cid" >/dev/null;;
  esac
  port=$(field "$(metadata)" LISTEN_PORT)
  [ -n "$port" ] && wait_ready || return 1
  echo '面板和 sing-box 已就绪。'
}

# The release is published before the registry index. Pull its exact version
# when available and fall back to the matching checksummed Docker archive.
fetch_image() {
  image=$source_image version=
  if [ "${MILI_PULL:-always}" = never ]; then return; fi
  if [ "$source_image" != "$official:latest" ]; then docker pull "$image"; return; fi
  version=$(curl -fsSL --retry 2 --max-time 25 "$base/latest/download/version.txt" || true)
  if [ -z "$version" ]; then docker pull "$image";return;fi
  case "$version" in *[!v0-9.]*) fail '发行版本号无效。';; esac
  printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail '发行版本号无效。'
  image="$official:$version"
  if docker pull "$image"; then return; fi
  echo '改用 GitHub Release 校验并导入镜像。' >&2
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;;
    armv7*) arch=armv7 ;; i[3-6]86|x86) arch=386 ;; *) fail '不支持此架构。' ;;
  esac
  image="$official:$version-$arch"
  (
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    asset="mili-docker-linux-$arch.tar.gz"
    curl -fsSL --retry 2 --max-time 60 "$base/download/$version/checksums.txt" -o "$tmp/checksums.txt"
    digest=$(awk -v file="$asset" '$2==file || $2==("*" file) {sum=$1;n++} END{if(n!=1 || length(sum)!=64 || sum ~ /[^0-9a-f]/)exit 1;print sum}' "$tmp/checksums.txt")
    curl -fsSL --retry 2 --max-time 300 "$base/download/$version/$asset" -o "$tmp/$asset"
    (cd "$tmp" && printf '%s  %s\n' "$digest" "$asset" | sha256sum -c -)
    docker load -i "$tmp/$asset"
  )
}
prepare_image() {
  fetch_image
  candidate=$(docker image inspect -f '{{.Id}}' "$image")
  check_image "$candidate"
  if [ -n "${version:-}" ]; then
    [ "$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$candidate")" = "$version" ] || fail '镜像版本不匹配。'
  fi
}
create_container() {
  docker create --pull=never --name "$1" --network "$network" --restart unless-stopped \
    --label io.openmili.managed=docker --env MILI_HOST_MENU=1 --volume "$volume:$data" "$image"
}
install_menu() {
  mkdir -p "$bin_dir"
  if exists "$controller"; then
    [ -f "$controller" ] && [ ! -L "$controller" ] && grep -qx '# Mili-UI Docker host menu' "$controller" &&
      grep -Fxq "saved_name=$name" "$controller" && grep -Fxq "saved_volume=$volume" "$controller" ||
      fail "$controller 已用于其他实例或程序，请指定其他 MILI_BIN_DIR。"
  fi
  [ -f "$0" ] || fail '请先将安装脚本下载到文件后运行。'
  new=$(mktemp "$bin_dir/.mili-docker.XXXXXX")
  if ! sed -e "s|^saved_name=$|saved_name=$name|" -e "s|^saved_volume=$|saved_volume=$volume|" \
      -e "s|^saved_image=$|saved_image=$source_image|" -e "s|^saved_network=$|saved_network=$network|" "$0" >"$new" || ! sh -n "$new" ||
      ! chmod 0755 "$new" || ! mv -f "$new" "$controller"; then
    rm -f "$new";fail '宿主机菜单安装失败。'
  fi
  if ! exists "$alias_path" && ! command -v mili >/dev/null 2>&1; then ln -s mili-docker "$alias_path";fi
  command_name=mili-docker
  if [ "$(readlink "$alias_path" 2>/dev/null || true)" = mili-docker ]; then command_name=mili;fi
  if [ "$(command -v "$command_name" 2>/dev/null || true)" != "$bin_dir/$command_name" ]; then
    command_name=$bin_dir/$command_name
    if [ "$bin_dir" = "${HOME:-}/.local/bin" ]; then echo '当前终端可运行 export PATH="$HOME/.local/bin:$PATH" 启用快捷命令。';fi
  fi
  if [ "${attach_only:-no}" = yes ]; then printf '宿主机菜单  %s\n' "$command_name";fi
  if [ "$command_name" = mili-docker ]; then echo '已保留原有的 mili 命令。';fi
}
# A disposable container supplies a real TTY for the wizard, including hidden
# password input. Its result stays on tmpfs and is never logged by the daemon.
first_run() (
  setup_id=$(docker run --rm -d --pull=never --network "$network" --log-driver none \
    -v "$volume:$data" --entrypoint /bin/sh "$candidate" -c 'exec sleep 3600')
  trap 'docker rm -f "$setup_id" >/dev/null 2>&1 || true' EXIT
  trap 'exit 130' HUP INT TERM
  if docker exec "$setup_id" test -f "$data/openmili.db"; then
    existing=$(docker exec "$setup_id" openmili-panel --show-info)
    docker exec "$setup_id" openmili-panel --check-port "$(field "$existing" LISTEN_PORT)" >/dev/null
    printf '%s\n' "$existing"
    exit 0
  fi
  set -- --init-panel --setup-lang "${OPENMILI_LANG:-}" --setup-port "$port" \
    --setup-host "${MILI_HOST:-}" --setup-path "${MILI_WEB_PATH:-}"
  if [ -t 0 ] && [ "${MILI_AUTO:-0}" != 1 ]; then
    docker exec -it "$setup_id" sh -ec 'umask 077; exec openmili-panel "$@" > /dev/shm/mili-result' sh "$@" >&2
    docker exec "$setup_id" cat /dev/shm/mili-result
  else
    docker exec "$setup_id" openmili-panel "$@" --setup-auto
  fi
)
install_panel() {
  if docker container inspect "$name" >/dev/null 2>&1; then
    bind_container
    attach_only=yes
    install_menu
    printf '已接入 %s，容器和数据保持原样。\n' "$name";return
  fi
  [ "${1:-}" != --menu-only ] || fail "找不到 $name，未创建新容器。"
  if exists "$controller"; then fail "已存在 $controller，请核对原实例。"; fi
  mkdir -p "$bin_dir"
  [ -w "$bin_dir" ] && [ -f "$0" ] || fail '请将脚本下载到文件，并确认菜单目录可写。'
  attached=$(docker ps -aq --filter "volume=$volume")
  if [ -n "$attached" ]; then fail "数据卷 $volume 正由其他容器使用。"; fi
  printf '\n  %b◢◤%b  Mili-UI  ·  Docker 完整版\n  ────────────────────────────────────\n' "$accent" "$reset"
  printf '  %b█░░%b  1/3   准备并校验镜像\n' "$cyan" "$reset"
  prepare_image
  printf '  %b██░%b  2/3   配置面板\n' "$cyan" "$reset"
  init=$(first_run)
  port=$(field "$init" LISTEN_PORT)
  path=$(field "$init" WEB_PATH)
  [ -n "$port" ] && [ -n "$path" ] || fail '无法读取面板信息。'
  printf '  %b███%b  3/3   启动容器并检查面板与内核\n' "$cyan" "$reset"
  cid=$(create_container "$name")
  [ "$(inspect '{{.Image}}')" = "$candidate" ] || fail '镜像已变更，请重新检查。'
  docker start "$cid" >/dev/null
  install_menu
  ready=1
  wait_ready || ready=0
  scheme=http
  tls_port=$(field "$(metadata)" TLS_PORT)
  if [ "${tls_port:-0}" -gt 0 ]; then
    if docker exec "$cid" wget --no-check-certificate -q -T 3 -O - "https://127.0.0.1:$tls_port/api/v1/health" 2>/dev/null | grep -Fq '"status":"ok"'; then
      scheme=https
    else
      error 'HTTPS 未就绪，请先使用 HTTP，并检查证书和端口。'
    fi
  fi
  if [ "$ready" = 1 ]; then
    printf '\n  %b✓ %s%b\n' "$cyan" 'Mili-UI  ·  Docker  ·  OK' "$reset"
  fi
  printf '%s\n' "$init" | docker exec -i -e MILI_COLOR="$color" -e MILI_1PANEL="$onepanel" "$cid" mili setup-result "$command_name" "$scheme"
  init=''
  [ "$ready" = 1 ] || exit 1
}

remove_panel() {
  echo "将移除容器 $name 和宿主机菜单，保留数据卷 $volume。"
  confirm '确认卸载？' || return 0
  if [ "$(state)" = running ]; then docker stop "$cid" >/dev/null;fi
  docker rm "$cid" >/dev/null
  if [ "$(readlink "$alias_path" 2>/dev/null || true)" = mili-docker ]; then rm -f "$alias_path";fi
  rm -f "$controller"
  printf '已卸载。数据卷 %s 已保留，使用同一数据卷重新安装即可恢复。\n' "$volume"
}
backup_data() (
  require_running
  target=${1:-./Mili-UI-backup-$(date +%Y%m%d-%H%M%S).json}
  case "$target" in /*) ;; *) target=$PWD/$target;; esac
  if exists "$target"; then fail "文件已存在，未覆盖 $target";fi
  temp=$(mktemp "$target.XXXXXX")
  trap 'rm -f "$temp"' EXIT
  docker exec "$cid" sh -ec '
    f=$(mktemp);trap '\''rm -f "$f"'\'' EXIT
    openmili-panel --backup "$f" >/dev/null
    cat "$f"
  ' > "$temp"
  [ -s "$temp" ] && ln "$temp" "$target" || exit 1
  printf '备份已保存到宿主机 %s，请妥善保管。\n' "$target"
)
restore_data() {
  require_running
  [ -f "${1:-}" ] && [ -s "$1" ] || fail '请指定宿主机 JSON 备份文件。'
  confirm '恢复将替换当前面板数据并重启，继续？' || return 0
  backup_data
  docker exec -i "$cid" sh -ec '
    f=$(mktemp);trap '\''rm -f "$f"'\'' EXIT
    cat > "$f"
    openmili-panel --restore "$f"
  ' < "$1"
  service restart
}

# Preserve the stopped container, image and a cold data snapshot until the new
# instance has passed its live health check. Target only recorded container IDs.
rollback() {
  trap - EXIT HUP INT TERM
  set +e
  if [ -n "$replacement" ]; then
    docker rm -f "$replacement" >/dev/null || { error "新容器未移除，请检查 $replacement。原容器 $previous，快照 $snapshot。"; return 1; }
  fi
  if [ "$migrated" = yes ]; then
    docker run --rm --network none --entrypoint sh -v "$snapshot:/snapshot:ro" -v "$volume:/store" "$old_image" -ec '
      test -s /snapshot/openmili.db
      failed=$(mktemp -d /store/.mili-failed.XXXXXX)
      for item in /store/* /store/.[!.]* /store/..?*; do
        [ "$item" = "$failed" ] && continue
        if [ -e "$item" ] || [ -L "$item" ]; then mv "$item" "$failed/";fi
      done
      cp -a /snapshot/. /store/
    ' || { error "恢复数据失败，已保留原容器 $previous 和快照 $snapshot。";return 1; }
  fi
  if [ "$renamed" = yes ]; then docker rename "$previous" "$name" || { error "请检查原容器 $previous 和快照 $snapshot。";return 1; }; fi
  cid=$previous
  if docker start "$cid" >/dev/null && wait_ready; then
    error '更新失败，已恢复原容器和数据。'
    docker volume rm "$snapshot" >/dev/null || error "快照保留在 $snapshot。"
  else
    error "请检查原容器 $previous 和快照 $snapshot。"
  fi
}
update_image() (
  require_running
  [ "$#" -le 1 ] || fail 'Docker 版仅支持整镜像更新。'
  case "${1:-}" in ''|--yes) ;; *) fail 'Docker 版随镜像整体更新，请执行 mili-docker update。';; esac
  # Refuse custom run settings that would be lost by recreating the container.
  actual_env=$(inspect '{{range .Config.Env}}{{if ne . "MILI_HOST_MENU=1"}}{{println .}}{{end}}{{end}}')
  image_env=$(docker image inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$old_image")
  [ "$actual_env" = "$image_env" ] &&
    [ "$(inspect '{{.HostConfig.Privileged}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.Memory}} {{.HostConfig.NanoCpus}} {{if or (index .HostConfig "CapAdd") (index .HostConfig "Devices") (index .HostConfig "Dns") (index .HostConfig "ExtraHosts") (index .HostConfig "SecurityOpt") (index .HostConfig "CapDrop") (index .HostConfig "PortBindings") (index .HostConfig "CpusetCpus") (index .HostConfig "Sysctls") (index .HostConfig "Tmpfs")}}custom{{else}}standard{{end}}')" = 'false false 0 0 standard' ] ||
    fail '检测到自定义容器参数，请按原部署方式升级。'
  prepare_image
  if [ "$candidate" = "$old_image" ]; then echo '当前镜像已是最新，容器未重启。';exit 0;fi
  from=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$old_image")
  to=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$candidate")
  if [ "$source_image" = "$official:latest" ] && [ "$(docker exec "$cid" openmili-panel --compare-release "$from,$to")" = ahead ]; then
    fail '当前镜像高于稳定版，已取消降级。'
  fi
  printf 'Mili-UI Docker  %s → %s\n' "$from" "$to"
  if [ "${1:-}" != --yes ]; then confirm '更新会短暂停止服务并保留数据，继续？' || exit 0;fi
  [ "$(docker ps -aq --no-trunc --filter "volume=$volume")" = "$cid" ] || fail '其他容器正在使用此数据卷，已取消。'
  port=$(field "$(metadata)" LISTEN_PORT)
  [ -n "$port" ] || fail '无法确认面板端口。'
  previous=$cid replacement='' renamed=no migrated=no
  snapshot=$(docker volume create --label io.openmili.snapshot="$name")
  trap rollback EXIT
  trap 'exit 130' HUP INT TERM
  docker stop "$previous" >/dev/null
  docker run --rm --network none --entrypoint sh -v "$volume:/store:ro" -v "$snapshot:/snapshot" "$old_image" -ec '
    test -s /store/openmili.db
    cp -a /store/. /snapshot/
    test -s /snapshot/openmili.db
  '
  docker rename "$previous" "$name-previous-$$"
  renamed=yes
  replacement=$(create_container "$name")
  cid=$replacement
  [ "$(inspect '{{.Image}}')" = "$candidate" ] || exit 1
  migrated=yes
  docker start "$cid" >/dev/null
  wait_ready || exit 1
  trap - EXIT HUP INT TERM
  docker rm "$previous" >/dev/null || error "已保留旧容器 $previous。"
  docker volume rm "$snapshot" >/dev/null || error "已保留快照 $snapshot。"
  echo '已更新，面板和 sing-box 均已就绪。'
)

menu_loop() {
  while :; do
    bind_container
    status=$(state)
    lang=$(docker exec "$cid" cat "$data/cli.lang" 2>/dev/null || true)
    printf '\n  %b◢◤%b  Mili-UI  ·  Docker  %s\n' "$accent" "$reset" "$(inspect '{{index .Config.Labels "org.opencontainers.image.version"}}')"
    printf '  ────────────────────────────────────\n'
    case "$lang" in
      ''|zh-*)
        case "$status" in running) status=运行中;; exited|created) status=已停止;; esac
        printf '  %s  ·  %s\n' "$name" "$status"
        printf '\n  %b── 面板与安全%b\n' "$cyan" "$reset"
        printf '%s\n' '  [1]  面板地址与账号    [2]  修改账号密码' '  [A]  修改面板地址      [H]  HTTPS 证书'
        printf '\n  %b── 更新与维护%b\n' "$cyan" "$reset"
        printf '%s\n' '  [U]  检查更新          [4]  更新镜像' '  [3]  备份与恢复        [9]  状态与日志' '  [6]  启动              [7]  停止' '  [8]  重启              [M]  容器内菜单'
        printf '  ────────────────────────────────────\n  %b[5]  卸载并保留数据%b    [0]  退出\n\n  ›  请选择  ' "$warning" "$reset" ;;
      *)
        printf '  %s  ·  %s\n' "$name" "$status"
        printf '\n  %b── Panel%b\n' "$cyan" "$reset"
        printf '%s\n' '  [1]  URL & username    [2]  Credentials' '  [A]  Panel host        [H]  HTTPS'
        printf '\n  %b── Maintenance%b\n' "$cyan" "$reset"
        printf '%s\n' '  [U]  Check updates     [4]  Update image' '  [3]  Backup / restore  [9]  Status & logs' '  [6]  Start             [7]  Stop' '  [8]  Restart           [M]  Container menu'
        printf '  ────────────────────────────────────\n  %b[5]  Remove, keep data%b  [0]  Exit\n\n  ›  Choose an option  ' "$warning" "$reset" ;;
    esac
    IFS= read -r key || break
    case "$key" in
      1) set -- info;; 2) set -- passwd;; 4) set -- update;; 5) set -- uninstall;;
      6) set -- start;; 7) set -- stop;; 8) set -- restart;; 9) set -- status;;
      a|A) set -- host;; u|U) set -- check-updates;; h|H) set -- https;; m|M) set -- container;; 0|q|Q) break;;
      3) printf '1. 备份到当前目录   2. 从文件恢复   0. 返回  '
         IFS= read -r choice || break
         case "$choice" in
           1) set -- backup;;
           2) printf '宿主机备份文件路径  '; IFS= read -r file || break; set -- restore "$file";;
           *) continue;;
         esac;;
      *) continue;;
    esac
    sh "$controller" "$@" || error '操作未完成。'
    [ -e "$controller" ] || break
    printf '按回车返回菜单  '; IFS= read -r _ || break
  done
}
if [ -z "$saved_name" ]; then
  [ "$#" -le 1 ] || { help_text; exit 2; }
  case "${1:-}" in ''|--menu-only) install_panel "$@";; *) help_text;exit 2;; esac
  exit 0
fi
if [ "$#" = 0 ]; then menu_loop;exit 0;fi
command_name=$1;shift
case "$command_name" in
  status|logs|log|info|check-updates|container) ;;
  *) command -v flock >/dev/null || fail '请先安装 util-linux 中的 flock。'
     exec 9<"$controller"; flock -n 9 || fail '另一项操作尚未结束，请稍后再试。';;
esac
bind_container
case "$command_name" in
  start|stop|restart) service "$command_name";;
  status|logs|log) printf '%s · %s\n' "$name" "$(state)";docker logs --tail 30 "$cid";;
  host) inside host "$@";;
  info|passwd|check-updates|reset-admin|disable-2fa|clear-whitelist|reload) inside "$command_name";;
  container) inside;;
  https) inside setup-https && service restart && inside info;;
  update) update_image "$@";;
  backup) backup_data "$@";;
  restore) restore_data "$@";;
  uninstall) remove_panel;;
  *) help_text;exit 2;;
esac

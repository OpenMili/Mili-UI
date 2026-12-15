#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ] && [ -f "$0" ] && command -v sudo >/dev/null 2>&1; then
  case "${1:-}" in -h|--help) ;; *) exec sudo -- sh "$0" "$@" ;; esac
fi

INSTALL_DIR="${INSTALL_DIR:-/opt/openmili-vpn}"
DATA_DIR="${DATA_DIR:-/var/lib/openmili-vpn}"
CONFIG_DIR="${CONFIG_DIR:-/etc/openmili-vpn}"
SINGBOX_VERSION="${SINGBOX_VERSION:-latest}"
OPENMILI_REPO="${OPENMILI_REPO:-OpenMili/Mili-UI}"
PANEL_VERSION="${PANEL_VERSION:-latest}"
EDITION="${MILI_EDITION:-}"
USE_LOCAL=0
MENU_ONLY=0
RELEASE_OVERRIDE="${OPENMILI_RELEASE_BASE:-}"
LISTEN_PORT="${LISTEN_PORT:-}"
WEB_PATH="${WEB_PATH:-}"
PANEL_HOST="${MILI_HOST:-}"
MIRROR="${MIRROR:-}"
NON_INTERACTIVE=0
DO_UNINSTALL=0
UI_LANG="${OPENMILI_LANG:-}"
PORT_EXPLICIT=0
PATH_EXPLICIT=0

C_RESET='\033[0m'
C_BOLD='\033[1m'
C_RED='\033[31m'
C_GREEN='\033[32m'
C_CYAN='\033[36m'
C_ACCENT='\033[95m'

if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ] || [ "${TERM:-}" = dumb ]; then
  C_RESET='' C_BOLD='' C_RED='' C_GREEN='' C_CYAN='' C_ACCENT=''
fi

normalize_lang() {
  case "$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')" in
    zh-tw|zh_tw|zh-hk|zh_hk|hant|tw|2) echo "zh-TW" ;;
    zh*|cn|1) echo "zh-CN" ;;
    en*|3) echo "en-US" ;;
    ja*|jp|4) echo "ja-JP" ;;
    ko*|kr|5) echo "ko-KR" ;;
    ru*|6) echo "ru-RU" ;;
    es*|7) echo "es-ES" ;;
    *) echo "" ;;
  esac
}

load_i18n() {
  case "$1" in
    zh-CN)
      T_BANNER="米粒 sing-box 面板 · 一键安装"
      T_ROOT="请使用 root 权限运行 (sudo sh install.sh)"
      T_DEPS="检查系统依赖"
      T_DL_SB="准备 sing-box 内核"
      T_DL_PANEL="下载并校验面板"
      T_DL_CLI="安装管理菜单 mili"
      T_SVC_START="启动服务并检查运行状态"
      T_DONE="安装完成    面板与 sing-box 已就绪"
      ;;
    zh-TW)
      T_BANNER="米粒 sing-box 面板 · 一鍵安裝"
      T_ROOT="請使用 root 權限執行 (sudo sh install.sh)"
      T_DEPS="正在安裝基礎相依套件..."
      T_DL_SB="正在安裝 sing-box"
      T_DL_PANEL="正在安裝 openmili-panel"
      T_DL_CLI="正在安裝終端控制選單 (mili)"
      T_SVC_START="正在設定並啟動系統服務..."
      T_DONE="米粒 sing-box 面板安裝完成！"
      ;;
    ja-JP)
      T_BANNER="Mili-UI ワンクリックインストーラー"
      T_ROOT="root 権限で実行してください (sudo sh install.sh)"
      T_DEPS="依存パッケージをインストール中..."
      T_DL_SB="sing-box をインストール中"
      T_DL_PANEL="openmili-panel をインストール中"
      T_DL_CLI="ターミナル管理メニュー (mili) を導入中"
      T_SVC_START="システムサービスを設定・起動中..."
      T_DONE="Mili-UI のインストールが完了しました！"
      ;;
    ko-KR)
      T_BANNER="Mili-UI 원클릭 설치 스크립트"
      T_ROOT="root 권한으로 실행하세요 (sudo sh install.sh)"
      T_DEPS="필수 패키지 설치 중..."
      T_DL_SB="sing-box 설치 중"
      T_DL_PANEL="openmili-panel 설치 중"
      T_DL_CLI="터미널 제어 메뉴 (mili) 설치 중"
      T_SVC_START="시스템 서비스 설정 및 시작 중..."
      T_DONE="Mili-UI 설치가 완료되었습니다!"
      ;;
    ru-RU)
      T_BANNER="Установщик Mili-UI в один клик"
      T_ROOT="Запустите от имени root (sudo sh install.sh)"
      T_DEPS="Установка зависимостей..."
      T_DL_SB="Установка sing-box"
      T_DL_PANEL="Установка openmili-panel"
      T_DL_CLI="Установка терминального меню (mili)"
      T_SVC_START="Настройка и запуск службы..."
      T_DONE="Установка Mili-UI завершена!"
      ;;
    es-ES)
      T_BANNER="Instalador en un clic de Mili-UI"
      T_ROOT="Ejecuta como root (sudo sh install.sh)"
      T_DEPS="Instalando dependencias..."
      T_DL_SB="Instalando sing-box"
      T_DL_PANEL="Instalando openmili-panel"
      T_DL_CLI="Instalando menú de terminal (mili)"
      T_SVC_START="Configurando e iniciando el servicio..."
      T_DONE="¡Instalación de Mili-UI completada!"
      ;;
    *)
      T_BANNER="Mili-UI One-Click Installer"
      T_ROOT="Please run as root (sudo sh install.sh)"
      T_DEPS="Installing base dependencies..."
      T_DL_SB="Installing sing-box"
      T_DL_PANEL="Installing openmili-panel"
      T_DL_CLI="Installing terminal control menu (mili)"
      T_SVC_START="Configuring and starting service..."
      T_DONE="Mili-UI installation complete!"
      ;;
  esac
}

show_help() {
  cat <<'EOF'
Mili-sing-box-ui One-Click Installer
Usage: sh install.sh [options]
  --lang <code>            zh-CN | zh-TW | en-US | ja-JP | ko-KR | ru-RU | es-ES
  --host <IP or domain>    Host in the login URL (default: auto-detect)
  --port <port>            Panel listen port (default: random free port)
  --web-path </path>       Panel login path (default: random)
  --data-dir <dir>         Data directory (default: /var/lib/openmili-vpn)
  --version <tag>          Panel release tag or "latest"
  --edition full|lite     Full (default) or Lite for small servers (256 MiB)
  --full | --lite         Install the full or low-memory profile
  --local                 Use a downloaded bundle or local build
  --menu-only             Repair mili for an existing installation without restarting
  --release-base <url>    Download assets from this release directory
  --singbox-version <ver>  sing-box stable version (default: latest)
  --mirror <prefix>        Optional GitHub proxy prefix (e.g. https://ghfast.top/)
  --repo <owner/repo>      GitHub repository (default: OpenMili/Mili-UI)
  -y, --non-interactive    Skip interactive prompts
  --uninstall              Uninstall Mili-UI
  -h, --help               Show this help
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --lang|-l) UI_LANG="$(normalize_lang "${2:-}")"; shift 2 ;;
    --host) PANEL_HOST="${2:?missing host}"; shift 2 ;;
    --port|-p) LISTEN_PORT="${2:?missing port}"; PORT_EXPLICIT=1; shift 2 ;;
    --web-path) WEB_PATH="${2:?missing path}"; PATH_EXPLICIT=1; shift 2 ;;
    --data-dir) DATA_DIR="${2:-/var/lib/openmili-vpn}"; shift 2 ;;
    --version) PANEL_VERSION="${2:-latest}"; shift 2 ;;
    --lite) EDITION=lite; shift ;;
    --full) EDITION=full; shift ;;
    --edition) EDITION="${2:?missing edition}"; shift 2 ;;
    --local) USE_LOCAL=1; shift ;;
    --menu-only) MENU_ONLY=1; shift ;;
    --release-base) RELEASE_OVERRIDE="${2:?missing release base URL}"; shift 2 ;;
    --singbox-version) SINGBOX_VERSION="${2:-latest}"; shift 2 ;;
    --mirror) MIRROR="${2:-}"; shift 2 ;;
    --repo) OPENMILI_REPO="${2:-OpenMili/Mili-UI}"; shift 2 ;;
    -y|--non-interactive) NON_INTERACTIVE=1; shift ;;
    --uninstall) DO_UNINSTALL=1; shift ;;
    -h|--help) show_help; exit 0 ;;
    *) printf "Unknown option: %s\n" "$1" >&2; show_help; exit 1 ;;
  esac
done

case "$EDITION" in ''|full|lite) ;; *) echo 'Expected --edition full or lite' >&2; exit 1 ;; esac
if [ "$DO_UNINSTALL" -eq 0 ]; then
  printf '%s\n' "$OPENMILI_REPO" | grep -Eq '^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$' || { echo 'Expected --repo owner/repository' >&2; exit 1; }
  printf '%s\n' "$PANEL_VERSION" | grep -Eq '^(latest|v?[0-9]+\.[0-9]+\.[0-9]+)$' || { echo 'Expected --version latest or vX.Y.Z' >&2; exit 1; }
  for source in "$MIRROR" "$RELEASE_OVERRIDE"; do
    case "$source" in ''|https://?*) ;; *) echo 'Download sources must use HTTPS.' >&2; exit 1 ;; esac
  done
  if printf '%s' "$OPENMILI_REPO$PANEL_VERSION$MIRROR$RELEASE_OVERRIDE" | LC_ALL=C grep -q '[[:space:][:cntrl:]]' ||
     [ "$(printf '%s' "$OPENMILI_REPO$PANEL_VERSION$MIRROR$RELEASE_OVERRIDE" | wc -l)" -ne 0 ]; then
    echo 'Invalid source or version.' >&2; exit 1
  fi
fi
if [ -z "$UI_LANG" ]; then
  DEF_LANG=zh-CN
  if [ -r "$CONFIG_DIR/cli.lang" ]; then
    DEF_LANG=$(normalize_lang "$(cat "$CONFIG_DIR/cli.lang")")
    DEF_LANG=${DEF_LANG:-zh-CN}
  fi
  if [ "$NON_INTERACTIVE" = 0 ] && [ "$MENU_ONLY" = 0 ] && [ "$DO_UNINSTALL" = 0 ] && [ -t 0 ] && [ ! -f "$DATA_DIR/openmili.db" ]; then
    printf '\n  %b◢◤%b  %bMili-UI%b   /   Language · 选择语言\n\n' "$C_ACCENT" "$C_RESET" "$C_BOLD" "$C_RESET"
    printf '  1  简体中文     2  繁體中文     3  English\n'
    printf '  4  日本語       5  한국어       6  Русский    7  Español\n\n'
    while :; do
      printf '  选择语言 / Language [1-7, Enter = %s]  ' "$DEF_LANG"
      IFS= read -r L_PICK || exit 1
      if [ -z "$L_PICK" ]; then UI_LANG=$DEF_LANG; break; fi
      UI_LANG="$(normalize_lang "$L_PICK")"
      [ -z "$UI_LANG" ] || break
    done
  else
    UI_LANG="$DEF_LANG"
  fi
fi
load_i18n "$UI_LANG"

if [ "$(id -u)" -ne 0 ]; then
  printf "%b[ERR]%b %s\n" "$C_RED" "$C_RESET" "$T_ROOT" >&2
  exit 1
fi

if [ "$MENU_ONLY" = 1 ]; then
  [ "$DO_UNINSTALL" = 0 ] || { echo 'Cannot combine --menu-only and --uninstall.' >&2; exit 1; }
  paths=/etc/openmili-vpn/mili.paths
  if [ ! -f "$paths" ] || [ ! -x "$(sed -n '1p' "$paths")" ] || [ ! -f "$(sed -n '2p' "$paths")" ]; then
    echo '未找到已安装的 Linux 面板，未修改任何文件。' >&2;exit 1
  fi
fi
if [ "$DO_UNINSTALL" -eq 1 ]; then
  if [ ! -x /usr/local/bin/mili ] || [ -L /usr/local/bin/mili ] || ! head -n 4 /usr/local/bin/mili | grep -Eq '^# (Mili-UI|OpenMili-VPN) management menu$'; then
    printf '%s\n' 'Install the current management menu before using mili uninstall.' >&2
    exit 1
  fi
  exec /usr/local/bin/mili uninstall
fi

[ "$(uname -s)" = Linux ] || { echo 'Linux is required.' >&2; exit 1; }
SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" 2>/dev/null && pwd || pwd)"
if [ "$MENU_ONLY" = 1 ]; then
  EDITION=full
elif [ -z "$EDITION" ] && [ "$USE_LOCAL" -eq 1 ] && [ -f "$SCRIPT_DIR/edition.txt" ]; then
  EDITION="$(cat "$SCRIPT_DIR/edition.txt")"
elif [ -z "$EDITION" ] && [ -x "$INSTALL_DIR/openmili-panel" ]; then
  EDITION="$("$INSTALL_DIR/openmili-panel" --edition 2>/dev/null || echo full)"
fi
EDITION="${EDITION:-full}"
# A Docker-only installation owns the mili alias, never the native menu file.
# Leave the Docker controller available under its dedicated command.
menu=/usr/local/bin/mili
if [ -L "$menu" ]; then
  if [ "$(readlink -f "$menu")" != /usr/local/bin/mili-docker ] || ! grep -qx '# Mili-UI Docker host menu' "$menu"; then
    echo '已有其他 mili 命令，未覆盖。' >&2; exit 1
  fi
  echo 'Docker 版保留 mili-docker，Linux 版使用 mili。'
elif [ -e "$menu" ] && { [ ! -f "$menu" ] || ! head -n 4 "$menu" | grep -Eq '^# (Mili-UI|OpenMili-VPN) management menu$'; }; then
  echo '已有其他 mili 命令，未覆盖。' >&2; exit 1
fi
case "$EDITION" in
  full) PANEL_PREFIX=openmili-panel ;;
  lite) PANEL_PREFIX=openmili-panel-lite ;;
  *) echo 'Unknown edition' >&2; exit 1 ;;
esac
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  i[3-6]86|x86) ARCH="386" ;;
  armv7l|armv7*) ARCH="armv7" ;;
  *) printf "%b[ERR]%b Unsupported architecture: %s\n" "$C_RED" "$C_RESET" "$ARCH_RAW" >&2; exit 1 ;;
esac
CORE_ARCH="$ARCH"
[ ! -f /etc/alpine-release ] || CORE_ARCH="$ARCH-musl"
if [ "$MENU_ONLY" = 0 ]; then
  profile=$EDITION
  case "$UI_LANG:$EDITION" in zh-CN:full) profile=完整版;; zh-CN:lite) profile=精简版;; esac
  printf '\n  %b◢◤%b  %b%s%b\n' "$C_ACCENT" "$C_RESET" "$C_BOLD" "$T_BANNER" "$C_RESET"
  printf '  %bMili-UI  ·  %s  ·  Linux/%s  ·  %s%b\n' "$C_CYAN" "$profile" "$ARCH" "$UI_LANG" "$C_RESET"
  printf '  %b────────────────────────────────────%b\n' "$C_ACCENT" "$C_RESET"
fi

# A stage advances only when its prerequisites have completed. No animation,
# terminal cursor movement or sleeps in piped output.
install_step() {
  case "$1" in
    1) bar='█░░░░';; 2) bar='██░░░';; 3) bar='███░░';;
    4) bar='████░';; 5) bar='█████';;
  esac
  printf '  %b%s%b  %s/5   %s\n' "$C_CYAN" "$bar" "$C_RESET" "$1" "$2"
}

if [ -n "$LISTEN_PORT" ]; then
  case "$LISTEN_PORT" in *[!0-9]*) echo 'Port must be 1–65535.' >&2; exit 1;; esac
  LISTEN_PORT=$(printf '%s' "$LISTEN_PORT" | sed 's/^0*//')
  if [ -z "$LISTEN_PORT" ] || [ "${#LISTEN_PORT}" -gt 5 ] || [ "$LISTEN_PORT" -gt 65535 ]; then echo 'Port must be 1–65535.' >&2;exit 1;fi
fi
if [ -n "$WEB_PATH" ]; then
  WEB_PATH="/${WEB_PATH#/}"
  case "${WEB_PATH#/}" in *[!a-zA-Z0-9_-]*|?|??|'') echo 'Enter a valid login path.' >&2;exit 1;; esac
fi
if [ -n "$RELEASE_OVERRIDE" ]; then
  RELEASE_BASE="${RELEASE_OVERRIDE%/}"
elif [ "$PANEL_VERSION" = "latest" ]; then
  RELEASE_BASE="${MIRROR}https://github.com/${OPENMILI_REPO}/releases/latest/download"
else
  RELEASE_BASE="${MIRROR}https://github.com/${OPENMILI_REPO}/releases/download/${PANEL_VERSION}"
fi

verified_release_asset() {
  local release_base="$1" staging="$2" asset="$3" expected
  if [ ! -f "$staging/checksums.txt" ]; then
    curl -fsSL "$release_base/checksums.txt" -o "$staging/checksums.txt" --connect-timeout 15 --retry 2 --max-time 60 || return 1
  fi
  expected="$(awk -v asset="$asset" '{ sub(/\r$/, "", $2) } ($2 == asset || $2 == ("*" asset)) && length($1) == 64 && $1 !~ /[^0-9a-fA-F]/ {
    hash = $1; matches++
  } END { if (matches != 1) exit 1; print hash }' "$staging/checksums.txt")" || return 1
  curl -fsSL "$release_base/$asset" -o "$staging/$asset" --connect-timeout 15 --retry 2 --max-time 300 || return 1
  (cd "$staging" && printf '%s  %s\n' "$expected" "$asset" | sha256sum -c - >/dev/null)
}

stage_menu() {
  menu_asset=mili.sh
  if [ "$USE_LOCAL" = 1 ] && [ ! -f "$SCRIPT_DIR/checksums.txt" ]; then
    cp "$SCRIPT_DIR/mili.sh" "$TMP_DL/mili.sh"
  else
    if [ "$USE_LOCAL" = 1 ]; then
      cp "$SCRIPT_DIR/checksums.txt" "$TMP_DL/checksums.txt"
    elif [ ! -f "$TMP_DL/checksums.txt" ]; then
      curl -fsSL "$RELEASE_BASE/checksums.txt" -o "$TMP_DL/checksums.txt" --retry 2 --max-time 60
    fi
    if ! grep -Eq '[[:space:]]\*?mili\.sh$' "$TMP_DL/checksums.txt"; then menu_asset=openmili.sh; fi
    if [ "$USE_LOCAL" = 1 ]; then
      cp "$SCRIPT_DIR/$menu_asset" "$TMP_DL/$menu_asset"
      expected=$(awk -v file="$menu_asset" '$2==file || $2==("*" file) {sum=$1;n++} END{if(n!=1 || length(sum)!=64 || sum ~ /[^0-9a-fA-F]/)exit 1;print sum}' "$TMP_DL/checksums.txt")
      (cd "$TMP_DL" && printf '%s  %s\n' "$expected" "$menu_asset" | sha256sum -c - >/dev/null)
    else
      verified_release_asset "$RELEASE_BASE" "$TMP_DL" "$menu_asset"
    fi
    [ "$menu_asset" = mili.sh ] || mv "$TMP_DL/$menu_asset" "$TMP_DL/mili.sh"
  fi
  sh -n "$TMP_DL/mili.sh"
  head -n 4 "$TMP_DL/mili.sh" | grep -Eq '^# (Mili-UI|OpenMili-VPN) management menu$' || { echo 'Invalid menu file.' >&2;exit 1; }
}

install_menu() {
  mkdir -p /usr/local/bin
  new_menu=$(mktemp /usr/local/bin/.mili.XXXXXX)
  if ! install -m 0755 "$TMP_DL/mili.sh" "$new_menu" || ! mv -f "$new_menu" "$menu"; then
    rm -f "$new_menu"; exit 1
  fi
  for alias_path in /usr/local/bin/openmili /usr/local/bin/om; do
    if [ ! -e "$alias_path" ] && [ ! -L "$alias_path" ]; then ln -s "$menu" "$alias_path"; fi
  done
}

if [ "$MENU_ONLY" = 1 ]; then
  TMP_DL=$(mktemp -d)
  trap 'rm -rf "$TMP_DL"' EXIT
  stage_menu
  install_menu
  echo '终端菜单已修复。输入 mili 打开菜单。'
  exit 0
fi

mkdir -p "$INSTALL_DIR" "$DATA_DIR" "$CONFIG_DIR"
INSTALL_DIR="$(cd "$INSTALL_DIR" && pwd -P)"
DATA_DIR="$(cd "$DATA_DIR" && pwd -P)"
CONFIG_DIR="$(cd "$CONFIG_DIR" && pwd -P)"
printf '%s\n' "$UI_LANG" > "${CONFIG_DIR}/cli.lang"

install_step 1 "$T_DEPS"
need_deps=0
for required in curl tar gzip ip sha256sum install; do
  command -v "$required" >/dev/null 2>&1 || need_deps=1
done
if [ "$need_deps" -eq 1 ]; then
  if command -v apt-get >/dev/null 2>&1; then
    DEBIAN_FRONTEND=noninteractive apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends curl tar gzip ca-certificates iproute2 coreutils
  elif command -v apk >/dev/null 2>&1; then
    apk add --no-cache curl tar gzip ca-certificates iproute2 coreutils
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y -q curl tar gzip ca-certificates iproute coreutils
  elif command -v yum >/dev/null 2>&1; then
    yum install -y -q curl tar gzip ca-certificates iproute coreutils
  elif command -v pacman >/dev/null 2>&1; then
    pacman -S --noconfirm --needed curl tar gzip ca-certificates iproute2 coreutils
  elif command -v zypper >/dev/null 2>&1; then
    zypper --non-interactive install curl tar gzip ca-certificates iproute2 coreutils
  fi
fi

for required in curl tar gzip ip sha256sum install awk sed grep mktemp; do
  command -v "$required" >/dev/null 2>&1 || { echo "Missing required command: $required" >&2; exit 1; }
done

verified_singbox() {
  local version="$1" arch="$2" staging="$3" mirror="$4" expected="$5" asset folder actual
  printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || return 1
  case "$expected" in *[!0-9a-fA-F]*) return 1 ;; esac
  [ "${#expected}" -eq 64 ] || return 1
  folder="sing-box-$version-linux-$arch"
  asset="$folder.tar.gz"
  curl -fsSL --connect-timeout 12 --max-time 300 --retry 2 "${mirror}https://github.com/SagerNet/sing-box/releases/download/v$version/$asset" -o "$staging/$asset" || return 1
  (cd "$staging" && printf '%s  %s\n' "$expected" "$asset" | sha256sum -c - >/dev/null) || return 1
  tar -xzf "$staging/$asset" -C "$staging" "$folder/sing-box" || return 1
  rm -f "$staging/$asset"
  [ -f "$staging/$folder/sing-box" ] && [ ! -L "$staging/$folder/sing-box" ] || return 1
  chmod 0755 "$staging/$folder/sing-box" || return 1
  actual="$("$staging/$folder/sing-box" version 2>/dev/null | awk 'NR==1 {print $3}')"
  [ "${actual#v}" = "$version" ]
}

# Stage on the installation filesystem: /tmp may be tmpfs or mounted noexec.
TMP_DL="$(mktemp -d "$INSTALL_DIR/.mili-install.XXXXXX")"
trap 'rm -rf "$TMP_DL"' EXIT

install_step 2 "$T_DL_PANEL"
PANEL_ASSET="$PANEL_PREFIX-linux-$ARCH"
if [ "$USE_LOCAL" -eq 1 ]; then
  LOCAL_BIN="$SCRIPT_DIR/../bin/$PANEL_ASSET"
  if [ -f "$SCRIPT_DIR/checksums.txt" ]; then
    LOCAL_BIN="$SCRIPT_DIR/$PANEL_ASSET"
    LOCAL_BUNDLE=1
  else
    LOCAL_BUNDLE=0
  fi
  if [ ! -f "$LOCAL_BIN" ]; then printf 'Local panel binary is missing.\n' >&2; exit 1; fi
  if [ "$LOCAL_BUNDLE" -eq 1 ]; then
    expected=$(awk -v file="$PANEL_ASSET" '$2==file || $2==("*" file) {sum=$1;n++} END{if(n!=1 || length(sum)!=64 || sum ~ /[^0-9a-fA-F]/)exit 1;print sum}' "$SCRIPT_DIR/checksums.txt")
    (cd "$SCRIPT_DIR" && printf '%s  %s\n' "$expected" "$PANEL_ASSET" | sha256sum -c - >/dev/null)
  fi
  cp "$LOCAL_BIN" "$TMP_DL/openmili-panel"
else
  verified_release_asset "$RELEASE_BASE" "$TMP_DL" "$PANEL_ASSET"
  mv "$TMP_DL/$PANEL_ASSET" "$TMP_DL/openmili-panel"
fi
chmod 0755 "$TMP_DL/openmili-panel"
[ "$("$TMP_DL/openmili-panel" --edition)" = "$EDITION" ] || { echo 'Panel edition mismatch' >&2; exit 1; }
if [ "$PANEL_VERSION" != latest ]; then
  actual="$("$TMP_DL/openmili-panel" --version | awk 'NR==1 {print $2}')"
  [ "${actual#v}" = "${PANEL_VERSION#v}" ] || { echo 'Panel version mismatch' >&2; exit 1; }
fi

install_step 3 "$T_DL_SB"
SB_LOCAL=""
CORE_BIN="$INSTALL_DIR/sing-box"
if [ ! -x "$CORE_BIN" ]; then
  if existing_core="$(command -v sing-box 2>/dev/null)"; then
    CORE_BIN="$existing_core"
  else
    # Use the verified panel as a JSON parser. No jq or Python dependency.
    resolved="$("$TMP_DL/openmili-panel" --resolve-singbox "$SINGBOX_VERSION")" || exit 1
    SINGBOX_VERSION="${resolved%% *}"
    SB_DIGEST="${resolved#* }"
    printf '              sing-box v%s\n' "$SINGBOX_VERSION"
    verified_singbox "$SINGBOX_VERSION" "$CORE_ARCH" "$TMP_DL" "$MIRROR" "$SB_DIGEST" || { printf '%s\n' 'sing-box download, checksum or version check failed.' >&2; exit 1; }
    SB_LOCAL="$TMP_DL/sing-box-$SINGBOX_VERSION-linux-$CORE_ARCH/sing-box"
  fi
fi

install_step 4 "$T_DL_CLI"
stage_menu
install_text() {
  case "$UI_LANG" in zh-*) printf '%s' "$1" ;; *) printf '%s' "$2" ;; esac
}

CONFIG_FILE="${CONFIG_DIR}/config.yaml"
if [ -f "$CONFIG_FILE" ]; then
  existing_data="$(sed -n 's/^[[:space:]]*data_dir:[[:space:]]*"\{0,1\}\([^"#]*\)"\{0,1\}[[:space:]]*$/\1/p' "$CONFIG_FILE" | head -n 1)"
  [ -z "$existing_data" ] || DATA_DIR=$existing_data
fi
INIT_CREDS=''
if [ ! -f "$DATA_DIR/openmili.db" ]; then
  # The wizard collects all answers before creating the database. Its prompts
  # go directly to the terminal, and only this shell captures the password.
  set -- --init-panel --data-dir "$DATA_DIR" --setup-lang "$UI_LANG" --setup-host "$PANEL_HOST" --setup-port "$LISTEN_PORT" --setup-path "$WEB_PATH"
  if [ "$NON_INTERACTIVE" = 1 ]; then set -- "$@" --setup-auto;fi
  if [ -f "$CONFIG_FILE" ]; then
    set -- "$@" --config "$CONFIG_FILE"
  else
    (umask 077; printf 'data_dir: "%s"\nsingbox_bin: "%s"\nclash_api_port: 9090\n' "$DATA_DIR" "$CORE_BIN" > "$TMP_DL/setup.yaml")
    set -- "$@" --config "$TMP_DL/setup.yaml"
  fi
  INIT_CREDS=$("$TMP_DL/openmili-panel" "$@")
  LISTEN_PORT=$(printf '%s\n' "$INIT_CREDS" | sed -n 's/^LISTEN_PORT=//p')
  [ -n "$LISTEN_PORT" ] || { echo 'Missing panel port.' >&2;exit 1; }
  if [ ! -f "$CONFIG_FILE" ]; then
    printf 'listen: ":%s"\n' "$LISTEN_PORT" >> "$TMP_DL/setup.yaml"
    install -m 0600 "$TMP_DL/setup.yaml" "$CONFIG_FILE"
  fi
elif [ ! -f "$CONFIG_FILE" ]; then
  # A preserved database owns its login path and port.
  (umask 077; printf 'data_dir: "%s"\nsingbox_bin: "%s"\nclash_api_port: 9090\n' "$DATA_DIR" "$CORE_BIN" > "$CONFIG_FILE")
fi

if [ -n "$SB_LOCAL" ]; then
  mv -f "$SB_LOCAL" "$CORE_BIN"
  install -m 0600 /dev/null "$INSTALL_DIR/.mili-bundled-core"
fi
# Staging and destination are on the same filesystem. Rename without copying the binaries again.
mv -f "$TMP_DL/openmili-panel" "$INSTALL_DIR/openmili-panel"
install_menu

mkdir -p /etc/openmili-vpn
UPDATE_BASE="${RELEASE_OVERRIDE%/}"
[ -n "$UPDATE_BASE" ] || UPDATE_BASE="${MIRROR}https://github.com/${OPENMILI_REPO}/releases/latest/download"
printf '%s\n%s\n%s\n%s\n' "$INSTALL_DIR/openmili-panel" "$CONFIG_FILE" "$UPDATE_BASE" "$MIRROR" > "$TMP_DL/mili.paths"
install -m 0600 "$TMP_DL/mili.paths" /etc/openmili-vpn/mili.paths

panel() { "$INSTALL_DIR/openmili-panel" --config "$CONFIG_FILE" "$@"; }
menu() { OPENMILI_BIN="$INSTALL_DIR/openmili-panel" OPENMILI_CONFIG="$CONFIG_FILE" OPENMILI_LANG="$UI_LANG" /usr/local/bin/mili "$@"; }

if [ -z "$INIT_CREDS" ]; then
  if [ "$PORT_EXPLICIT" = 1 ]; then
    current=$(panel --show-info | sed -n 's/^LISTEN_PORT=//p')
    if [ "$current" != "$LISTEN_PORT" ]; then panel --check-port "$LISTEN_PORT";fi
    panel --set-port "$LISTEN_PORT" >/dev/null
    sed -i "s|^[[:space:]]*listen:.*|listen: \":${LISTEN_PORT}\"|" "$CONFIG_FILE"
  fi
  if [ "$PATH_EXPLICIT" = 1 ]; then panel --set-path "$WEB_PATH" >/dev/null;fi
fi
INFO_OUT="$(panel --show-info)"
read_meta() { printf '%s\n' "$INFO_OUT" | sed -n "s/^$1=//p" | head -n 1; }
LISTEN_PORT="$(read_meta LISTEN_PORT)"
WEB_PATH="$(read_meta WEB_PATH)"
TLS_DOMAIN="$(read_meta TLS_DOMAIN)"
TLS_PORT="$(read_meta TLS_PORT)"
menu open-panel-port "$LISTEN_PORT"
[ -z "$TLS_DOMAIN" ] || menu open-panel-port "$TLS_PORT"

install_step 5 "$T_SVC_START"
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  cat > /etc/systemd/system/openmili-panel.service <<EOF
[Unit]
Description=Mili-sing-box-ui (Mili-UI)
After=network-online.target nss-lookup.target
Wants=network-online.target

[Service]
Type=simple
User=root
WorkingDirectory=${INSTALL_DIR}
ExecStart="${INSTALL_DIR}/openmili-panel" --config "${CONFIG_FILE}"
Restart=on-failure
RestartSec=3s
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF
  panel --register-install systemd
  systemctl daemon-reload
  systemctl enable --quiet openmili-panel
  systemctl restart openmili-panel
elif command -v rc-service >/dev/null 2>&1 && [ -d /etc/init.d ]; then
  cat > /etc/init.d/openmili-panel <<EOF
#!/sbin/openrc-run
name="openmili-panel"
command="${INSTALL_DIR}/openmili-panel"
command_args="--config ${CONFIG_FILE}"
command_background=true
pidfile="/run/openmili-panel.pid"
output_log="/var/log/openmili-panel.log"
error_log="/var/log/openmili-panel.log"
depend() { need net; }
EOF
  chmod 0755 /etc/init.d/openmili-panel
  panel --register-install openrc
  rc-update add openmili-panel default >/dev/null 2>&1
  rc-service openmili-panel restart >/dev/null 2>&1 || rc-service openmili-panel start
else
  panel --register-install standalone
  if [ -n "$INIT_CREDS" ]; then menu start >/dev/null; else menu restart >/dev/null; fi
fi

ready=0
for attempt in $(seq 1 20); do
  health="$(curl -q -fsS --noproxy '*' --max-time 2 "http://127.0.0.1:$LISTEN_PORT/api/v1/health" 2>/dev/null || true)"
  if printf '%s' "$health" | grep -Fq "\"edition\":\"$EDITION\""; then
    ready=1
    if printf '%s' "$health" | grep -Fq '"core":"applied"'; then ready=2; break; fi
  fi
  sleep 1
done
if [ "$ready" = 0 ]; then
  printf '%s\n' "$(install_text '面板尚未响应，运行 mili status 查看日志，运行 mili passwd 设置登录凭据' 'Panel did not respond. Use mili status for logs and mili passwd to set the login credentials')" >&2
  exit 1
fi
if [ -n "$TLS_DOMAIN" ] && ! curl -q -fkSs --noproxy '*' --max-time 3 "https://127.0.0.1:$TLS_PORT/api/v1/health" >/dev/null 2>&1; then
  printf '%s\n' "$(install_text 'HTTPS 监听尚未就绪，当前可从下方 HTTP 地址访问' 'The HTTPS listener is unavailable. Use the HTTP address below')" >&2
  TLS_DOMAIN=""
fi

scheme=http
[ -z "$TLS_DOMAIN" ] || scheme=https
if [ "$ready" = 2 ]; then
  printf '\n  %b✓ %s%b\n' "$C_GREEN" "$T_DONE" "$C_RESET"
fi
printf '%s\n' "$INIT_CREDS" | menu setup-result mili "$scheme"
INIT_CREDS=''
if [ "$ready" != 2 ]; then
  printf '%s\n' "$(install_text '面板已启动，但 sing-box 未就绪。请运行 mili status 检查端口和配置。' 'Panel started but sing-box is not ready. Check ports and configuration with mili status.')" >&2
  exit 1
fi

#!/bin/sh
# Keep the whole launcher in one compound command. A truncated stream must not
# start an install. The release installer needs a real file for sudo and Docker.
(
  set -eu
  fail() { printf 'Mili-UI · %s\n' "$*" >&2; exit 1; }
  usage() {
    printf '%s\n' 'Mili-UI · 米粒 sing-box 面板' \
      '  install.sh                 Linux 完整版（已安装时沿用原版本类型）' \
      '  install.sh --lite          Linux 精简版（256M）' \
      '  install.sh --docker        Docker 完整版' \
      '  install.sh --menu-only     只修复 Linux 菜单' \
      '  install.sh --docker --menu-only   只修复 Docker 宿主机菜单'
  }
  mode='' repair=''
  for option in "$@"; do
    case "$option" in
      --full|--lite|--docker)
        [ -z "$mode" ] || fail '请只选择一种安装方式。'
        mode=$option ;;
      --menu-only) repair=--menu-only ;;
      -h|--help) usage; exit 0 ;;
      *) usage >&2; fail "不支持的选项 $option" ;;
    esac
  done
  [ "$(uname -s)" = Linux ] || fail '请在 Linux 服务器上运行。'
  for tool in curl mktemp sha256sum awk grep; do
    command -v "$tool" >/dev/null || fail "缺少 $tool，请安装后重试。"
  done
  asset=install.sh
  if [ "$mode" = --docker ]; then asset=install-docker.sh; fi
  releases=https://github.com/OpenMili/Mili-UI/releases
  temp=$(mktemp -d)
  trap 'rm -rf "$temp"' EXIT
  trap 'exit 130' HUP INT TERM
  fetch() {
    curl -q -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 \
      --max-time 60 --retry 2 "$releases/$1" -o "$temp/$2" || fail "下载 $2 失败，请检查网络后重试。"
  }

  # Resolve latest once, so the script and its checksum come from the same tag.
  fetch latest/download/version.txt version.txt
  tag=$(cat "$temp/version.txt")
  case "$tag" in *[!v0-9.]*) fail '发行版本号无效。';; esac
  printf '%s\n' "$tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' || fail '发行版本号无效。'
  printf 'Mili-UI %s · 正在校验安装脚本…\n' "$tag"
  fetch "download/$tag/checksums.txt" checksums.txt
  digest=$(awk -v file="$asset" '$2==file || $2==("*" file) { hash=$1; n++ }
    END { if (n!=1 || length(hash)!=64 || hash ~ /[^0-9a-fA-F]/) exit 1; print hash }' \
    "$temp/checksums.txt") || fail '安装脚本校验信息无效。'
  fetch "download/$tag/$asset" "$asset"
  (cd "$temp" && printf '%s  %s\n' "$digest" "$asset" | sha256sum -c - >/dev/null) || fail '安装脚本校验失败，已停止。'
  sh -n "$temp/$asset" || fail '安装脚本不完整，已停止。'

  set --
  if [ "$mode" != --docker ]; then
    set -- --lang zh-CN --version "$tag"
    if [ -n "$mode" ]; then set -- "$@" "$mode"; fi
  fi
  if [ -n "$repair" ]; then set -- "$@" --menu-only; fi
  sh "$temp/$asset" "$@"
)

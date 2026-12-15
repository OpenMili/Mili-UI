#!/usr/bin/env bash
set -euo pipefail

fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT
mkdir -p "$fixture/source" "$fixture/staged"
cd "$(dirname -- "${BASH_SOURCE[0]}")"
printf 'release fixture\n' > "$fixture/source/openmili.sh"
(cd "$fixture/source" && sha256sum openmili.sh >checksums.txt)

# Verify the exact unit emitted by the installer, including systemd path parsing.
if command -v systemd-analyze >/dev/null 2>&1; then
  cp /bin/true "$fixture/openmili-panel"
  sed -n '/^\[Unit\]$/,/^WantedBy=multi-user.target$/p' install.sh |
    sed -e 's!${INSTALL_DIR}!'"$fixture"'!g' -e 's!${CONFIG_FILE}!/etc/openmili-vpn/config.yaml!g' > "$fixture/openmili-panel.service"
  systemd-analyze verify "$fixture/openmili-panel.service"
fi

# Exercise the installed functions without root or network access.
curl() {
  local name="${2##*/}"
  cp -- "$fixture/source/$name" "$4"
}
for script in install.sh mili.sh; do
  source <(sed -n '/^verified_release_asset() {$/,/^}$/p' "$script")
  verified_release_asset 'https://release.example.test' "$fixture/staged" openmili.sh
  cp "$fixture/source/openmili.sh" "$fixture/reference"
  printf corrupt > "$fixture/source/openmili.sh"
  if verified_release_asset 'https://release.example.test' "$fixture/staged" openmili.sh >/dev/null 2>&1; then
    printf 'Integrity check accepted corrupt content in %s\n' "$script" >&2
    exit 1
  fi
  mv "$fixture/reference" "$fixture/source/openmili.sh"
  rm -f "$fixture/staged/checksums.txt"
  mv "$fixture/source/checksums.txt" "$fixture/manifest"
  if verified_release_asset 'https://release.example.test' "$fixture/staged" openmili.sh >/dev/null 2>&1; then
    printf 'Integrity check accepted a missing manifest in %s\n' "$script" >&2
    exit 1
  fi
  mv "$fixture/manifest" "$fixture/source/checksums.txt"
done

# A managed chain must win even with a second firewall frontend installed.
(
  source <(sed -n '/^uses_1panel_firewall() {$/,/^}$/p; /^open_panel_port() {$/,/^}$/p' mili.sh)
  unset MILI_1PANEL
  iptables(){ [ "$*" = '-S INPUT' ] && printf '%s\n' '-A INPUT -j 1PANEL_BASIC_BEFORE'; }
  ufw(){ touch "$fixture/unexpected-ufw"; }
  uses_1panel_firewall
  open_panel_port 17800
  [ ! -e "$fixture/unexpected-ufw" ]
  iptables(){ printf '%s\n' '-A INPUT -j OTHER'; }
  if uses_1panel_firewall; then exit 1; fi
)

# Service launchers can return before the HTTP listener is ready. Never signal
# success to a caller until readiness has been confirmed.
(
  source <(sed -n '/^svc_start() {$/,/^}$/p; /^svc_stop() {$/,/^}$/p; /^svc_restart() {$/,/^}$/p' mili.sh)
  SERVICE_NAME=test T_M1=start T_M2=stop T_M3=restart T_FAIL=failed
  require_root(){ :; }
  detect_init(){ echo "$init"; }
  systemctl(){ [ "$1" != stop ]; }
  rc-service(){ [ "$2" != stop ]; }
  msg_ok(){ :; }
  msg_err(){ :; }
  wait_for_panel(){ [ "$ready" = 1 ]; }
  for init in openrc systemd; do
    ready=0
    if svc_restart || svc_start || svc_stop; then echo "Premature success on $init"; exit 1; fi
    ready=1
    svc_start
    svc_restart
  done
)

# Execute only the release functions in a disposable installation. All system
# service calls and downloads are replaced with local fixtures.
(
  set -u
  SINGBOX_VERSION=latest
  META_PORT=8080
  saved_mirror=''
  CONFIG_FILE=''
  DATA_DIR="$fixture/data"
  PANEL_BIN="$fixture/installed/openmili-panel"
  SINGBOX_BIN="$fixture/installed/sing-box"
  mkdir -p "$fixture/installed" "$DATA_DIR"
  source <(sed -n '/^verified_release_asset() {$/,/^}$/p; /^verified_singbox() {$/,/^}$/p; /^release_field()/,/^action_uninstall()/p' mili.sh | sed '/^action_uninstall()/d;s@^  menu_path=/usr/local/bin/mili$@  menu_path="$fixture/installed/mili"@')
  detect_arch(){ echo amd64; }
  detect_init(){ echo standalone; }
  require_root(){ return 0; }
  mili_text(){ printf '%s' "$2"; }
  msg_ok(){ :; }
  msg_warn(){ :; }
  msg_err(){ :; }
  svc_restart(){ echo restarted >> "$fixture/restarts"; }
  wait_for_panel(){ [ "$FAIL_RESTART" = 0 ]; }
  T_CANCEL=cancel
  saved_target=keep
  panel_cli(){
    case "$1" in
      --check-updates) cat "$fixture/state" ;;
      --core-update-target) printf '%s\n' "$saved_target" ;;
      --list-singbox) printf 'v1.15.0\nv1.14.1\nv1.12.0\n' ;;
      --resolve-singbox) case "$2" in
        v1.14.1|1.14.1|1.10.0) printf '%s %s\n' "${2#v}" "$alt_sha" ;;
        9.9.9) printf '1.15.0 %s\n' "$sha" ;; # wrong version must never be substituted
        *) return 1 ;;
      esac ;;
      --compare-release) case "$2" in
        1.12.0,1.14.1) echo available ;;
        1.12.0,1.10.0) echo ahead ;;
        *) echo unknown ;;
      esac ;;
      *) return 1 ;;
    esac
  }
  curl(){
    local asset_name output
    case "$*" in *api/v1/health*) echo '{"core":"applied"}';return 0 ;; esac
    while [ "$#" -gt 0 ]; do
      case "$1" in https://*) asset_name="${1##*/}" ;; -o) shift;output="$1" ;; esac
      shift
    done
    cp "$fixture/source/$asset_name" "$output"
  }
  cat > "$fixture/old-panel" <<'CLI'
#!/bin/sh
case "$*" in *--edition*) echo full ;; *--check-core*) [ "${FAIL_CONFIG:-0}" = 0 ] && echo 'OK SINGBOX_CHECK' ;; *) echo 'openmili-panel v1.9.0' ;; esac
CLI
  sed 's/v1.9.0/v1.10.0/' "$fixture/old-panel" > "$fixture/source/openmili-panel-linux-amd64"
  chmod 0755 "$fixture/old-panel"
  cp "$fixture/old-panel" "$PANEL_BIN"
  printf '#!/bin/sh\nexit 0\n' > "$fixture/source/openmili.sh"
  printf '#!/bin/sh\nexit 1\n' > "$fixture/installed/mili"
  echo old-core > "$SINGBOX_BIN"
  touch "$fixture/installed/.mili-bundled-core"
  folder=sing-box-1.15.0-linux-amd64
  mkdir -p "$fixture/source/$folder"
  printf '#!/bin/sh\necho "sing-box version 1.15.0"\n' > "$fixture/source/$folder/sing-box"
  (cd "$fixture/source" && tar -czf "$folder.tar.gz" "$folder" && sha256sum openmili-panel-linux-amd64 openmili.sh > checksums.txt)
  sha="$(sha256sum "$fixture/source/$folder.tar.gz" | cut -d' ' -f1)"
  cat > "$fixture/state" <<EOF
PANEL_CURRENT=v1.9.0
PANEL_LATEST=v1.10.0
PANEL_STATE=available
PANEL_BASE=https://release.example.test
CORE_CURRENT=1.12.0
CORE_LATEST=v1.15.0
CORE_STATE=available
CORE_SHA256=$sha
EOF
  export FAIL_CONFIG=1
  FAIL_RESTART=0
  if action_update all </dev/null; then exit 1; fi
  cmp "$fixture/old-panel" "$PANEL_BIN"
  grep -qx old-core "$SINGBOX_BIN"
  [ ! -f "$fixture/restarts" ]
  FAIL_CONFIG=0 FAIL_RESTART=1
  if action_update all </dev/null; then exit 1; fi
  cmp "$fixture/old-panel" "$PANEL_BIN"
  grep -qx old-core "$SINGBOX_BIN"
  grep -qx 'exit 1' "$fixture/installed/mili"
  FAIL_RESTART=0
  action_update panel </dev/null
  cmp "$fixture/source/openmili-panel-linux-amd64" "$PANEL_BIN"
  grep -qx old-core "$SINGBOX_BIN"
  # A bad primary menu must never be silently replaced by a valid legacy asset.
  printf '#!/bin/sh\n# primary menu\nexit 0\n' > "$fixture/primary-menu"
  cp "$fixture/primary-menu" "$fixture/source/mili.sh"
  (cd "$fixture/source" && sha256sum mili.sh >>checksums.txt)
  echo corrupted >> "$fixture/source/mili.sh"
  if action_update panel </dev/null; then exit 1; fi
  cp "$fixture/primary-menu" "$fixture/source/mili.sh"
  # A Lite update must not accept a full binary, even if its hash matches.
  echo PANEL_EDITION=lite >> "$fixture/state"
  cp "$fixture/source/openmili-panel-linux-amd64" "$fixture/source/openmili-panel-lite-linux-amd64"
  (cd "$fixture/source" && sha256sum openmili-panel-lite-linux-amd64 >>checksums.txt)
  if action_update panel </dev/null; then exit 1; fi
  cmp "$fixture/source/openmili-panel-linux-amd64" "$PANEL_BIN"
  sed -i 's/echo full/echo lite/' "$fixture/source/openmili-panel-lite-linux-amd64"
  (cd "$fixture/source" && sed -i '/openmili-panel-lite-/d' checksums.txt && sha256sum openmili-panel-lite-linux-amd64 >>checksums.txt)
  action_update panel </dev/null
  cmp "$fixture/source/openmili-panel-lite-linux-amd64" "$PANEL_BIN"
  cmp "$fixture/primary-menu" "$fixture/installed/mili"
  sed -i 's/PANEL_STATE=available/PANEL_STATE=error/' "$fixture/state"
  action_update core </dev/null
  cmp "$fixture/source/$folder/sing-box" "$SINGBOX_BIN"
  sed -i 's/PANEL_STATE=error/PANEL_STATE=current/;s/CORE_STATE=available/CORE_STATE=ahead/' "$fixture/state"
  before="$(wc -l < "$fixture/restarts")"
  action_update all </dev/null
  [ "$before" = "$(wc -l < "$fixture/restarts")" ]
  sed -i 's/CORE_STATE=ahead/CORE_STATE=available/' "$fixture/state"
  # The saved version, the interactive choice and one-off CLI arguments are independent.
  [ "$(printf '\n' | choose_core_version keep 1.12.0 2>/dev/null)" = keep ]
  [ "$(printf '9\n2\n' | choose_core_version latest 1.12.0 2>/dev/null)" = v1.14.1 ]
  [ "$(printf '1.13.0\n' | choose_core_version latest 1.12.0 2>/dev/null)" = 1.13.0 ]
  [ "$(printf 'K\n' | choose_core_version latest 1.12.0 2>/dev/null)" = keep ]
  [ "$(printf 'L\n' | choose_core_version keep 1.12.0 2>/dev/null)" = latest ]
  [ "$(printf '0\n' | choose_core_version keep 1.12.0 2>/dev/null)" = cancel ]
  if choose_core_version latest 1.12.0 </dev/null 2>/dev/null; then exit 1; fi
  folder=sing-box-1.14.1-linux-amd64
  mkdir -p "$fixture/source/$folder"
  printf '#!/bin/sh\necho "sing-box version 1.14.1"\n' > "$fixture/source/$folder/sing-box"
  (cd "$fixture/source" && tar -czf "$folder.tar.gz" "$folder")
  alt_sha="$(sha256sum "$fixture/source/$folder.tar.gz" | cut -d' ' -f1)"
  SINGBOX_VERSION=''
  action_update core </dev/null
  action_update core v1.12.0 </dev/null
  if action_update panel 1.14.1 </dev/null; then exit 1;fi
  for invalid in 1.10.0 9.9.9 '1.2.3-rc.1' 'missing' '1.0.0;echo' ''; do
    if action_update core "$invalid" </dev/null; then exit 1;fi
  done
  [ "$before" = "$(wc -l < "$fixture/restarts")" ]
  saved_target=1.14.1
  action_update core </dev/null
  grep -q 'version 1.14.1' "$SINGBOX_BIN"
  action_update core latest </dev/null
  grep -q 'version 1.15.0' "$SINGBOX_BIN"
  action_update core v1.14.1 </dev/null
  grep -q 'version 1.14.1' "$SINGBOX_BIN"
  before="$(wc -l < "$fixture/restarts")"
  rm -f "$fixture/installed/.mili-bundled-core"
  if action_update core </dev/null; then exit 1; fi
  [ "$before" = "$(wc -l < "$fixture/restarts")" ]
  echo 'Version checks, independent upgrades, preflight, rollback, target selection, downgrade guard and external core protection passed.'
)

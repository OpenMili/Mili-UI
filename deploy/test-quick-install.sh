#!/bin/sh
# No network, system changes or sudo. Exercise process substitution with a real
# Bash parser and require the downstream installer to have a regular script file.
set -eu
cd "$(dirname "$0")/.."
sh -n install.sh
bash -n install.sh
entry='bash <(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh)'
for flags in '' ' --lite' ' --docker' ' --menu-only' ' --docker --menu-only'; do
  grep -Fxq "$entry$flags" README.md
done
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export fixture=$work/fixture TMPDIR=$work/temp PATH="$work:$PATH"
mkdir "$fixture" "$TMPDIR"
printf 'v1.2.3\n' >"$fixture/version.txt"
cat >"$fixture/install.sh" <<'INSTALLER'
#!/bin/sh
set -eu
[ -f "$0" ]
IFS= read -r input
printf '%s|%s|%s\n' "${0##*/}" "$*" "$input" >"$fixture/result"
exit "${test_status:-0}"
INSTALLER
cp "$fixture/install.sh" "$fixture/install-docker.sh"
(cd "$fixture" && sha256sum install.sh install-docker.sh >checksums.txt)
cat >"$work/curl" <<'CURL'
#!/bin/sh
set -eu
while [ "$#" -gt 0 ]; do
  case "$1" in
    https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh) cat install.sh;exit ;;
    https://github.com/OpenMili/Mili-UI/releases/latest/download/version.txt) asset=version.txt ;;
    https://github.com/OpenMili/Mili-UI/releases/download/v1.2.3/*) asset=${1##*/} ;;
    -o) shift; output=$1 ;;
  esac
  shift
done
cp "$fixture/$asset" "$output"
if [ "${fail_asset:-}" = "$asset" ]; then exit 18; fi
CURL
chmod +x "$work/curl"
run_launcher() {
  printf 'terminal input\n' | bash -c "$entry"' "$@"' bash "$@"
}
check_args() {
  want=$1; shift
  run_launcher "$@" >/dev/null
  grep -Fxq "$want|terminal input" "$fixture/result"
  rm "$fixture/result"
  [ -z "$(ls -A "$TMPDIR")" ]
}
check_args 'install.sh|--lang zh-CN --version v1.2.3'
check_args 'install.sh|--lang zh-CN --version v1.2.3 --lite' --lite
check_args 'install-docker.sh|' --docker
check_args 'install.sh|--lang zh-CN --version v1.2.3 --menu-only' --menu-only
check_args 'install-docker.sh|--menu-only' --docker --menu-only
printf 'terminal input\n' | sh -c "$(cat install.sh)" sh --lite >/dev/null
grep -Fq ' --lite|terminal input' "$fixture/result"
rm "$fixture/result"
if test_status=17 run_launcher >/dev/null 2>&1; then exit 1;else [ "$?" = 17 ];fi
rm "$fixture/result"
reject() {
  if run_launcher "$@" >/dev/null 2>&1; then echo 'Unexpected installer success' >&2; exit 1;fi
  [ ! -e "$fixture/result" ]
  [ -z "$(ls -A "$TMPDIR")" ]
}
reject --unknown
reject --lite --docker
fail_asset=install.sh reject
if bash -c 'bash <(head -n -1 install.sh)' >/dev/null 2>&1; then exit 1;fi
[ ! -e "$fixture/result" ]
printf 'corrupt\n' >>"$fixture/install.sh"
reject
cat "$fixture/checksums.txt" >"$work/extra"
cat "$work/extra" >>"$fixture/checksums.txt"
reject --docker
mv "$work/extra" "$fixture/checksums.txt"
printf 'v1.2.3\nother\n' >"$fixture/version.txt"
reject --docker
echo 'Bash and sh entry points, interactive input, error handling and cleanup OK'

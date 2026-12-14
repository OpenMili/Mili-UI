#!/bin/sh
# Run ONLY inside a disposable Linux container. CI uses --network none and a verified local core.
set -eu
[ -e /.dockerenv ] && [ "${MILI_SMOKE:-}" = 1 ] || exit 2
umask 077
edition=${1:?full or lite}
case "$edition" in full) tag=mili ;; lite) tag=mili-lite ;; *) exit 2;; esac
cd /tmp
tar -xzf "/release/$tag-linux-amd64.tar.gz"
cd "$tag-linux-amd64"
sha256sum -c checksums.txt >/dev/null
sh ./install.sh --local -y --lang en-US >/tmp/setup.log 2>&1 || { echo 'install failed'; grep -vEi 'password|om_' /tmp/setup.log; exit 1; }
pass=$(awk '/^  Password / {print $NF}' /tmp/setup.log)
[ -n "$pass" ]
url=http://127.0.0.1:8080/api/v1
api() { curl --max-time 20 -fsS -b /tmp/session -H 'Content-Type: application/json' "$@"; }
check() {
  api "$url/health" | grep -Fq "\"edition\":\"$edition\""
  api "$url/bootstrap" | grep -q '"coreRunning":true'
}
printf '{"username":"admin","password":"%s"}' "$pass" | api -c /tmp/session -d @- "$url/auth/login" >/dev/null
check
mili info | grep "· $edition" >/dev/null
# A fresh, disposable node and an HTTP server on the container loopback only.
api -d '{"remark":"smoke-local","protocol":"socks5","ipStack":"v4","listen":"127.0.0.1","port":28081,"credentials":{"authEnabled":true,"username":"local","password":"local-only-check"},"outboundTag":"direct"}' "$url/nodes" >/dev/null
flow() {
  api --noproxy '' --proxy socks5h://127.0.0.1:28081 --proxy-user local:local-only-check "$url/health" | grep -q '"core":"applied"'
}
flow
mili restart >/dev/null
check
flow
if [ "$edition" = lite ]; then
  [ "$(cat /sys/fs/cgroup/memory.max)" = 268435456 ]
  [ "$(cat /sys/fs/cgroup/memory.swap.max)" = 0 ]
  grep -qx 'oom_kill 0' /sys/fs/cgroup/memory.events
fi
awk '$1=="anon" || $1=="file" {print $1, $2}' /sys/fs/cgroup/memory.stat
printf '%s installation, login, proxy and restart OK. Peak bytes: %s\n' "$edition" "$(cat /sys/fs/cgroup/memory.peak)"

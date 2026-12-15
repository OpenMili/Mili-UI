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
cmp mili.sh openmili.sh
sh ./install.sh --local -y --lang en-US >/tmp/setup.log 2>&1 || { echo 'install failed'; grep -vEi 'password|om_' /tmp/setup.log; exit 1; }
pass=$(awk '/^  Password / {print $NF}' /tmp/setup.log)
[ "${#pass}" -eq 14 ]
user=$(awk '/^  Username / {print $NF}' /tmp/setup.log)
port=$(awk '/^  HTTP port / {print $3}' /tmp/setup.log)
path=$(awk '/^  HTTP port / {print $NF}' /tmp/setup.log)
[ -n "$user" ] && [ "$user" != admin ] && [ -n "$path" ] && [ "$path" != /openmili ] || exit 1
[ "$port" -ge 10000 ] && [ "$port" -lt 60000 ] || exit 1
login_url=$(awk '/^  Panel URL / {print $NF}' /tmp/setup.log)
[ "$login_url" = "http://127.0.0.1:$port$path" ]
curl --max-time 10 -fsS "$login_url" -o /tmp/login.html
grep -Fq 'id="root"' /tmp/login.html
mili info >/tmp/mili-info
if grep -Fq "$pass" /tmp/mili-info;then exit 1;fi
grep -Fq "$login_url" /tmp/mili-info
mili host https://panel.example.test/ | grep -Fq "http://panel.example.test:$port$path"
if mili host bad/path >/dev/null 2>&1; then exit 1; fi
mili info | grep -Fq "http://panel.example.test:$port$path"
mili host auto | grep -Fq "$login_url"
MILI_1PANEL=1 mili info | grep -Fq '1Panel'
url=http://127.0.0.1:$port/api/v1
api() { curl --max-time 20 -fsS -b /tmp/session -H 'Content-Type: application/json' "$@"; }
check() {
  api "$url/health" | grep -Fq "\"edition\":\"$edition\""
  api "$url/bootstrap" | grep -q '"coreRunning":true'
}
printf '{"username":"%s","password":"%s"}' "$user" "$pass" | api -c /tmp/session -d @- "$url/auth/login" >/dev/null
check
api "$url/bootstrap" | grep -Fq '"nodes":[]'
api "$url/bootstrap" | grep -Fq '"subscriptions":[]'
if grep -Eq 'NODE_PORT=|Default-REALITY|Default node port|vless://|/sub/' /tmp/setup.log; then exit 1;fi
if ss -H -lnt 'sport = :443' | grep -q .; then echo 'Unrequested proxy listener'; exit 1; fi
mili info | grep "· $edition" >/dev/null
cmp mili.sh /usr/local/bin/mili
pid=$(cat /var/lib/openmili-vpn/openmili-panel.pid)
cp mili.sh original-menu
printf 'corrupt\n' >>mili.sh
if sh ./install.sh --local --menu-only -y >/dev/null 2>&1; then exit 1; fi
cmp original-menu /usr/local/bin/mili
mv original-menu mili.sh
mv /usr/local/bin/mili /tmp/old-menu
sh ./install.sh --local --menu-only -y >/dev/null
cmp mili.sh /usr/local/bin/mili
[ "$(cat /var/lib/openmili-vpn/openmili-panel.pid)" = "$pid" ]
check
printf 'm\n0\n' | mili --lang zh-CN > /tmp/menu-state
grep -Fq '切换语言' /tmp/menu-state
grep -Fq '内核状态  ● 运行中' /tmp/menu-state
grep -Fq '节点数量  0     订阅  0' /tmp/menu-state
# A fresh, disposable node and an HTTP server on the container loopback only.
probe_port=28081
if [ "$port" = "$probe_port" ]; then probe_port=28082;fi
api -d '{"remark":"smoke-local","protocol":"socks5","ipStack":"v4","listen":"127.0.0.1","port":'"$probe_port"',"credentials":{"authEnabled":true,"username":"local","password":"local-only-check"},"outboundTag":"direct"}' "$url/nodes" >/dev/null
api "$url/bootstrap" | grep -Fq '"subscriptions":[]'
flow() {
  api --noproxy '' --proxy "socks5h://127.0.0.1:$probe_port" --proxy-user local:local-only-check "$url/health" | grep -q '"core":"applied"'
}
flow
# Use the occupied test node port. A failed port change must not apply the
# simultaneously entered path, change the config file, or restart the service.
cp /etc/openmili-vpn/config.yaml /tmp/previous-config
printf '12\n%s\n/should-not-apply\n\n0\n' "$probe_port" | mili --lang en-US >/tmp/menu.log 2>&1
grep -q 'Port unavailable' /tmp/menu.log
cmp /tmp/previous-config /etc/openmili-vpn/config.yaml
[ "$(cat /var/lib/openmili-vpn/openmili-panel.pid)" = "$pid" ]
api "$url/auth/status" | grep -Fq "\"webPath\":\"$path\""
mili restart >/dev/null
check
flow
if [ "$edition" = lite ]; then
  [ "$(cat /sys/fs/cgroup/memory.max)" = 268435456 ]
  [ "$(cat /sys/fs/cgroup/memory.swap.max)" = 0 ]
  grep -qx 'oom_kill 0' /sys/fs/cgroup/memory.events
fi
awk '$1=="anon" || $1=="file" {print $1, $2}' /sys/fs/cgroup/memory.stat
printf '\n' | mili uninstall >/dev/null
check
printf 'y\n\n' | mili uninstall >/dev/null
[ ! -e /usr/local/bin/mili ] && [ -s /var/lib/openmili-vpn/openmili.db ] || exit 1
# Keeping data and reinstalling must not replace a user's login or reset the path.
sh ./install.sh --local -y > /tmp/reinstall.log 2>&1
if grep -Eq '^  (Password|管理员密码) ' /tmp/reinstall.log;then exit 1;fi
printf '{"username":"%s","password":"%s"}' "$user" "$pass" | api -c /tmp/session -d @- "$url/auth/login" >/dev/null
api "$url/auth/status" | grep -Fq "\"webPath\":\"$path\""
check
flow
# Keeping the username and pressing Enter to generate a new password gives
# the same copyable fields as the first install. Neither menu stores plaintext.
for action in passwd reset-admin; do
  printf '\n\n' | mili --lang en-US "$action" >/tmp/changed 2>/dev/null
  next=$(awk '/^  Password / {print $NF}' /tmp/changed)
  [ "${#next}" -eq 14 ] && [ "$next" != "$pass" ] || exit 1
  [ "$(awk '/^  Username / {print $NF}' /tmp/changed)" = "$user" ]
  grep -Fq "$login_url" /tmp/changed
  if grep -Eq '^(PASSWORD|USERNAME)=' /tmp/changed;then exit 1;fi
  if mili info | grep -Fq "$next";then exit 1; fi
  printf '%s\n' "$next" | /opt/openmili-vpn/openmili-panel --config /etc/openmili-vpn/config.yaml --verify-admin-password
  pass=$next
done
printf '%s installation, login, proxy, restart and confirmed removal OK. Peak bytes: %s\n' "$edition" "$(cat /sys/fs/cgroup/memory.peak)"

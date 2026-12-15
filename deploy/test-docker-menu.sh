#!/bin/sh
# Exercise only disposable names, volumes and an isolated network. No host ports,
# registry access, global installation or real credentials are used.
set -eu
umask 077
release=${1:-dist/mili-release}
source=${2:-${MILI_IMAGE_REPO:-ghcr.io/openmili/mili-ui}:$(cat "$release/version.txt")-amd64}
installer=$(realpath "$release/install-docker.sh")
work=$(mktemp -d)
cd "$work"
name="mili-menu-qa-$(basename "$work" | tr '[:upper:]' '[:lower:]')"
volume=$(docker volume create)
ref="$name:current"
fixture=''
cleanup() {
  if [ -n "$fixture" ]; then docker rm -v "$fixture" >/dev/null 2>&1 || true;fi
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker volume rm "$volume" >/dev/null 2>&1 || true
  docker image rm "$ref" >/dev/null 2>&1 || true
  cd /
  rm -rf "$work"
}
trap cleanup EXIT
export MILI_AUTO=1 MILI_NETWORK=none MILI_VOLUME="$volume" MILI_CONTAINER_NAME="$name" MILI_BIN_DIR="$work/bin"
export MILI_PORT=19866 MILI_IMAGE="$ref" MILI_PULL=never PATH="$work/bin:$PATH"
mkdir bin
docker tag "$source" "$ref"
if sh "$installer" --menu-only >/dev/null 2>&1;then exit 1;fi
sh "$installer" >first.log
password=$(awk '/^  管理员密码 /{print $NF}' first.log)
grep -q '管理员账号  mili_' first.log
grep -Eq '面板地址 +http://127.0.0.1:19866/' first.log
[ "${#password}" -eq 14 ] && [ -x bin/mili ] && [ -x bin/mili-docker ]
old=$(docker inspect -f '{{.Id}}' "$name")
verify_password() { printf '%s\n' "$1" | docker exec -i "$name" openmili-panel --verify-admin-password; }
verify_password "$password"
docker exec "$name" openmili-panel --show-info | grep -qx 'NODES_TOTAL=0'
docker exec "$name" openmili-panel --show-info | grep -qx 'SUBS_TOTAL=0'
if grep -Eq '默认节点|Default-REALITY|vless://|/sub/' first.log; then exit 1;fi
login_url=$(awk '/^  面板地址 / {print $NF}' first.log)
docker exec "$name" wget -qO- "$login_url" | grep -F 'id="root"' >/dev/null
if docker logs "$name" 2>&1 | grep -Fq "$password"; then exit 1;fi
if grep -Fq "$password" bin/mili-docker; then exit 1;fi
sh "$installer" --menu-only >/dev/null
[ "$old" = "$(docker inspect -f '{{.Id}}' "$name")" ]
if MILI_VOLUME=unrelated sh "$installer" --menu-only >/dev/null 2>&1; then exit 1;fi
printf '0\n' | mili | grep 'Docker' >/dev/null
printf '0\n' | docker exec -i "$name" mili --lang zh-CN | grep -Fq '内核状态  ● 运行中'
mili info | grep '19866' >/dev/null
mili host panel.example.test | grep 'http://panel.example.test:19866/' >/dev/null
mili host auto | grep -F "$login_url" >/dev/null
mili update --yes
[ "$old" = "$(docker inspect -f '{{.Id}}' "$name")" ]
mili backup saved.json
[ "$(stat -c %a saved.json)" = 600 ]
if mili backup saved.json >/dev/null 2>&1;then exit 1;fi
mili stop
mili start
mili restart
printf 'y\n' | mili restore saved.json
verify_password "$password"
# Exercise rollback after a new image alters the database and fails to start.
fixture=$(docker create --network none "$source")
cat >fail <<'EOF'
#!/bin/sh
printf 'invalid test fixture' > /var/lib/openmili-vpn/data/openmili.db
exit 1
EOF
chmod +x fail
docker cp fail "$fixture:/usr/local/bin/openmili-panel"
docker commit "$fixture" "$ref" >/dev/null
if mili update --yes >invalid.log 2>&1;then exit 1;fi
grep -q '已恢复原容器和数据' invalid.log || { cat invalid.log;exit 1; }
[ "$old" = "$(docker inspect -f '{{.Id}}' "$name")" ]
verify_password "$password"
docker rm -v "$fixture" >/dev/null
fixture=$(docker create --network none "$source")
docker commit -c 'LABEL io.openmili.qa=next' "$fixture" "$ref" >/dev/null
mili update --yes
[ "$old" != "$(docker inspect -f '{{.Id}}' "$name")" ]
verify_password "$password"
printf '\n' | mili uninstall >/dev/null 2>&1
[ -x bin/mili ]
verify_password "$password"
# Simulate an existing Linux command. Repairing and removing the Docker menu must leave it alone.
rm bin/mili
printf '#!/bin/sh\necho native\n' >bin/mili
chmod +x bin/mili
sh "$installer" --menu-only >/dev/null
[ "$(mili)" = native ]
printf 'y\n' | mili-docker uninstall
[ "$(mili)" = native ] && [ ! -e bin/mili-docker ]
docker volume inspect "$volume" >/dev/null
sh "$installer" >again.log
if grep -q '^  管理员密码 ' again.log;then exit 1;fi
verify_password "$password"
echo 'Host menu, recovery, uninstall confirmation, command coexistence and data reuse OK'

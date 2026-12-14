#!/bin/sh
# Build both profiles from the same UI and sources. No compiler on the target server.
set -eu
out=${1:-dist/mili-release}
version=${VERSION:-dev}
repo=${PANEL_REPO:-OpenMili/Mili-UI}
case "$version" in dev) ;; *) printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || exit 1 ;; esac
printf '%s\n' "$repo" | grep -Eq '^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$' || exit 1
[ -s web/dist/index.html ] || { echo 'Run pnpm --dir web build first' >&2; exit 1; }
mkdir -p "$out"
flags="-s -w -X github.com/openmili/openmili-vpn/internal/config.Version=$version -X github.com/openmili/openmili-vpn/internal/updates.DefaultRepo=$repo"
manifest=''
if [ -n "${MILI_CORE_METADATA:-}" ]; then
  python3 deploy/core-manifest.py "$MILI_CORE_METADATA" "$out/sing-box-manifest.json"
  manifest=sing-box-manifest.json
  flags="$flags -X github.com/openmili/openmili-vpn/internal/updates.coreManifest=$(cat "$out/$manifest")"
fi
export CGO_ENABLED=0 GOOS=linux GOARM=7
for arch in amd64 arm64 386 armv7; do
  export GOARCH="$arch"
  [ "$arch" != armv7 ] || GOARCH=arm
  go build -trimpath -ldflags="$flags" -o "$out/openmili-panel-linux-$arch" ./cmd/openmili-panel
  go build -trimpath -tags=lite -ldflags="$flags" -o "$out/openmili-panel-lite-linux-$arch" ./cmd/openmili-panel
  go build -trimpath -ldflags="$flags" -o "$out/openmili-partner-hub-linux-$arch" ./cmd/openmili-partner-hub
  printf 'Built Linux %s (full, lite, hub)\n' "$arch"
done
cp deploy/install.sh deploy/mili.sh deploy/install-docker.sh "$out/"
# v0.1.2 and earlier fetch openmili.sh during a panel upgrade.
cp "$out/mili.sh" "$out/openmili.sh"
printf '%s\n' "$version" >"$out/version.txt"
(cd "$out" && sha256sum openmili-*-linux-* install.sh install-docker.sh mili.sh openmili.sh version.txt $manifest > checksums.txt && sha256sum -c checksums.txt)

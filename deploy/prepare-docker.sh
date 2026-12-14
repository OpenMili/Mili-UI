#!/bin/sh
# BuildKit exposes ARMv7 as TARGETARCH=arm. No target executable runs during image assembly.
set -eu
release=${1:-dist/mili-release}
out=${2:-docker-context}
(cd "$release" && sha256sum -c checksums.txt >/dev/null)
for arch in amd64 arm64 386 armv7; do
  target=$arch
  [ "$arch" != armv7 ] || target=arm
  dest="$out/$target"
  sh deploy/fetch-core.sh "$dest" "$arch-musl" "${SINGBOX_VERSION:-latest}"
  for app in openmili-panel openmili-partner-hub; do
    install -m755 "$release/$app-linux-$arch" "$dest/$app"
  done
done

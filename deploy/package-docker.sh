#!/bin/sh
# Export regular Docker archives so a Release remains installable without GHCR access.
set -eu
out=${1:-dist/mili-release}
version=$(cat "$out/version.txt")
image=${MILI_IMAGE_REPO:-ghcr.io/openmili/mili-ui}
for arch in amd64 arm64 386 armv7; do
  platform="linux/$arch"
  [ "$arch" != armv7 ] || platform=linux/arm/v7
  tarball="$out/mili-docker-linux-$arch.tar"
  docker buildx build --platform "$platform" -f deploy/Dockerfile \
    --build-arg INPUT=prebuilt --build-arg "PANEL_VERSION=$version" \
    --build-arg "PANEL_REPO=${PANEL_REPO:-OpenMili/Mili-UI}" \
    --tag "$image:$version-$arch" --output "type=docker,dest=$tarball" .
  gzip -1 -f "$tarball"
done
(cd "$out" && sha256sum mili-docker-linux-*.tar.gz >> checksums.txt && sha256sum -c checksums.txt)

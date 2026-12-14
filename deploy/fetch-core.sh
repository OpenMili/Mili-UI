#!/bin/sh
# Use one official release document for all architectures. The caller can set
# MILI_CORE_METADATA to a previously fetched GitHub API response (including CI).
set -eu
out=${1:?output directory}
arch=${2:?architecture}
requested=${3:-latest}
case "$arch" in amd64|arm64|386|armv7|amd64-musl|arm64-musl|386-musl|armv7-musl) ;; *) exit 2;; esac
mkdir -p "$out"
staging=$(mktemp -d)
trap 'rm -rf "$staging"' EXIT
endpoint=https://api.github.com/repos/SagerNet/sing-box/releases/latest
if [ "$requested" != latest ]; then
  printf '%s\n' "$requested" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+$' || exit 2
  endpoint="https://api.github.com/repos/SagerNet/sing-box/releases/tags/v${requested#v}"
fi
metadata=${MILI_CORE_METADATA:-}
if [ -z "$metadata" ]; then
  metadata="$staging/release.json"
  curl -fsSL --retry 3 --max-time 90 "$endpoint" -o "$metadata"
fi
tag=$(jq -er 'select(.prerelease == false and .draft == false) | .tag_name | select(test("^v[0-9]+[.][0-9]+[.][0-9]+$"))' "$metadata")
[ "$requested" = latest ] || [ "$tag" = "v${requested#v}" ] || exit 1
folder="sing-box-${tag#v}-linux-$arch"
asset="$folder.tar.gz"
digest=$(jq -er --arg name "$asset" '[.assets[]|select(.name==$name)]|select(length==1)|.[0].digest|select(test("^sha256:[0-9a-f]{64}$"))' "$metadata")
archive=${MILI_CORE_CACHE:-$staging}/$asset
if [ ! -f "$archive" ]; then
  archive="$staging/$asset"
  curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 "https://github.com/SagerNet/sing-box/releases/download/$tag/$asset" -o "$archive"
fi
printf '%s  %s\n' "${digest#sha256:}" "$archive" | sha256sum -c -
tar -xzf "$archive" -C "$staging" "$folder/sing-box" "$folder/LICENSE"
for f in sing-box LICENSE; do
  [ -s "$staging/$folder/$f" ] && [ ! -L "$staging/$folder/$f" ] || exit 1
done
install -m755 "$staging/$folder/sing-box" "$out/sing-box"
install -m644 "$staging/$folder/LICENSE" "$out/sing-box.LICENSE"
printf '%s\n' "$tag" > "$out/sing-box.version"

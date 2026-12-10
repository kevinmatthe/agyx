#!/bin/sh
set -eu
out=${1:?supply an external output directory}
mkdir -p "$out"
out=$(cd "$out" && pwd)
for platform in linux darwin; do
  for arch in amd64 arm64; do
    staging=$(mktemp -d)
    CGO_ENABLED=0 GOOS=$platform GOARCH=$arch go build -trimpath -ldflags='-s -w -buildid=' -o "$staging/agyx" .
    tar -czf "$out/agyx_0.2.1_${platform}_${arch}.tar.gz" -C "$staging" agyx
    rm -rf "$staging"
  done
done
cp install.sh "$out/install.sh"
(cd "$out" && sha256sum agyx_0.2.1_*.tar.gz install.sh > checksums.txt)

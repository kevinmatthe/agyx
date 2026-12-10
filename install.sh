#!/bin/sh
set -eu
VERSION=v0.2.1
REPO=kevinmatthe/agyx
fail() { echo "agyx install: $*" >&2; exit 1; }
case "$(uname -s)" in Linux) platform=linux ;; Darwin) platform=darwin ;; *) fail 'Linux or macOS required' ;; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) fail 'unsupported architecture' ;; esac
bin_dir=${BIN_DIR:-${PREFIX:-$HOME/.local}/bin}
case "$bin_dir" in /*) ;; *) fail 'BIN_DIR/PREFIX must be absolute' ;; esac
command -v curl >/dev/null || fail 'curl required'
command -v tar >/dev/null || fail 'tar required'
if command -v sha256sum >/dev/null; then checksum() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null; then checksum() { shasum -a 256 "$1" | awk '{print $1}'; }
else fail 'sha256sum or shasum required'; fi
umask 077
task_tmp=$(mktemp -d)
trap 'rm -rf "$task_tmp"' EXIT HUP INT TERM
asset=agyx_${VERSION#v}_${platform}_${arch}.tar.gz
base=https://github.com/$REPO/releases/download/$VERSION
curl -fsSL --proto '=https' --tlsv1.2 "$base/checksums.txt" -o "$task_tmp/checksums.txt"
curl -fsSL --proto '=https' --tlsv1.2 "$base/$asset" -o "$task_tmp/$asset"
expected=$(awk -v name="$asset" '$2 == name {print $1}' "$task_tmp/checksums.txt")
[ ${#expected} -eq 64 ] || fail 'missing or ambiguous checksum'
[ "$(checksum "$task_tmp/$asset")" = "$expected" ] || fail 'SHA256 mismatch'
[ "$(tar -tzf "$task_tmp/$asset")" = agyx ] || fail 'unexpected archive contents'
tar -xzf "$task_tmp/$asset" -C "$task_tmp"
[ -f "$task_tmp/agyx" ] && [ ! -L "$task_tmp/agyx" ] || fail 'invalid binary'
mkdir -p "$bin_dir"
[ ! -L "$bin_dir/agyx" ] || fail 'destination is a symlink'
install_tmp=$(mktemp "$bin_dir/.agyx-install.XXXXXX")
trap 'rm -rf "$task_tmp"; rm -f "$install_tmp"' EXIT HUP INT TERM
cp "$task_tmp/agyx" "$install_tmp"
chmod 755 "$install_tmp"
mv -f "$install_tmp" "$bin_dir/agyx"
echo "Installed agyx $VERSION to $bin_dir/agyx (SHA256 verified)."

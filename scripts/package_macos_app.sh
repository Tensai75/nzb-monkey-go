#!/bin/bash

set -euo pipefail

if [[ $# -ne 4 ]]; then
  echo "usage: $0 <go-binary> <version> <amd64|arm64> <output-directory>" >&2
  exit 2
fi

binary_path=$1
version=$2
go_arch=$3
output_dir=$4

case "$go_arch" in
  amd64) native_arch=x86_64 ;;
  arm64) native_arch=arm64 ;;
  *)
    echo "unsupported macOS architecture: $go_arch" >&2
    exit 2
    ;;
esac

repo_root=$(cd "$(dirname "$0")/.." && pwd)
app_root="$output_dir/NZBMonkeyGo.app"
contents_dir="$app_root/Contents"
macos_dir="$contents_dir/MacOS"
resources_dir="$contents_dir/Resources"

if [[ -e "$app_root" ]]; then
  echo "output app already exists: $app_root" >&2
  exit 1
fi

mkdir -p "$macos_dir" "$resources_dir"
cp "$binary_path" "$macos_dir/nzb-monkey-go"
chmod 755 "$macos_dir/nzb-monkey-go"
cp "$repo_root/resources/nzb-monkey-go.icns" "$resources_dir/nzb-monkey-go.icns"
sed "s/VERSION_PLACEHOLDER/$version/g" "$repo_root/resources/Info.plist.template" > "$contents_dir/Info.plist"

xcrun --sdk macosx clang \
  -fobjc-arc \
  -Wall \
  -Wextra \
  -Werror \
  -mmacosx-version-min=10.13 \
  -arch "$native_arch" \
  "$repo_root/resources/NZBMonkeyURLHandler.m" \
  -o "$macos_dir/NZBMonkeyGo" \
  -framework AppKit

codesign --force --sign - --timestamp=none "$macos_dir/nzb-monkey-go"
codesign --force --sign - --timestamp=none "$macos_dir/NZBMonkeyGo"
codesign --force --sign - --timestamp=none "$app_root"
codesign --verify --deep --strict --verbose=2 "$app_root"

#!/usr/bin/env sh
# Builds Germ without cgo: the window is Gio and the terminal emulator is
# govt, both pure Go; the console is ConPTY, so nothing here needs a C
# toolchain.
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0

goarch=$(go env GOARCH)
case "$goarch" in
  amd64) arch=x64 ;;
  arm64) arch=arm64 ;;
  *) echo "unsupported Windows architecture: $goarch" >&2; exit 1 ;;
esac
pkg="dist/Germ-0.4.0-windows_$arch"
mkdir -p "$pkg"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o "$pkg/Germ.exe" .
cp "$pkg/Germ.exe" germ.exe
echo "built germ.exe ($(du -h germ.exe | cut -f1))"

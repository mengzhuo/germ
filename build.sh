#!/usr/bin/env sh
# Builds Germ without cgo: the window is nsgo and the terminal emulator is
# govt, both pure Go; the console is ConPTY, so nothing here needs a C
# toolchain.
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0

# NSGo injects the identity and release flags from nsgo.yaml and links the
# configured PNG as the executable's icon. Keep this package path in step
# with nsgo.yaml's name, version and output.
goarch=$(go env GOARCH)
case "$goarch" in
  amd64) arch=x64 ;;
  arm64) arch=arm64 ;;
  *) echo "unsupported Windows architecture: $goarch" >&2; exit 1 ;;
esac
pkg="dist/Germ-0.3.0-windows_$arch"
go tool nsgo build -target "windows_$arch" -installers=false
cp "$pkg/Germ.exe" germ.exe
echo "built germ.exe ($(du -h germ.exe | cut -f1)) with icon"

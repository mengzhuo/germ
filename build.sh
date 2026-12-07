#!/usr/bin/env sh
# Builds Germ without cgo: the window is nsgo, the emulator is a shared
# library loaded at run time, the console is ConPTY, so nothing here needs
# a C toolchain.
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
pkg="dist/Germ-0.1.0-windows_$arch"
go tool nsgo build -target "windows_$arch" -installers=false
cp "$pkg/Germ.exe" germ.exe
echo "built germ.exe ($(du -h germ.exe | cut -f1)) with icon"

# NSGo loads a copy of the emulator beside the executable before it writes
# one into the user's cache, which a locked-down machine may refuse. Take
# the packaged copy when there is one, else the module's own build, so a
# fresh clone needs no extra step.
lib="$pkg/ghostty-vt.dll"
if [ ! -f "$lib" ]; then
  cache=$(go env GOMODCACHE)
  lib=$(ls "$cache"/github.com/nsgo-dev/nsgo@*/base/terminal/internal/library/lib/windows-"$goarch"/ghostty-vt.dll 2>/dev/null | head -1 || true)
fi
if [ -n "${lib:-}" ]; then
  # Module-cache DLLs are read-only; our staged copy must not stay that way.
  if [ -f ghostty-vt.dll ]; then chmod u+w ghostty-vt.dll; fi
  cp "$lib" ghostty-vt.dll
  echo "staged ghostty-vt.dll beside germ.exe"
else
  echo "no ghostty-vt.dll to stage: run 'go mod download' once, or set NSGO_GHOSTTY_VT"
fi

# Builds Germ without cgo: the window is nsgo, the emulator is a shared
# library loaded at run time, the console is ConPTY, so nothing here needs
# a C toolchain.
#
# A fresh Windows refuses to run .ps1 files (execution policy Restricted).
# Run build.cmd instead, which batch files are not subject to, or call this
# script with the policy bypassed for one run:
#     powershell -ExecutionPolicy Bypass -File build.ps1
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:CGO_ENABLED = "0"

# NSGo injects the identity and release flags from nsgo.yaml and links the
# configured PNG as the executable's icon. Keep this package path in step
# with nsgo.yaml's name, version and output.
$goArch = (go env GOARCH).Trim()
$arch = switch ($goArch) {
  "amd64" { "x64" }
  "arm64" { "arm64" }
  default { throw "unsupported Windows architecture: $goArch" }
}
$pkg = "dist/Germ-0.1.0-windows_$arch"
go tool nsgo build -target "windows_$arch" -installers=false
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-Item (Join-Path $pkg "Germ.exe") germ.exe -Force
Write-Host ("built germ.exe ({0:N1} MB) with icon" -f ((Get-Item germ.exe).Length / 1MB))

# NSGo loads a copy of the emulator beside the executable before it writes
# one into the user's cache, which a locked-down machine may refuse. Take
# the packaged copy when there is one, else the module's own build.
$lib = Get-Item (Join-Path $pkg "ghostty-vt.dll") -ErrorAction SilentlyContinue
if (-not $lib) {
  $cache = (go env GOMODCACHE).Trim()
  $lib = Get-ChildItem (Join-Path $cache "github.com/nsgo-dev") -Directory |
    Where-Object { $_.Name -like "nsgo@*" } |
    ForEach-Object { Join-Path $_.FullName "base/terminal/internal/library/lib/windows-$goArch/ghostty-vt.dll" } |
    Where-Object { Test-Path $_ } | Select-Object -First 1 | ForEach-Object { Get-Item $_ }
}
if ($lib) {
  Copy-Item $lib.FullName ghostty-vt.dll -Force
  Write-Host "staged ghostty-vt.dll beside germ.exe"
} else {
  Write-Host "no ghostty-vt.dll to stage: run 'go mod download' once, or set NSGO_GHOSTTY_VT"
}
Write-Host "package a distributable build with: go tool nsgo build"

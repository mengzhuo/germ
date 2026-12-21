# Builds Germ without cgo: the window is Gio and the terminal emulator is
# govt, both pure Go; the console is ConPTY, so nothing here needs a C
# toolchain.
#
# A fresh Windows refuses to run .ps1 files (execution policy Restricted).
# Run build.cmd instead, which batch files are not subject to, or call this
# script with the policy bypassed for one run:
#     powershell -ExecutionPolicy Bypass -File build.ps1
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:CGO_ENABLED = "0"

$goArch = (go env GOARCH).Trim()
$arch = switch ($goArch) {
  "amd64" { "x64" }
  "arm64" { "arm64" }
  default { throw "unsupported Windows architecture: $goArch" }
}
$pkg = "dist/Germ-0.3.0-windows_$arch"
New-Item -ItemType Directory -Force -Path $pkg | Out-Null
go build -trimpath -ldflags "-s -w -H=windowsgui" -o "$pkg/Germ.exe" .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-Item "$pkg/Germ.exe" germ.exe -Force
Write-Host ("built germ.exe ({0:N1} MB)" -f ((Get-Item germ.exe).Length / 1MB))

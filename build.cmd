@echo off
rem Builds Germ without cgo: the window is nsgo and the terminal emulator is
rem govt, both pure Go.
rem Batch files are not subject to PowerShell's execution policy, which is
rem why this exists next to build.ps1.
setlocal enabledelayedexpansion
set CGO_ENABLED=0

rem NSGo injects the identity and release flags from nsgo.yaml and links
rem the configured PNG as the executable's icon. Keep PKG in step with
rem nsgo.yaml's name, version and output.
for /f "delims=" %%a in ('go env GOARCH') do set "GOARCH=%%a"
if "%GOARCH%"=="amd64" set "ARCH=x64"
if "%GOARCH%"=="arm64" set "ARCH=arm64"
if not defined ARCH (
  echo unsupported Windows architecture: %GOARCH%
  exit /b 1
)
set "PKG=dist\Germ-0.3.0-windows_%ARCH%"
go tool nsgo build -target windows_%ARCH% -installers=false
if errorlevel 1 exit /b 1
copy /y "%PKG%\Germ.exe" germ.exe >nul
if errorlevel 1 exit /b 1
echo built germ.exe with icon
endlocal

@echo off
rem Builds Germ without cgo: the window is Gio and the terminal emulator is
rem govt, both pure Go. Batch files are not subject to PowerShell's execution
rem policy, which is why this exists next to build.ps1.
setlocal enabledelayedexpansion
set CGO_ENABLED=0

for /f "delims=" %%a in ('go env GOARCH') do set "GOARCH=%%a"
if "%GOARCH%"=="amd64" set "ARCH=x64"
if "%GOARCH%"=="arm64" set "ARCH=arm64"
if not defined ARCH (
  echo unsupported Windows architecture: %GOARCH%
  exit /b 1
)
set "PKG=dist\Germ-0.3.0-windows_%ARCH%"
if not exist "%PKG%" mkdir "%PKG%"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o "%PKG%\Germ.exe" .
if errorlevel 1 exit /b 1
copy /y "%PKG%\Germ.exe" germ.exe >nul
if errorlevel 1 exit /b 1
echo built germ.exe
endlocal

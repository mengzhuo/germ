@echo off
rem Builds Germ without cgo and stages the terminal emulator beside it.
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
set "PKG=dist\Germ-0.1.0-windows_%ARCH%"
go tool nsgo build -target windows_%ARCH% -installers=false
if errorlevel 1 exit /b 1
copy /y "%PKG%\Germ.exe" germ.exe >nul
if errorlevel 1 exit /b 1
echo built germ.exe with icon

rem NSGo loads a copy of the emulator beside the executable before it writes
rem one into the user's cache, which a locked-down machine may refuse. Take
rem the packaged copy when there is one, else the module's own build, so a
rem fresh clone needs no extra step. MODCACHE needs delayed expansion.
set "LIB="
if exist "%PKG%\ghostty-vt.dll" set "LIB=%PKG%\ghostty-vt.dll"
for /f "delims=" %%c in ('go env GOMODCACHE') do set "MODCACHE=%%c"
if not defined LIB (
  for /d %%m in ("!MODCACHE!\github.com\nsgo-dev\nsgo@*") do (
    if exist "%%~m\base\terminal\internal\library\lib\windows-!GOARCH!\ghostty-vt.dll" (
      set "LIB=%%~m\base\terminal\internal\library\lib\windows-!GOARCH!\ghostty-vt.dll"
    )
  )
)
if defined LIB (
  rem Module-cache DLLs are read-only; our staged copy must not stay that way.
  if exist ghostty-vt.dll attrib -r ghostty-vt.dll >nul
  copy /y "!LIB!" ghostty-vt.dll >nul
  if errorlevel 1 (
    echo could not copy "!LIB!"
    exit /b 1
  )
  echo staged ghostty-vt.dll beside germ.exe
) else (
  echo no ghostty-vt.dll to stage: run "go mod download" once, or set NSGO_GHOSTTY_VT
)
endlocal

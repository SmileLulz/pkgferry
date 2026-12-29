@echo off
setlocal

if /i "%~1"=="go" goto build_go
if /i "%~1"=="test" goto run_test
if /i "%~1"=="cross" goto run_cross
if /i "%~1"=="-h" goto usage
if /i "%~1"=="--help" goto usage

echo Error: unsupported command "%~1". 1>&2
goto usage

:build_go
where go.exe >nul 2>&1
if errorlevel 1 (
    echo Error: go.exe not found. Install Go and add it to PATH. 1>&2
    exit /b 1
)

set "VERSION=dev"
if exist VERSION set /p VERSION=<VERSION

set "CGO_ENABLED=0"
go build -trimpath -buildvcs=false -ldflags "-s -w -X github.com/SmileLulz/pkgferry/internal/version.Version=%VERSION%" -o pkgferry.exe ./cmd/pkgferry
exit /b %ERRORLEVEL%

:run_test
call test.bat
exit /b %ERRORLEVEL%

:run_cross
call :find_bash

if not defined BASH (
    echo Error: bash.exe not found. Install Git for Windows. 1>&2
    exit /b 1
)

"%BASH%" -c "./build.sh cross"
exit /b %ERRORLEVEL%

:find_bash
set "BASH="
for /f "delims=" %%I in ('where bash.exe 2^>nul') do if not defined BASH set "BASH=%%I"

if defined BASH exit /b 0

for /f "delims=" %%I in ('where git.exe 2^>nul') do (
    for %%J in ("%%~dpI..\..\bin\bash.exe") do (
        if exist "%%~fJ" set "BASH=%%~fJ"
    )
)

exit /b 0

:usage
echo pkgferry build system
echo.
echo Usage: build.bat go^|test^|cross
exit /b 2

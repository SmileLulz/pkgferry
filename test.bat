@echo off
setlocal

call :find_bash

if not defined BASH (
    echo Error: bash.exe not found. Install Git for Windows. 1>&2
    exit /b 1
)

"%BASH%" -c "./test.sh"
exit /b %ERRORLEVEL%

:find_bash
set "BASH="

for /f "delims=" %%I in ('where bash.exe 2^>nul') do (
    if not defined BASH set "BASH=%%I"
)

if defined BASH exit /b 0

for /f "delims=" %%I in ('where git.exe 2^>nul') do (
    for %%J in ("%%~dpI..\..\bin\bash.exe") do (
        if exist "%%~fJ" set "BASH=%%~fJ"
    )
)

exit /b 0

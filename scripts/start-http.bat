@echo off
setlocal EnableExtensions
rem Start universal-db-mcp in HTTP mode, running in background without a console window (Windows).
rem Usage: start-http.bat [--addr 127.0.0.1:18765] [--foreground]
rem Config source order: scripts\.env -> scripts\.env.example -> system environment.
rem The listen address comes from DB_HTTP_ADDR in the config above, or passed as --addr on command line.

set "SCRIPT_DIR=%~dp0"
set "ROOT_DIR=%SCRIPT_DIR%.."
set "EXE=%ROOT_DIR%\bin\universal-db-mcp.exe"

if not exist "%EXE%" (
    echo [ERROR] Not found "%EXE%". Please build first: go build -o bin\universal-db-mcp.exe ./cmd\universal-db-mcp
    exit /b 1
)

set "ENV_FILE="
if exist "%SCRIPT_DIR%.env" set "ENV_FILE=%SCRIPT_DIR%.env"
if not defined ENV_FILE if exist "%SCRIPT_DIR%.env.example" set "ENV_FILE=%SCRIPT_DIR%.env.example"
if not defined ENV_FILE (
    echo [ERROR] Neither "%SCRIPT_DIR%.env" nor ".env.example" was found. Copy .env.example to .env and fill in DB params first.
    exit /b 1
)

set "LOG_FILE=%SCRIPT_DIR%universal-db-mcp.log"

rem Pass --foreground to run in foreground (shows window and logs); default runs in background without window.
set "BG=--background"
if /i "%~1"=="--foreground" (
    set "BG="
    shift
    goto :run
)
:run

echo [INFO] Config file: %ENV_FILE%
if defined BG (
    echo [INFO] Starting HTTP mode in background, log: %LOG_FILE%
) else (
    echo [INFO] Starting HTTP mode in foreground
)

if defined BG (
    "%EXE%" --transport http --background --env-file "%ENV_FILE%" --log-file "%LOG_FILE%" %*
) else (
    "%EXE%" --transport http --env-file "%ENV_FILE%" %*
)
exit /b %ERRORLEVEL%

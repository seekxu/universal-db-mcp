@echo off
setlocal EnableExtensions
rem Start universal-db-mcp in HTTP mode (Windows)
rem Usage: start-http.bat [--addr 127.0.0.1:18765]
rem Config source order: scripts\.env -> scripts\.env.example -> system environment.

set "SCRIPT_DIR=%~dp0"
set "ROOT_DIR=%SCRIPT_DIR%.."
set "EXE=%ROOT_DIR%\bin\universal-db-mcp.exe"

if not exist "%EXE%" (
    echo [ERROR] Not found "%EXE%". Please build first: go build -o bin\universal-db-mcp.exe ./cmd/universal-db-mcp
    exit /b 1
)

set "ENV_FILE="
if exist "%SCRIPT_DIR%.env" set "ENV_FILE=%SCRIPT_DIR%.env"
if not defined ENV_FILE if exist "%SCRIPT_DIR%.env.example" set "ENV_FILE=%SCRIPT_DIR%.env.example"
if not defined ENV_FILE (
    echo [ERROR] Neither "%SCRIPT_DIR%.env" nor ".env.example" was found. Copy .env.example to .env and fill in DB params first.
    exit /b 1
)

if "%DB_HTTP_ADDR%"=="" set "DB_HTTP_ADDR=127.0.0.1:18765"

echo [INFO] Config file: %ENV_FILE%
echo [INFO] Starting HTTP mode: %EXE% --transport http --addr %DB_HTTP_ADDR%

"%EXE%" --transport http --addr "%DB_HTTP_ADDR%" --env-file "%ENV_FILE%" %*
exit /b %ERRORLEVEL%

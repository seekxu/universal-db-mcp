@echo off
setlocal EnableExtensions
rem Start universal-db-mcp in stdio mode (Windows, for MCP client config "command")
rem Usage: start-stdio.bat
rem Config source order: scripts\.env -> scripts\.env.example -> system environment.

set "SCRIPT_DIR=%~dp0"
set "ROOT_DIR=%SCRIPT_DIR%.."
set "EXE=%ROOT_DIR%\bin\universal-db-mcp.exe"

if not exist "%EXE%" (
    echo [ERROR] Not found "%EXE%". Please build first: go build -o bin\universal-db-mcp.exe ./cmd/universal-db-mcp 1>&2
    exit /b 1
)

set "ENV_FILE="
if exist "%SCRIPT_DIR%.env" set "ENV_FILE=%SCRIPT_DIR%.env"
if not defined ENV_FILE if exist "%SCRIPT_DIR%.env.example" set "ENV_FILE=%SCRIPT_DIR%.env.example"
if not defined ENV_FILE (
    echo [ERROR] Neither "%SCRIPT_DIR%.env" nor ".env.example" was found. Copy .env.example to .env and fill in DB params first. 1>&2
    exit /b 1
)

"%EXE%" --env-file "%ENV_FILE%" %*
exit /b %ERRORLEVEL%

@echo off
setlocal EnableExtensions
rem Start universal-db-mcp in stdio mode (Windows, for MCP client config "command")
rem
rem Usage:
rem   start-stdio.bat [instance] [extra binary flags]
rem
rem   instance   Optional instance name. Default uses scripts\.env with fallback to
rem              scripts\.env.example; named instance reads scripts\.env.<name> only
rem              (missing => error, no fallback).
rem
rem Config source order:
rem   - default instance (no name): scripts\.env -> scripts\.env.example -> system environment
rem   - named instance: scripts\.env.<name> only

set "SCRIPT_DIR=%~dp0"
set "ROOT_DIR=%SCRIPT_DIR%.."
set "EXE=%ROOT_DIR%\bin\universal-db-mcp.exe"
rem Optional explicit binary path via UNIVERSAL_DB_MCP_BIN takes precedence.
if defined UNIVERSAL_DB_MCP_BIN set "EXE=%UNIVERSAL_DB_MCP_BIN%"

if not exist "%EXE%" (
    echo [ERROR] Not found binary "%EXE%". 1>&2
    echo         Download the platform package from GitHub Releases ^(keep bin/ and scripts/ folder layout^) 1>&2
    echo         or build it first: go build -o bin\universal-db-mcp.exe ./cmd\universal-db-mcp 1>&2
    echo         You can also set UNIVERSAL_DB_MCP_BIN to an explicit binary path. 1>&2
    exit /b 1
)

set "INSTANCE="
set "PAYLOAD="

:parse
if "%~1"=="" goto :parsed
echo %~1 | findstr /b /c:"-" >nul
if errorlevel 1 (
    if not defined INSTANCE (
        set "INSTANCE=%~1"
        shift
        goto :parse
    )
)
rem Everything else is forwarded verbatim to the binary.
set "PAYLOAD=%PAYLOAD% %1"
shift
goto :parse
:parsed

if defined INSTANCE (
    set "ENV_CANDIDATE=%SCRIPT_DIR%.env.%INSTANCE%"
) else (
    set "ENV_CANDIDATE=%SCRIPT_DIR%.env"
)

set "ENV_FILE="
if exist "%ENV_CANDIDATE%" set "ENV_FILE=%ENV_CANDIDATE%"
rem Named instance must have its own .env.<name>; do NOT fall back to .env.example.
if not defined ENV_FILE if not defined INSTANCE if exist "%SCRIPT_DIR%.env.example" set "ENV_FILE=%SCRIPT_DIR%.env.example"
if not defined ENV_FILE (
    if defined INSTANCE (
        echo [ERROR] Config "%ENV_CANDIDATE%" not found. Copy ".env.example" to ".env.%INSTANCE%" and fill in DB params first. 1>&2
    ) else (
        echo [ERROR] Neither "%SCRIPT_DIR%.env" nor ".env.example" was found. Copy .env.example to .env and fill in DB params first. 1>&2
    )
    exit /b 1
)

"%EXE%" --transport stdio --env-file "%ENV_FILE%"%PAYLOAD%
exit /b %ERRORLEVEL%

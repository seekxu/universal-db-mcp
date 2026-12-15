@echo off
setlocal EnableExtensions EnableDelayedExpansion
rem Stop the universal-db-mcp background HTTP server started by start-http.bat (Windows).
rem
rem Usage: stop-http.bat [instance]
rem
rem   instance   optional instance name; stops the instance started with the same name
rem              (pid file universal-db-mcp-<name>.pid). Without instance, stops the default one.

set "SCRIPT_DIR=%~dp0"
set "INSTANCE=%~1"

if defined INSTANCE (
    set "PID_FILE=%SCRIPT_DIR%universal-db-mcp-%INSTANCE%.pid"
) else (
    set "PID_FILE=%SCRIPT_DIR%universal-db-mcp.pid"
)

if exist "%PID_FILE%" (
    set "PID="
    for /f "usebackq tokens=1" %%a in ("%PID_FILE%") do if not defined PID set "PID=%%a"
    if defined PID (
        taskkill /F /PID !PID! >nul 2>&1
        echo [INFO] Stopped universal-db-mcp ^(pid=!PID!^)
        del /f /q "%PID_FILE%" >nul 2>&1
        exit /b 0
    )
)

rem Fallback: find background HTTP process by command line and stop it.
for /f "tokens=1" %%p in ('powershell -NoProfile -Command "Get-CimInstance Win32_Process -Filter \"name='universal-db-mcp.exe'\" ^| Where-Object { $_.CommandLine -like '*--transport http*' } ^| Select-Object -ExpandProperty ProcessId" 2^>nul') do (
    if not "%%p"=="" (
        taskkill /F /PID %%p >nul 2>&1
        echo [INFO] Stopped universal-db-mcp ^(pid=%%p^)
    )
)
echo [INFO] Done.
exit /b 0

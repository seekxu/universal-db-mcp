@echo off
setlocal EnableExtensions EnableDelayedExpansion
rem Stop all background instances started by start-http.bat / start-all.bat.
rem Scans universal-db-mcp*.pid in scripts/ and calls stop-http.bat for each instance.

set "SCRIPT_DIR=%~dp0"
set "STOPPED=0"
set "FAILED=0"

for %%F in ("%SCRIPT_DIR%universal-db-mcp*.pid") do (
    if exist "%%~F" (
        set "BASE=%%~nxF"
        if not "!BASE!"=="universal-db-mcp.pid" (
            rem universal-db-mcp-<name>.pid -> instance <name>
            set "INSTANCE=!BASE:universal-db-mcp-=!"
            set "INSTANCE=!INSTANCE:.pid=!"
            call :stop_one "!INSTANCE!"
        ) else (
            call :stop_one ""
        )
    )
)

if "!STOPPED!"=="0" if "!FAILED!"=="0" (
    echo [INFO] No running instances found ^(no .pid files^).
    exit /b 0
)
echo ----
echo [INFO] Stopped: !STOPPED!, Failed: !FAILED!
if "!FAILED!"=="0" exit /b 0
exit /b 1

:stop_one
set "INST=%~1"
set "DISP=default"
if defined INST set "DISP=!INST!"
echo ==^> Stopping instance: !DISP!
if defined INST (
    call "%SCRIPT_DIR%stop-http.bat" "!INST!"
) else (
    call "%SCRIPT_DIR%stop-http.bat"
)
if errorlevel 1 (
    echo [ERROR] Failed to stop !DISP! 1>&2
    set /a FAILED+=1
) else (
    set /a STOPPED+=1
)
exit /b 0

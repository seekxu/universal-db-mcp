@echo off
setlocal EnableExtensions EnableDelayedExpansion
rem Start all environments in scripts/ (scripts\.env and scripts\.env.<name>, excluding .env.example).
rem Usage: start-all.bat [--foreground]
rem Each environment is started via start-http.bat using its instance name
rem (.env -> default instance, .env.<name> -> instance <name>).

set "SCRIPT_DIR=%~dp0"
set "FOREGROUND_ARG="
if /i "%~1"=="--foreground" set "FOREGROUND_ARG=--foreground"

set "STARTED=0"
set "FAILED=0"

for %%F in ("%SCRIPT_DIR%.env" "%SCRIPT_DIR%.env.*") do (
    if exist "%%~F" (
        set "BASE=%%~nxF"
        if not "!BASE!"==".env.example" call :start_one "%%~F"
    )
)

echo ----
echo [INFO] Started: !STARTED!, Failed: !FAILED!
if "!FAILED!"=="0" exit /b 0
exit /b 1

:start_one
set "BASE=%~nx1"
set "INSTANCE="
if /i not "!BASE!"==".env" set "INSTANCE=!BASE:.env.=!"
set "DISP=default"
if defined INSTANCE set "DISP=!INSTANCE!"

echo ==^> Starting instance: !DISP! ^(config: !BASE!^)
if defined INSTANCE (
    call "%SCRIPT_DIR%start-http.bat" "!INSTANCE!" %FOREGROUND_ARG%
) else (
    call "%SCRIPT_DIR%start-http.bat" %FOREGROUND_ARG%
)
if errorlevel 1 (
    echo [ERROR] Failed to start !DISP! 1>&2
    set /a FAILED+=1
) else (
    set /a STARTED+=1
)
exit /b 0

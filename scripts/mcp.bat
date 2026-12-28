@echo off
setlocal EnableExtensions EnableDelayedExpansion
rem universal-db-mcp unified launcher (Windows).
rem
rem Usage: mcp.bat <command> [args]
rem
rem Commands:
rem   start [instance] [-f|--foreground] [-a|--all]   Start HTTP mode in background (default instance if omitted)
rem   stop  [instance] [-a|--all]                       Stop background HTTP instance(s)
rem   stdio [instance] [binary flags]          Start stdio mode (for MCP client "command")
rem   add   <instance> [-i|--interactive]      Create scripts\.env.<instance> from template
rem
rem Run with no arguments (or -h/--help) to print this usage.

set "SCRIPT_DIR=%~dp0"
set "ROOT_DIR=%SCRIPT_DIR%.."
set "EXE=%ROOT_DIR%\bin\universal-db-mcp.exe"
if defined UNIVERSAL_DB_MCP_BIN set "EXE=%UNIVERSAL_DB_MCP_BIN%"

set "SUB=%~1"
if not defined SUB goto :usage
if /i "%SUB%"=="-h" goto :usage
if /i "%SUB%"=="--help" goto :usage
if /i "%SUB%"=="help" goto :usage
shift

if /i "%SUB%"=="start" goto :cmd_start
if /i "%SUB%"=="stop" goto :cmd_stop
if /i "%SUB%"=="stdio" goto :cmd_stdio
if /i "%SUB%"=="add" goto :cmd_add

echo [ERROR] Unknown command: %SUB%
echo.
goto :usage_error

rem ---------------------------------------------------------------- usage
:usage
call :print_usage
exit /b 0
:usage_error
call :print_usage
exit /b 1

:print_usage
echo universal-db-mcp launcher
echo.
echo Usage: mcp.bat ^<command^> [args]
echo.
echo Commands:
echo   start [instance] [-f^|--foreground] [-a^|--all]   Start HTTP mode in background (default instance if omitted)
echo   stop  [instance] [-a^|--all]                     Stop background HTTP instance^(s^)
echo   stdio [instance] [binary flags]             Start stdio mode ^(for MCP client "command"^)
echo   add   ^<instance^> [-i^|--interactive]        Create scripts\.env.^<instance^> from template
echo.
echo Notes:
echo   - Config files live in scripts\: .env ^(default^) and .env.^<name^> ^(named instance^).
echo   - Named instance reads only .env.^<name^> and errors if missing; default falls back to .env.example.
echo   - Each HTTP instance needs its own DB_HTTP_ADDR port in its config.
echo   - start -a/--all starts .env and every .env.^<name^> ^(excluding .env.example^); same for stop -a/--all.
echo   - add copies the template and auto-assigns a free HTTP port; -i prompts for all settings.
echo   - Extra flags ^(e.g. --addr 127.0.0.1:18766^) are passed through to the binary.
exit /b 0

rem ---------------------------------------------------------------- start
:cmd_start
set "INSTANCE="
set "FOREGROUND="
set "ALL="
set "PAYLOAD="
:start_parse
if "%~1"=="" goto :start_parsed
if /i "%~1"=="--foreground" goto :start_set_fg
if /i "%~1"=="-f" goto :start_set_fg
if /i "%~1"=="--all" goto :start_set_all
if /i "%~1"=="-a" goto :start_set_all
goto :start_after_opts
:start_set_fg
if not defined FOREGROUND set "FOREGROUND=1"
shift
goto :start_parse
:start_set_all
set "ALL=1"
shift
goto :start_parse
:start_after_opts
echo %~1 | findstr /b /c:"-" >nul
if errorlevel 1 (
    if not defined INSTANCE (
        set "INSTANCE=%~1"
        shift
        goto :start_parse
    )
)
set "PAYLOAD=!PAYLOAD! %1"
shift
goto :start_parse
:start_parsed

call :check_bin || exit /b 1

if defined ALL goto :start_all
call :start_one "!INSTANCE!"
exit /b !ERRORLEVEL!

:start_all
set "STARTED=0"
set "FAILED=0"
for %%F in ("%SCRIPT_DIR%.env" "%SCRIPT_DIR%.env.*") do (
    if exist "%%~F" (
        set "BASE=%%~nxF"
        if not "!BASE!"==".env.example" (
            set "INST="
            if /i not "!BASE!"==".env" set "INST=!BASE:.env.=!"
            set "DISP=default"
            if defined INST set "DISP=!INST!"
            echo ==^> Starting instance: !DISP! ^(config: !BASE!^)
            call :start_one "!INST!"
            if errorlevel 1 (
                echo [ERROR] Failed to start !DISP! 1>&2
                set /a FAILED+=1
            ) else (
                set /a STARTED+=1
            )
        )
    )
)
echo ----
echo [INFO] Started: !STARTED!, Failed: !FAILED!
if "!FAILED!"=="0" exit /b 0
exit /b 1

rem :start_one INST   Start a single HTTP instance (INST may be empty = default instance)
:start_one
set "INST=%~1"
if defined INST (
    set "ENV_CANDIDATE=%SCRIPT_DIR%.env.!INST!"
    set "LOG_FILE=%SCRIPT_DIR%universal-db-mcp-!INST!.log"
) else (
    set "ENV_CANDIDATE=%SCRIPT_DIR%.env"
    set "LOG_FILE=%SCRIPT_DIR%universal-db-mcp.log"
)

set "ENV_FILE="
if exist "!ENV_CANDIDATE!" set "ENV_FILE=!ENV_CANDIDATE!"
rem Named instance must have its own .env.<name>; do NOT fall back to .env.example.
if not defined ENV_FILE if not defined INST if exist "%SCRIPT_DIR%.env.example" set "ENV_FILE=%SCRIPT_DIR%.env.example"
if not defined ENV_FILE (
    if defined INST (
        echo [ERROR] Config "!ENV_CANDIDATE!" not found. Create it: mcp.bat add !INST! 1>&2
    ) else (
        echo [ERROR] Neither "%SCRIPT_DIR%.env" nor ".env.example" was found. Create one: mcp.bat add ^<name^> 1>&2
    )
    exit /b 1
)

echo [INFO] Config file: !ENV_FILE!
if defined FOREGROUND (
    echo [INFO] Starting HTTP mode in foreground
    "%EXE%" --transport http --env-file "!ENV_FILE!" !PAYLOAD!
    exit /b !ERRORLEVEL!
)
echo [INFO] Starting HTTP mode in background, log: !LOG_FILE!
"%EXE%" --transport http --background --env-file "!ENV_FILE!" --log-file "!LOG_FILE!" !PAYLOAD!
exit /b !ERRORLEVEL!

rem ---------------------------------------------------------------- stop
:cmd_stop
set "INSTANCE="
set "ALL="
:stop_parse
if "%~1"=="" goto :stop_parsed
if /i "%~1"=="--all" (
    set "ALL=1"
    shift
    goto :stop_parse
)
if /i "%~1"=="-a" (
    set "ALL=1"
    shift
    goto :stop_parse
)
if not defined INSTANCE (
    set "INSTANCE=%~1"
    shift
    goto :stop_parse
)
echo [ERROR] Unexpected argument: %~1
exit /b 1
:stop_parsed

if defined ALL goto :stop_all
call :stop_one "!INSTANCE!"
exit /b !ERRORLEVEL!

:stop_all
set "STOPPED=0"
set "FAILED=0"
for %%F in ("%SCRIPT_DIR%universal-db-mcp*.pid") do (
    if exist "%%~F" (
        set "BASE=%%~nxF"
        set "INST="
        if not "!BASE!"=="universal-db-mcp.pid" (
            set "INST=!BASE:universal-db-mcp-=!"
            set "INST=!INST:.pid=!"
        )
        set "DISP=default"
        if defined INST set "DISP=!INST!"
        echo ==^> Stopping instance: !DISP!
        call :stop_one "!INST!"
        if errorlevel 1 (
            echo [ERROR] Failed to stop !DISP! 1>&2
            set /a FAILED+=1
        ) else (
            set /a STOPPED+=1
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

rem :stop_one INST   Stop one instance (INST may be empty = default instance)
:stop_one
set "INST=%~1"
if defined INST (
    set "PID_FILE=%SCRIPT_DIR%universal-db-mcp-!INST!.pid"
) else (
    set "PID_FILE=%SCRIPT_DIR%universal-db-mcp.pid"
)

if exist "!PID_FILE!" (
    set "PID="
    for /f "usebackq tokens=1" %%a in ("!PID_FILE!") do if not defined PID set "PID=%%a"
    if defined PID (
        taskkill /F /PID !PID! >nul 2>&1
        echo [INFO] Stopped universal-db-mcp ^(pid=!PID!^)
        del /f /q "!PID_FILE!" >nul 2>&1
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

rem ---------------------------------------------------------------- stdio
:cmd_stdio
set "INSTANCE="
set "PAYLOAD="
:stdio_parse
if "%~1"=="" goto :stdio_parsed
echo %~1 | findstr /b /c:"-" >nul
if errorlevel 1 (
    if not defined INSTANCE (
        set "INSTANCE=%~1"
        shift
        goto :stdio_parse
    )
)
set "PAYLOAD=!PAYLOAD! %1"
shift
goto :stdio_parse
:stdio_parsed

call :check_bin || exit /b 1

if defined INSTANCE (
    set "ENV_CANDIDATE=%SCRIPT_DIR%.env.!INSTANCE!"
) else (
    set "ENV_CANDIDATE=%SCRIPT_DIR%.env"
)

set "ENV_FILE="
if exist "!ENV_CANDIDATE!" set "ENV_FILE=!ENV_CANDIDATE!"
if not defined ENV_FILE if not defined INSTANCE if exist "%SCRIPT_DIR%.env.example" set "ENV_FILE=%SCRIPT_DIR%.env.example"
if not defined ENV_FILE (
    if defined INSTANCE (
        echo [ERROR] Config "!ENV_CANDIDATE!" not found. Create it: mcp.bat add !INSTANCE! 1>&2
    ) else (
        echo [ERROR] Neither "%SCRIPT_DIR%.env" nor ".env.example" was found. Create one: mcp.bat add ^<name^> 1>&2
    )
    exit /b 1
)

"%EXE%" --transport stdio --env-file "!ENV_FILE!" !PAYLOAD!
exit /b !ERRORLEVEL!

rem ---------------------------------------------------------------- add
rem Create scripts\.env.<instance> from .env.example (pure batch, no PowerShell).
rem Default: copy template and auto-assign a free HTTP port (scans existing .env* DB_HTTP_ADDR
rem and currently listening ports, starting at 18765). With -i: prompt for each setting.
:cmd_add
set "ADD_INSTANCE="
set "ADD_INTERACTIVE=0"
:add_parse
if "%~1"=="" goto :add_parsed
if /i "%~1"=="-i" goto :add_set_i
if /i "%~1"=="--interactive" goto :add_set_i
goto :add_after_opts
:add_set_i
set "ADD_INTERACTIVE=1"
shift
goto :add_parse
:add_after_opts
if defined ADD_INSTANCE (
    echo [ERROR] Unexpected argument: %~1
    echo Usage: mcp.bat add ^<instance^> [-i^|--interactive]
    exit /b 1
)
set "ADD_INSTANCE=%~1"
shift
goto :add_parse
:add_parsed

if not defined ADD_INSTANCE (
    echo [ERROR] Instance name is required.
    echo Usage: mcp.bat add ^<instance^> [-i^|--interactive]
    exit /b 1
)

set "ADD_TEMPLATE=%SCRIPT_DIR%.env.example"
set "ADD_TARGET=%SCRIPT_DIR%.env.!ADD_INSTANCE!"
if not exist "!ADD_TEMPLATE!" (
    echo [ERROR] Template "!ADD_TEMPLATE!" not found.
    exit /b 1
)
if exist "!ADD_TARGET!" (
    echo [ERROR] "!ADD_TARGET!" already exists. Remove it first or choose another instance name.
    exit /b 1
)

rem Find a free HTTP address (127.0.0.1:18765-18864) not used by existing .env* nor listened on.
set "FREE_ADDR="
call :find_free_addr
if not defined FREE_ADDR (
    echo [ERROR] Could not find a free HTTP address in 127.0.0.1:18765-18864.
    exit /b 1
)

rem Defaults (non-interactive): keep template values; set auto HTTP addr.
set "ADD_DB_TYPE=dm"
set "ADD_DB_HOST=127.0.0.1"
set "ADD_DB_PORT="
set "ADD_DB_USER=SYSDBA"
set "ADD_DB_PASSWORD="
set "ADD_DB_SCHEMA="
set "ADD_HTTP_ADDR=!FREE_ADDR!"
set "ADD_HTTP_TOKEN=change_me_token"
set "ADD_READ_ONLY=false"
set "ADD_SET_DB_TYPE="
set "ADD_SET_DB_HOST="
set "ADD_SET_DB_PORT="
set "ADD_SET_DB_USER="
set "ADD_SET_DB_PASSWORD="
set "ADD_SET_DB_SCHEMA="
set "ADD_SET_HTTP_TOKEN="
set "ADD_SET_READ_ONLY="

if "!ADD_INTERACTIVE!"=="1" (
    echo Configuring new environment: .env.!ADD_INSTANCE!
    echo Press Enter to accept the default value shown in brackets.
    set "TMP="
    set /p "TMP=DB_TYPE (dm/mysql/postgres/oracle/sqlite) [dm]: "
    if defined TMP (set "ADD_DB_TYPE=!TMP!" & set "ADD_SET_DB_TYPE=1")
    set "TMP="
    set /p "TMP=DB_HOST [127.0.0.1]: "
    if defined TMP (set "ADD_DB_HOST=!TMP!" & set "ADD_SET_DB_HOST=1")
    set "TMP="
    set /p "TMP=DB_PORT (empty = default for DB_TYPE) []: "
    if defined TMP (set "ADD_DB_PORT=!TMP!" & set "ADD_SET_DB_PORT=1")
    set "TMP="
    set /p "TMP=DB_USER [SYSDBA]: "
    if defined TMP (set "ADD_DB_USER=!TMP!" & set "ADD_SET_DB_USER=1")
    set "TMP="
    set /p "TMP=DB_PASSWORD []: "
    if defined TMP (set "ADD_DB_PASSWORD=!TMP!" & set "ADD_SET_DB_PASSWORD=1")
    set "TMP="
    set /p "TMP=DB_SCHEMA (or database name) []: "
    if defined TMP (set "ADD_DB_SCHEMA=!TMP!" & set "ADD_SET_DB_SCHEMA=1")
    set "TMP="
    set /p "TMP=DB_HTTP_ADDR [!ADD_HTTP_ADDR!]: "
    if defined TMP set "ADD_HTTP_ADDR=!TMP!"
    set "TMP="
    set /p "TMP=DB_HTTP_TOKEN [change_me_token]: "
    if defined TMP (set "ADD_HTTP_TOKEN=!TMP!" & set "ADD_SET_HTTP_TOKEN=1")
    set "TMP="
    set /p "TMP=DB_READ_ONLY (true/false) [false]: "
    if defined TMP (set "ADD_READ_ONLY=!TMP!" & set "ADD_SET_READ_ONLY=1")
)

copy /y "!ADD_TEMPLATE!" "!ADD_TARGET!" >nul
if errorlevel 1 (
    echo [ERROR] Failed to copy template to "!ADD_TARGET!".
    exit /b 1
)

rem Always set DB_HTTP_ADDR; other keys only when provided (interactive) so template defaults remain.
call :set_env_key "!ADD_TARGET!" "DB_HTTP_ADDR" "!ADD_HTTP_ADDR!"
if defined ADD_SET_DB_TYPE call :set_env_key "!ADD_TARGET!" "DB_TYPE" "!ADD_DB_TYPE!"
if defined ADD_SET_DB_HOST call :set_env_key "!ADD_TARGET!" "DB_HOST" "!ADD_DB_HOST!"
if defined ADD_SET_DB_PORT call :set_env_key "!ADD_TARGET!" "DB_PORT" "!ADD_DB_PORT!"
if defined ADD_SET_DB_USER call :set_env_key "!ADD_TARGET!" "DB_USER" "!ADD_DB_USER!"
if defined ADD_SET_DB_PASSWORD call :set_env_key "!ADD_TARGET!" "DB_PASSWORD" "!ADD_DB_PASSWORD!"
if defined ADD_SET_DB_SCHEMA call :set_env_key "!ADD_TARGET!" "DB_SCHEMA" "!ADD_DB_SCHEMA!"
if defined ADD_SET_HTTP_TOKEN call :set_env_key "!ADD_TARGET!" "DB_HTTP_TOKEN" "!ADD_HTTP_TOKEN!"
if defined ADD_SET_READ_ONLY call :set_env_key "!ADD_TARGET!" "DB_READ_ONLY" "!ADD_READ_ONLY!"

echo [INFO] Created !ADD_TARGET!
echo [INFO] DB_HTTP_ADDR=!ADD_HTTP_ADDR!
if not "!ADD_INTERACTIVE!"=="1" (
    echo [TIP] Edit !ADD_TARGET! to set DB_TYPE/DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_SCHEMA ^(or rerun with -i^).
)
echo [TIP] Start it: scripts\mcp.bat start !ADD_INSTANCE!
exit /b 0

rem :find_free_addr -> sets FREE_ADDR to first unused 127.0.0.1:<port> in 18765..18864
:find_free_addr
set "FREE_ADDR="
for /l %%P in (18765,1,18864) do (
    if not defined FREE_ADDR (
        set "CAND_PORT=%%P"
        set "CAND_ADDR=127.0.0.1:%%P"
        call :is_addr_used
        if not errorlevel 1 set "FREE_ADDR=!CAND_ADDR!"
    )
)
exit /b 0

rem :is_addr_used -> errorlevel 1 when CAND_ADDR is already used by .env* or listening.
:is_addr_used
for %%F in ("%SCRIPT_DIR%.env" "%SCRIPT_DIR%.env.*") do (
    if exist "%%~F" if not "%%~nxF"==".env.example" (
        findstr /i /c:"DB_HTTP_ADDR=!CAND_ADDR!" "%%~F" >nul 2>&1 && exit /b 1
    )
)
rem Check currently listening ports (netstat line like: TCP  127.0.0.1:18765  0.0.0.0:0  LISTENING  1234)
netstat -an 2>nul | findstr /i "LISTENING" | findstr /c:":!CAND_PORT! " >nul 2>&1 && exit /b 1
exit /b 0

rem :set_env_key FILE KEY VALUE -> replace or append "KEY=VALUE" line in FILE (keeps other lines as-is)
:set_env_key
set "SK_FILE=%~1"
set "SK_KEY=%~2"
set "SK_VAL=%~3"
set "SK_TMP=%~1.tmp"
findstr /v /b /i /c:"!SK_KEY!=" "!SK_FILE!" > "!SK_TMP!"
>>"!SK_TMP!" echo !SK_KEY!=!SK_VAL!
move /y "!SK_TMP!" "!SK_FILE!" >nul
exit /b 0

rem ---------------------------------------------------------------- helpers
:check_bin
if exist "%EXE%" exit /b 0
echo [ERROR] Not found binary "%EXE%". 1>&2
echo         Download the platform package from GitHub Releases ^(keep bin/ and scripts/ folder layout^) 1>&2
echo         or build it first: go build -o bin\universal-db-mcp.exe ./cmd\universal-db-mcp 1>&2
echo         You can also set UNIVERSAL_DB_MCP_BIN to an explicit binary path. 1>&2
exit /b 1

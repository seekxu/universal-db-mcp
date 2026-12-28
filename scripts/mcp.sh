#!/usr/bin/env bash
# universal-db-mcp unified launcher (Linux / macOS).
#
# Usage: bash mcp.sh <command> [args]
#
# Commands:
#   start [instance] [-f|--foreground] [-a|--all]   Start HTTP mode in background (default instance if omitted)
#   stop  [instance] [-a|--all]                     Stop background HTTP instance(s)
#   info  [instance] [-a|--all]                     Show DB type, endpoint and MCP client config
#   stdio [instance] [binary flags]           Start stdio mode (for MCP client "command")
#   add   <instance> [-i|--interactive]       Create scripts/.env.<instance> from template
#
# Run with no arguments (or -h/--help) to print this usage.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
EXE="$ROOT_DIR/bin/universal-db-mcp"
[ -x "$EXE" ] || EXE="$ROOT_DIR/bin/universal-db-mcp.exe"
if [ -n "${UNIVERSAL_DB_MCP_BIN:-}" ]; then
    EXE="$UNIVERSAL_DB_MCP_BIN"
fi

print_usage() {
    cat <<'EOF'
universal-db-mcp launcher

Usage: bash mcp.sh <command> [args]

Commands:
  start [instance] [-f|--foreground] [-a|--all]   Start HTTP mode in background (default instance if omitted)
  stop  [instance] [-a|--all]                     Stop background HTTP instance(s)
  info  [instance] [-a|--all]                     Show DB type, endpoint and MCP client config
  stdio [instance] [binary flags]           Start stdio mode (for MCP client "command")
  add   <instance> [-i|--interactive]       Create scripts/.env.<instance> from template

Notes:
  - Config files live in scripts/: .env (default) and .env.<name> (named instance).
  - Named instance reads only .env.<name> and errors if missing; default falls back to .env.example.
  - Each HTTP instance needs its own DB_HTTP_ADDR port in its config.
  - start -a/--all starts .env and every .env.<name> (excluding .env.example); same for stop -a/--all.
  - add copies the template and auto-assigns a free HTTP port; -i/--interactive prompts for all settings.
  - Extra flags (e.g. --addr 127.0.0.1:18766) are passed through to the binary.
EOF
}

check_bin() {
    if [ ! -x "$EXE" ]; then
        echo "[ERROR] 未找到可执行文件 $EXE" >&2
        echo "        请从 GitHub Releases 下载对应平台包（保持 bin/ 与 scripts/ 目录结构）," >&2
        echo "        或先自行构建: go build -o bin/universal-db-mcp ./cmd/universal-db-mcp" >&2
        echo "        也可通过环境变量 UNIVERSAL_DB_MCP_BIN 指定二进制路径。" >&2
        exit 1
    fi
}

# resolve_env_file INSTANCE -> prints env file path, exits on error
resolve_env_file() {
    local inst="$1" cand
    if [ -n "$inst" ]; then
        cand="$SCRIPT_DIR/.env.$inst"
        if [ ! -f "$cand" ]; then
            echo "[ERROR] 未找到 $cand，请先创建: bash mcp.sh add $inst" >&2
            exit 1
        fi
        echo "$cand"
    elif [ -f "$SCRIPT_DIR/.env" ]; then
        echo "$SCRIPT_DIR/.env"
    elif [ -f "$SCRIPT_DIR/.env.example" ]; then
        echo "$SCRIPT_DIR/.env.example"
    else
        echo "[ERROR] 未找到 $SCRIPT_DIR/.env 或 .env.example，请先创建: bash mcp.sh add <name>" >&2
        exit 1
    fi
}

start_one() {
    local inst="$1" env_file log_file
    env_file="$(resolve_env_file "$inst")"
    if [ -n "$inst" ]; then
        log_file="$SCRIPT_DIR/universal-db-mcp-$inst.log"
    else
        log_file="$SCRIPT_DIR/universal-db-mcp.log"
    fi
    echo "[INFO] 使用配置文件: $env_file"
    if [ "$FOREGROUND" = "1" ]; then
        echo "[INFO] 启动 HTTP 模式（前台）"
        "$EXE" --transport http --env-file "$env_file" "${EXTRA[@]}"
        return $?
    fi
    echo "[INFO] 后台启动 HTTP 模式，日志: $log_file"
    "$EXE" --transport http --background --env-file "$env_file" --log-file "$log_file" "${EXTRA[@]}"
}

# kill_pid PID: 停止进程。Git Bash/MSYS 下对 Windows 原生进程需用 taskkill。
# 返回 0 表示已尝试停止（进程可能原本就不存在）。
is_msys() {
    case "$(uname -s 2>/dev/null || true)" in
        MINGW*|MSYS*|CYGWIN*) return 0 ;;
        *) return 1 ;;
    esac
}

kill_pid() {
    local pid="$1"
    if is_msys; then
        taskkill //F //PID "$pid" >/dev/null 2>&1 || true
    else
        kill "$pid" 2>/dev/null || true
    fi
}

stop_one() {
    local inst="$1" pid_file pid pids
    if [ -n "$inst" ]; then
        pid_file="$SCRIPT_DIR/universal-db-mcp-$inst.pid"
    else
        pid_file="$SCRIPT_DIR/universal-db-mcp.pid"
    fi
    if [ -f "$pid_file" ]; then
        pid="$(cat "$pid_file" 2>/dev/null | tr -d '[:space:]')"
        if [ -n "$pid" ]; then
            if is_msys; then
                # Git Bash 的 kill -0 对 Windows 原生进程不可靠，直接 taskkill。
                kill_pid "$pid"
                echo "[INFO] 已停止 universal-db-mcp (pid=$pid)"
            elif kill -0 "$pid" 2>/dev/null; then
                kill_pid "$pid"
                echo "[INFO] 已停止 universal-db-mcp (pid=$pid)"
            fi
        fi
        rm -f "$pid_file"
        return 0
    fi
    if is_msys; then
        pids="$(powershell -NoProfile -Command "Get-CimInstance Win32_Process -Filter \"name='universal-db-mcp.exe'\" | Where-Object { \$_.CommandLine -like '*--transport http*' } | Select-Object -ExpandProperty ProcessId" 2>/dev/null | tr -d '\r' || true)"
        if [ -n "$pids" ]; then
            for p in $pids; do kill_pid "$p"; done
            echo "[INFO] 已停止 universal-db-mcp ($(echo $pids))"
        fi
        return 0
    fi
    pids="$(pgrep -f "universal-db-mcp.*--transport http" 2>/dev/null || true)"
    if [ -n "$pids" ]; then
        for p in $pids; do kill_pid "$p"; done
        echo "[INFO] 已停止 universal-db-mcp ($pids)"
    fi
    return 0
}

cmd_start() {
    local inst="" all=0
    FOREGROUND=0
    EXTRA=()
    while [ $# -gt 0 ]; do
        case "$1" in
            -f|--foreground) FOREGROUND=1 ;;
            -a|--all) all=1 ;;
            -*) EXTRA+=("$1") ;;
            *)
                if [ -z "$inst" ]; then
                    inst="$1"
                else
                    EXTRA+=("$1")
                fi
                ;;
        esac
        shift
    done
    check_bin

    if [ "$all" = "1" ]; then
        local started=0 failed=0 f base n
        for f in "$SCRIPT_DIR"/.env "$SCRIPT_DIR"/.env.*; do
            [ -f "$f" ] || continue
            base="$(basename "$f")"
            [ "$base" = ".env.example" ] && continue
            n=""
            if [ "$base" != ".env" ]; then
                n="${base#.env.}"
                [ -z "$n" ] && continue
            fi
            echo "==> 启动实例: ${n:-default} (配置: $base)"
            if start_one "$n"; then
                started=$((started + 1))
            else
                echo "[ERROR] 启动失败: ${n:-default}" >&2
                failed=$((failed + 1))
            fi
        done
        echo "----"
        echo "[INFO] Started: $started, Failed: $failed"
        [ "$failed" -eq 0 ]
        return $?
    fi
    start_one "$inst"
}

cmd_stop() {
    local inst="" all=0
    while [ $# -gt 0 ]; do
        case "$1" in
            -a|--all) all=1 ;;
            -*) echo "[ERROR] 未知参数: $1" >&2; exit 1 ;;
            *)
                if [ -z "$inst" ]; then
                    inst="$1"
                else
                    echo "[ERROR] 未知参数: $1" >&2
                    exit 1
                fi
                ;;
        esac
        shift
    done

    if [ "$all" = "1" ]; then
        local stopped=0 failed=0 pidfile base n
        for pidfile in "$SCRIPT_DIR"/universal-db-mcp*.pid; do
            [ -f "$pidfile" ] || continue
            base="$(basename "$pidfile")"
            n=""
            case "$base" in
                universal-db-mcp.pid) n="" ;;
                universal-db-mcp-*.pid)
                    n="${base#universal-db-mcp-}"
                    n="${n%.pid}"
                    ;;
                *) continue ;;
            esac
            echo "==> 停止实例: ${n:-default}"
            if stop_one "$n"; then
                stopped=$((stopped + 1))
            else
                failed=$((failed + 1))
            fi
        done
        if [ "$stopped" -eq 0 ] && [ "$failed" -eq 0 ]; then
            echo "[INFO] 没有找到运行中的实例（未发现 *.pid 文件）"
        else
            echo "----"
            echo "[INFO] Stopped: $stopped, Failed: $failed"
        fi
        [ "$failed" -eq 0 ]
        return $?
    fi
    stop_one "$inst"
}

cmd_stdio() {
    local inst=""
    EXTRA=()
    while [ $# -gt 0 ]; do
        case "$1" in
            -*) EXTRA+=("$1") ;;
            *)
                if [ -z "$inst" ]; then
                    inst="$1"
                else
                    EXTRA+=("$1")
                fi
                ;;
        esac
        shift
    done
    check_bin
    local env_file
    env_file="$(resolve_env_file "$inst")"
    exec "$EXE" --transport stdio --env-file "$env_file" "${EXTRA[@]}"
}

cmd_info() {
    local inst="" all=0
    while [ $# -gt 0 ]; do
        case "$1" in
            -a|--all) all=1 ;;
            -*) echo "[ERROR] 未知选项: $1" >&2; exit 1 ;;
            *)
                if [ -n "$inst" ]; then
                    echo "[ERROR] 多余参数: $1" >&2
                    exit 1
                fi
                inst="$1"
                ;;
        esac
        shift
    done

    if [ "$all" = "1" ]; then
        local f base n
        if [ -f "$SCRIPT_DIR/.env" ]; then
            echo "==> 实例: default"
            info_one ""
            echo
        fi
        for f in "$SCRIPT_DIR"/.env.*; do
            [ -f "$f" ] || continue
            base="$(basename "$f")"
            [ "$base" = ".env.example" ] && continue
            n="${base#.env.}"
            [ -z "$n" ] && continue
            echo "==> 实例: $n"
            info_one "$n"
            echo
        done
        return 0
    fi
    info_one "$inst"
}

# info_one INSTANCE: print config summary and MCP client config snippets
info_one() {
    local inst="$1" env_file line
    env_file="$(resolve_env_file "$inst")"

    # Read the few keys needed (last value wins, quotes/CR stripped).
    local db_type="" db_host="" db_port="" db_schema="" http_addr="" http_token="" read_only=""
    local key val
    while IFS= read -r line || [ -n "$line" ]; do
        line="${line%$'\r'}"
        case "$line" in
            ''|'#'*) continue ;;
        esac
        [ "${line#*=}" = "$line" ] && continue
        key="${line%%=*}"
        val="${line#*=}"
        key="${key#"${key%%[![:space:]]*}"}"
        key="${key%"${key##*[![:space:]]}"}"
        val="${val#"${val%%[![:space:]]*}"}"
        val="${val%"${val##*[![:space:]]}"}"
        case "$val" in
            \"*\") val="${val#\"}"; val="${val%\"}" ;;
        esac
        case "$key" in
            DB_TYPE) db_type="$val" ;;
            DB_HOST) db_host="$val" ;;
            DB_PORT) db_port="$val" ;;
            DB_SCHEMA) db_schema="$val" ;;
            DB_HTTP_ADDR) http_addr="$val" ;;
            DB_HTTP_TOKEN) http_token="$val" ;;
            DB_READ_ONLY) read_only="$val" ;;
            DB_PASSWORD) ;;
        esac
    done < "$env_file"

    [ -z "$db_type" ] && db_type="dm"
    case "$(printf '%s' "$db_type" | tr '[:upper:]' '[:lower:]')" in
        dameng) db_type="dm" ;;
        postgresql) db_type="postgres" ;;
        ora|orcl) db_type="oracle" ;;
        sqlite3) db_type="sqlite" ;;
        *) db_type="$(printf '%s' "$db_type" | tr '[:upper:]' '[:lower:]')" ;;
    esac
    [ -z "$http_addr" ] && http_addr="127.0.0.1:18765"
    [ -z "$read_only" ] && read_only="false"

    local display="${inst:-default}"
    local stdio_args='"stdio"'
    [ -n "$inst" ] && stdio_args="\"stdio\", \"$inst\""
    local root_esc
    root_esc="$(printf '%s' "$ROOT_DIR" | sed 's/ /%20/g')"

    echo "[INFO] Instance: $display"
    echo "[INFO] Config file: $env_file"
    echo "[INFO] DB_TYPE: $db_type"
    echo "[INFO] DB_HOST: $db_host"
    if [ "$db_type" = "sqlite" ]; then
        echo "[INFO] DB_PORT: -"
        echo "[INFO] DB_SCHEMA: -"
    else
        echo "[INFO] DB_PORT: $db_port"
        echo "[INFO] DB_SCHEMA: $db_schema"
    fi
    echo "[INFO] DB_READ_ONLY: $read_only"
    echo "[INFO] HTTP_ADDR: $http_addr"
    echo "[INFO] HTTP_PATH: /mcp"
    if [ -n "$http_token" ]; then
        echo "[INFO] DB_HTTP_TOKEN: set"
    else
        echo "[INFO] DB_HTTP_TOKEN: (not set)"
    fi

    local tip_inst=""
    [ -n "$inst" ] && tip_inst=" $inst"
    cat <<EOF

=== MCP client config: stdio ===
{
  "mcpServers": {
    "$display": {
      "command": "$root_esc/scripts/mcp.sh",
      "args": [$stdio_args]
    }
  }
}

=== MCP client config: HTTP ===
{
  "mcpServers": {
    "${display}_http": {
      "type": "http",
      "url": "http://$http_addr/mcp"
EOF
    if [ -n "$http_token" ]; then
        echo "      ,\"headers\": { \"Authorization\": \"Bearer $http_token\" }"
    fi
    cat <<EOF
    }
  }
}

Tip: start HTTP first: bash mcp.sh start$tip_inst
EOF
}

cmd_add() {
    local inst="" interactive=0
    while [ $# -gt 0 ]; do
        case "$1" in
            -i|--interactive) interactive=1 ;;
            -*) echo "[ERROR] 未知选项: $1" >&2; exit 1 ;;
            *)
                if [ -n "$inst" ]; then
                    echo "[ERROR] 多余参数: $1" >&2
                    exit 1
                fi
                inst="$1"
                ;;
        esac
        shift
    done
    if [ -z "$inst" ]; then
        echo "[ERROR] 缺少实例名。用法: bash mcp.sh add <instance> [-i|--interactive]" >&2
        exit 1
    fi
    local template="$SCRIPT_DIR/.env.example"
    local target="$SCRIPT_DIR/.env.$inst"
    if [ ! -f "$template" ]; then
        echo "[ERROR] 未找到模板 $template" >&2
        exit 1
    fi
    if [ -f "$target" ]; then
        echo "[ERROR] $target 已存在，请先删除或换一个实例名" >&2
        exit 1
    fi

    # Collect used DB_HTTP_ADDR from existing .env* files.
    local used=" " f line v cand
    for f in "$SCRIPT_DIR"/.env*; do
        [ -f "$f" ] || continue
        case "$(basename "$f")" in
            .env.example) continue ;;
        esac
        line="$(grep -E '^[[:space:]]*DB_HTTP_ADDR[[:space:]]*=' "$f" 2>/dev/null | tail -1 || true)"
        if [ -n "$line" ]; then
            v="$(printf '%s' "$line" | sed -E 's/^[[:space:]]*DB_HTTP_ADDR[[:space:]]*=[[:space:]]*//' | tr -d '\r' | awk '{print $1}')"
            used="$used$(printf '%s' "$v" | tr '[:upper:]' '[:lower:]') "
        fi
    done

    local free_addr=""
    for p in $(seq 18765 18864); do
        cand="127.0.0.1:$p"
        case "$used" in
            *" $cand "*) continue ;;
        esac
        if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
            exec 3>&- 2>/dev/null || true
            continue
        fi
        free_addr="$cand"; break
    done
    if [ -z "$free_addr" ]; then
        echo "[ERROR] 18765-18864 范围内没有空闲端口可分配" >&2
        exit 1
    fi

    local db_type="dm" db_host="127.0.0.1" db_port="" db_user="SYSDBA" db_password="" db_schema=""
    local http_addr="$free_addr" http_token="change_me_token" read_only="false"

    ask() {
        local prompt="$1" default="$2" answer=""
        read -r -p "$prompt [$default]: " answer || true
        if [ -z "$answer" ]; then echo "$default"; else echo "$answer"; fi
    }

    if [ "$interactive" = "1" ]; then
        echo "配置新环境: .env.$inst（直接回车使用方括号中的默认值）"
        db_type="$(ask "DB_TYPE (dm/mysql/postgres/oracle/sqlite)" "$db_type")"
        db_host="$(ask "DB_HOST" "$db_host")"
        db_port="$(ask "DB_PORT（留空用 DB_TYPE 默认端口）" "")"
        db_user="$(ask "DB_USER" "$db_user")"
        db_password="$(ask "DB_PASSWORD" "$db_password")"
        db_schema="$(ask "DB_SCHEMA（或数据库名）" "$db_schema")"
        http_addr="$(ask "DB_HTTP_ADDR" "$http_addr")"
        http_token="$(ask "DB_HTTP_TOKEN" "$http_token")"
        read_only="$(ask "DB_READ_ONLY (true/false)" "$read_only")"
    fi

    set_env_value() {
        local file="$1" key="$2" val="$3" tmp
        tmp="$(mktemp)"
        awk -v k="$key" -v v="$val" '
            BEGIN { replaced = 0 }
            {
                line = $0
                sub(/\r$/, "", line)
                if (line ~ "^[[:space:]]*" k "[[:space:]]*=") {
                    if (!replaced) { print k "=" v; replaced = 1 }
                    next
                }
                print line
            }
            END { if (!replaced) print k "=" v }
        ' "$file" > "$tmp"
        mv "$tmp" "$file"
    }

    cp "$template" "$target"
    set_env_value "$target" "DB_TYPE" "$db_type"
    set_env_value "$target" "DB_HOST" "$db_host"
    if [ -n "$db_port" ]; then set_env_value "$target" "DB_PORT" "$db_port"; fi
    set_env_value "$target" "DB_USER" "$db_user"
    if [ -n "$db_password" ]; then set_env_value "$target" "DB_PASSWORD" "$db_password"; fi
    if [ -n "$db_schema" ]; then set_env_value "$target" "DB_SCHEMA" "$db_schema"; fi
    set_env_value "$target" "DB_HTTP_ADDR" "$http_addr"
    set_env_value "$target" "DB_HTTP_TOKEN" "$http_token"
    set_env_value "$target" "DB_READ_ONLY" "$read_only"

    echo "[INFO] 已创建 $target"
    echo "[INFO] DB_HTTP_ADDR=$http_addr"
    if [ "$interactive" != "1" ]; then
        echo "[TIP] 编辑 $target 设置数据库参数，或使用 -i 重新交互创建"
    fi
    echo "[TIP] 启动该实例: bash mcp.sh start $inst"
}

if [ $# -eq 0 ]; then
    print_usage
    exit 0
fi

SUB="$1"
shift
SUB_LC="$(printf '%s' "$SUB" | tr '[:upper:]' '[:lower:]')"
case "$SUB_LC" in
    -h|--help|help)
        print_usage
        exit 0
        ;;
    start) cmd_start "$@" ;;
    stop) cmd_stop "$@" ;;
    info) cmd_info "$@" ;;
    stdio) cmd_stdio "$@" ;;
    add) cmd_add "$@" ;;
    *)
        echo "[ERROR] 未知命令: $SUB" >&2
        echo >&2
        print_usage >&2
        exit 1
        ;;
esac

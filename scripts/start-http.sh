#!/usr/bin/env bash
# 启动 universal-db-mcp HTTP 模式（Linux / macOS），默认后台/脱离终端运行。
# 用法：bash start-http.sh [实例名] [--foreground] [其它二进制参数]
#   实例名：可选；默认实例读 scripts/.env，日志/pid 用默认名；
#           命名实例读 scripts/.env.<name>，日志/pid 为 universal-db-mcp-<name>.log/.pid。
#           每个实例需在各自 .env 里配置不同的 DB_HTTP_ADDR 端口。
# 配置来源：
#   - 默认实例（不指定名字）：优先 scripts/.env，其次 scripts/.env.example，最后系统环境变量；
#   - 命名实例：只读 scripts/.env.<name>，不存在则报错（不回退到 .env.example）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
EXE="$ROOT_DIR/bin/universal-db-mcp"
[ -x "$EXE" ] || EXE="$ROOT_DIR/bin/universal-db-mcp.exe"
# 可选：UNIVERSAL_DB_MCP_BIN 指定二进制路径（优先级最高）
if [ -n "${UNIVERSAL_DB_MCP_BIN:-}" ]; then
    EXE="$UNIVERSAL_DB_MCP_BIN"
fi

if [ ! -x "$EXE" ]; then
    echo "[ERROR] 未找到可执行文件 $EXE" >&2
    echo "        请从 GitHub Releases 下载对应平台包（保持 bin/ 与 scripts/ 目录结构）," >&2
    echo "        或先自行构建: go build -o bin/universal-db-mcp ./cmd/universal-db-mcp" >&2
    echo "        也可通过环境变量 UNIVERSAL_DB_MCP_BIN 指定二进制路径。" >&2
    exit 1
fi

INSTANCE=""
FOREGROUND=0
EXTRA=()
for arg in "$@"; do
    case "$arg" in
        --foreground) FOREGROUND=1 ;;
        -*) EXTRA+=("$arg") ;;
        *)
            if [ -z "$INSTANCE" ]; then
                INSTANCE="$arg"
            else
                EXTRA+=("$arg")
            fi
            ;;
    esac
done

if [ -n "$INSTANCE" ]; then
    ENV_CANDIDATE="$SCRIPT_DIR/.env.$INSTANCE"
    LOG_FILE="$SCRIPT_DIR/universal-db-mcp-$INSTANCE.log"
else
    ENV_CANDIDATE="$SCRIPT_DIR/.env"
    LOG_FILE="$SCRIPT_DIR/universal-db-mcp.log"
fi

if [ -n "$INSTANCE" ]; then
    if [ ! -f "$ENV_CANDIDATE" ]; then
        echo "[ERROR] 未找到 $ENV_CANDIDATE，请先复制 .env.example 为 .env.$INSTANCE 并填写数据库参数" >&2
        exit 1
    fi
    ENV_FILE="$ENV_CANDIDATE"
elif [ -f "$ENV_CANDIDATE" ]; then
    ENV_FILE="$ENV_CANDIDATE"
elif [ -f "$SCRIPT_DIR/.env.example" ]; then
    ENV_FILE="$SCRIPT_DIR/.env.example"
else
    echo "[ERROR] 未找到 $SCRIPT_DIR/.env 或 .env.example，请先复制 .env.example 为 .env 并填写数据库参数" >&2
    exit 1
fi

echo "[INFO] 使用配置文件: $ENV_FILE"
if [ "$FOREGROUND" = "1" ]; then
    echo "[INFO] 启动 HTTP 模式（前台）"
    exec "$EXE" --transport http --env-file "$ENV_FILE" "${EXTRA[@]}"
fi

echo "[INFO] 后台启动 HTTP 模式，日志: $LOG_FILE"
exec "$EXE" --transport http --background --env-file "$ENV_FILE" --log-file "$LOG_FILE" "${EXTRA[@]}"

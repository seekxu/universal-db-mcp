#!/usr/bin/env bash
# 启动 universal-db-mcp HTTP 模式（Linux / macOS），默认后台/脱离终端运行。
# 用法：bash start-http.sh [--addr 127.0.0.1:18765] [--foreground]
# 配置来源：优先 scripts/.env，其次 scripts/.env.example，最后系统环境变量。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
EXE="$ROOT_DIR/bin/universal-db-mcp"
[ -x "$EXE" ] || EXE="$ROOT_DIR/bin/universal-db-mcp.exe"

if [ ! -f "$EXE" ]; then
    echo "[ERROR] 未找到 $EXE，请先执行: go build -o bin/universal-db-mcp ./cmd/universal-db-mcp" >&2
    exit 1
fi

if [ -f "$SCRIPT_DIR/.env" ]; then
    ENV_FILE="$SCRIPT_DIR/.env"
elif [ -f "$SCRIPT_DIR/.env.example" ]; then
    ENV_FILE="$SCRIPT_DIR/.env.example"
else
    echo "[ERROR] 未找到 $SCRIPT_DIR/.env 或 .env.example，请先复制 .env.example 为 .env 并填写数据库参数" >&2
    exit 1
fi

LOG_FILE="$SCRIPT_DIR/universal-db-mcp.log"

if [ "${1:-}" = "--foreground" ]; then
    shift
    echo "[INFO] 使用配置文件: $ENV_FILE"
    echo "[INFO] 启动 HTTP 模式（前台）"
    exec "$EXE" --transport http --env-file "$ENV_FILE" "$@"
fi

echo "[INFO] 使用配置文件: $ENV_FILE"
echo "[INFO] 后台启动 HTTP 模式，日志: $LOG_FILE"
exec "$EXE" --transport http --background --env-file "$ENV_FILE" --log-file "$LOG_FILE" "$@"

#!/usr/bin/env bash
# 启动 universal-db-mcp stdio 模式（Linux / macOS，供 MCP 客户端配置 command 调用）
# 用法：bash start-stdio.sh [实例名] [其它二进制参数]
#   实例名：可选；默认实例读 scripts/.env（缺失时回退 .env.example）；
#           命名实例只读 scripts/.env.<name>（不存在则报错，不回退）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
EXE="$ROOT_DIR/bin/universal-db-mcp"
[ -x "$EXE" ] || EXE="$ROOT_DIR/bin/universal-db-mcp.exe"

if [ ! -f "$EXE" ]; then
    echo "[ERROR] 未找到 $EXE，请先执行: go build -o bin/universal-db-mcp ./cmd/universal-db-mcp" >&2
    exit 1
fi

INSTANCE=""
EXTRA=()
for arg in "$@"; do
    case "$arg" in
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
    if [ ! -f "$ENV_CANDIDATE" ]; then
        echo "[ERROR] 未找到 $ENV_CANDIDATE，请先复制 .env.example 为 .env.$INSTANCE 并填写数据库参数" >&2
        exit 1
    fi
    ENV_FILE="$ENV_CANDIDATE"
elif [ -f "$SCRIPT_DIR/.env" ]; then
    ENV_FILE="$SCRIPT_DIR/.env"
elif [ -f "$SCRIPT_DIR/.env.example" ]; then
    ENV_FILE="$SCRIPT_DIR/.env.example"
else
    echo "[ERROR] 未找到 $SCRIPT_DIR/.env 或 .env.example，请先复制 .env.example 为 .env 并填写数据库参数" >&2
    exit 1
fi

exec "$EXE" --env-file "$ENV_FILE" "${EXTRA[@]}"

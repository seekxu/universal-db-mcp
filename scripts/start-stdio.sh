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

exec "$EXE" --transport stdio --env-file "$ENV_FILE" "${EXTRA[@]}"

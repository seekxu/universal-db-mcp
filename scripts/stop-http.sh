#!/usr/bin/env bash
# 停止由 start-http.sh 启动的后台 universal-db-mcp HTTP 服务（Linux / macOS）。
# 用法：bash stop-http.sh [实例名]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTANCE="${1:-}"

if [ -n "$INSTANCE" ]; then
    PID_FILE="$SCRIPT_DIR/universal-db-mcp-$INSTANCE.pid"
else
    PID_FILE="$SCRIPT_DIR/universal-db-mcp.pid"
fi

if [ -f "$PID_FILE" ]; then
    PID="$(cat "$PID_FILE" 2>/dev/null | tr -d '[:space:]')"
    if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
        kill "$PID" 2>/dev/null || true
        echo "[INFO] 已停止 universal-db-mcp (pid=$PID)"
    fi
    rm -f "$PID_FILE"
    exit 0
fi

PIDS="$(pgrep -f "universal-db-mcp.*--transport http" 2>/dev/null || true)"
if [ -n "$PIDS" ]; then
    echo "$PIDS" | xargs -r kill 2>/dev/null || true
    echo "[INFO] 已停止 universal-db-mcp ($PIDS)"
fi
exit 0

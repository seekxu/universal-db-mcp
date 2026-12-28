#!/usr/bin/env bash
# 批量停止所有由 start-http.sh / start-all.sh 启动的后台实例。
# 用法：bash stop-all.sh
# 扫描 scripts/ 下的 universal-db-mcp*.pid，逐个调用 stop-http.sh。
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

stopped=0
failed=0

for pidfile in "$SCRIPT_DIR"/universal-db-mcp*.pid; do
    [ -f "$pidfile" ] || continue
    base="$(basename "$pidfile")"
    # universal-db-mcp.pid -> 默认实例；universal-db-mcp-<name>.pid -> <name>
    instance=""
    case "$base" in
        universal-db-mcp.pid) instance="" ;;
        universal-db-mcp-*.pid)
            instance="${base#universal-db-mcp-}"
            instance="${instance%.pid}"
            ;;
        *) continue ;;
    esac

    echo "==> Stopping instance: ${instance:-default}"
    if bash "$SCRIPT_DIR/stop-http.sh" ${instance:+"$instance"}; then
        stopped=$((stopped + 1))
    else
        echo "[ERROR] Failed to stop ${instance:-default}" >&2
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

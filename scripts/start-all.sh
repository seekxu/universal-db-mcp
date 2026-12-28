#!/usr/bin/env bash
# 批量启动所有环境（scripts/.env 与 scripts/.env.<name>，排除 .env.example）。
# 用法：bash start-all.sh [--foreground]
#   每个环境按其文件名对应的实例名启动（.env -> 默认实例，.env.<name> -> 实例 <name>）。
#   单个实例失败不会中断其余实例；结束后输出汇总。
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FOREGROUND=0
for arg in "$@"; do
    case "$arg" in
        --foreground) FOREGROUND=1 ;;
        *) echo "[ERROR] 未知参数: $arg" >&2; exit 1 ;;
    esac
done

started=0
failed=0
skipped=0
names=()

for f in "$SCRIPT_DIR"/.env "$SCRIPT_DIR"/.env.*; do
    [ -f "$f" ] || continue
    base="$(basename "$f")"
    [ "$base" = ".env.example" ] && continue

    instance=""
    if [ "$base" != ".env" ]; then
        instance="${base#.env.}"
        [ -z "$instance" ] && continue
    fi

    echo "==> Starting instance: ${instance:-default} (config: $base)"
    if [ "$FOREGROUND" = "1" ]; then
        if bash "$SCRIPT_DIR/start-http.sh" ${instance:+"$instance"} --foreground; then
            started=$((started + 1))
        else
            echo "[ERROR] Failed to start ${instance:-default}" >&2
            failed=$((failed + 1))
        fi
    else
        if bash "$SCRIPT_DIR/start-http.sh" ${instance:+"$instance"}; then
            started=$((started + 1))
        else
            echo "[ERROR] Failed to start ${instance:-default}" >&2
            failed=$((failed + 1))
        fi
    fi
    names+=("${instance:-default}")
done

echo "----"
echo "[INFO] Started: $started, Failed: $failed"
if [ "$failed" -gt 0 ]; then
    exit 1
fi
exit 0

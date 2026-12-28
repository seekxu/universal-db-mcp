#!/usr/bin/env bash
# 创建命名环境配置 scripts/.env.<instance>（从 scripts/.env.example 复制）。
# 用法：bash add-env.sh <instance> [-i]
#   <instance>  必填。创建 scripts/.env.<instance>。
#   -i          交互式设置 DB_TYPE / DB_HOST / DB_PORT / DB_USER / DB_PASSWORD / DB_SCHEMA /
#               DB_HTTP_ADDR（默认自动分配空闲端口）/ DB_HTTP_TOKEN / DB_READ_ONLY。
# 不带 -i 时仅复制模板并把 DB_HTTP_ADDR 改为自动分配的空闲端口（从 18765 起扫描已有 .env*）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTANCE=""
INTERACTIVE=0

while [ $# -gt 0 ]; do
    case "$1" in
        -i) INTERACTIVE=1 ;;
        -*) echo "[ERROR] Unknown option: $1" >&2; exit 1 ;;
        *)
            if [ -n "$INSTANCE" ]; then
                echo "[ERROR] Unexpected argument: $1" >&2
                exit 1
            fi
            INSTANCE="$1"
            ;;
    esac
    shift
done

if [ -z "$INSTANCE" ]; then
    echo "[ERROR] 缺少实例名。用法: bash add-env.sh <instance> [-i]" >&2
    exit 1
fi

TEMPLATE="$SCRIPT_DIR/.env.example"
TARGET="$SCRIPT_DIR/.env.$INSTANCE"
if [ ! -f "$TEMPLATE" ]; then
    echo "[ERROR] 未找到模板 $TEMPLATE" >&2
    exit 1
fi
if [ -f "$TARGET" ]; then
    echo "[ERROR] $TARGET 已存在，请先删除或换一个实例名" >&2
    exit 1
fi

# 收集已有 .env / .env.* 中的 DB_HTTP_ADDR
used=" "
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

FREE_ADDR=""
for p in $(seq 18765 18864); do
    cand="127.0.0.1:$p"
    case "$used" in
        *" $cand "*) continue ;;
    esac
    # 跳过系统当前正在监听的端口（可能被其它目录的实例或其它程序占用）
    if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
        exec 3>&- 2>/dev/null || true
        continue
    fi
    FREE_ADDR="$cand"; break
done

if [ -z "$FREE_ADDR" ]; then
    echo "[ERROR] 18765-18864 范围内没有空闲端口可分配" >&2
    exit 1
fi

db_type="dm"
db_host="127.0.0.1"
db_port=""
db_user="SYSDBA"
db_password=""
db_schema=""
http_addr="$FREE_ADDR"
http_token="change_me_token"
read_only="false"

ask() {
    local prompt="$1" default="$2" answer=""
    read -r -p "$prompt [$default]: " answer || true
    if [ -z "$answer" ]; then echo "$default"; else echo "$answer"; fi
}

if [ "$INTERACTIVE" = "1" ]; then
    echo "配置新环境: .env.$INSTANCE（直接回车使用方括号中的默认值）"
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

python_or_sed_set() {
    local file="$1" key="$2" val="$3"
    local tmp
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

cp "$TEMPLATE" "$TARGET"

python_or_sed_set "$TARGET" "DB_TYPE" "$db_type"
python_or_sed_set "$TARGET" "DB_HOST" "$db_host"
if [ -n "$db_port" ]; then python_or_sed_set "$TARGET" "DB_PORT" "$db_port"; fi
python_or_sed_set "$TARGET" "DB_USER" "$db_user"
if [ -n "$db_password" ]; then python_or_sed_set "$TARGET" "DB_PASSWORD" "$db_password"; fi
if [ -n "$db_schema" ]; then python_or_sed_set "$TARGET" "DB_SCHEMA" "$db_schema"; fi
python_or_sed_set "$TARGET" "DB_HTTP_ADDR" "$http_addr"
python_or_sed_set "$TARGET" "DB_HTTP_TOKEN" "$http_token"
python_or_sed_set "$TARGET" "DB_READ_ONLY" "$read_only"

echo "[INFO] 已创建 $TARGET"
echo "[INFO] DB_HTTP_ADDR=$http_addr"
if [ "$INTERACTIVE" != "1" ]; then
    echo "[TIP] 编辑 $TARGET 设置数据库参数，或使用 -i 重新交互创建"
fi
echo "[TIP] 启动该实例: bash start-http.sh $INSTANCE"

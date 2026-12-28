# universal-db-mcp

[English](README.md) | **简体中文**

通用数据库 Model Context Protocol (MCP) 服务器（Go 单二进制应用）。一套工具与安全审计能力，通过配置切换数据库类型：`dm`（达梦）、`mysql`、`postgres`、`oracle`、`sqlite`。

## 快速开始

推荐从 GitHub Releases 下载对应平台的压缩包（Windows / Linux / macOS），解压后即包含 `bin/`（二进制）与 `scripts/`（启动脚本），配置好数据库参数（`scripts/.env`）即可用脚本启动 stdio 或 HTTP 模式。其他方式也可按下文“构建”自行编译。

> **使用脚本的前提**：脚本按相对目录结构查找二进制（`scripts/` 的上一级 `bin/` 目录下的 `universal-db-mcp.exe` / `universal-db-mcp`）。如果使用提供的脚本，请下载对应平台的 Release 包并保持目录结构：
>
> ```
> <任意目录>/
> ├── bin/universal-db-mcp.exe    （Linux/macOS 为 bin/universal-db-mcp）
> └── scripts/（mcp.bat / mcp.sh 统一入口与 .env.example）
> ```
>
> 如果只拿到二进制、不保留该目录结构，脚本会找不到二进制；此时请跳过脚本，**直接使用二进制并自行通过环境变量或 `--env-file` 配置**运行（见下文“环境变量”“MCP 客户端配置”）。也可以用环境变量 `UNIVERSAL_DB_MCP_BIN` 显式指定二进制路径。

## 构建

```bash
go build -o bin/universal-db-mcp.exe ./cmd/universal-db-mcp
```

Linux / macOS 交叉编译示例：

```bash
GOOS=linux GOARCH=amd64 go build -o bin/universal-db-mcp ./cmd/universal-db-mcp
```

> SQLite 依赖 CGO 的 `mattn/go-sqlite3`；纯达梦、PostgreSQL、MySQL、Oracle 驱动为纯 Go，可设置 `CGO_ENABLED=0` 构建（但将不含 SQLite 驱动）。

## 支持数据库

| `DB_TYPE` | 数据库 | 默认端口 | Schema 语义 |
| --- | --- | --- | --- |
| `dm`（默认） | 达梦 DM8 | 5236 | Oracle 风格 Schema，默认大小写不敏感 |
| `mysql` | MySQL / MariaDB | 3306 | Schema = Database |
| `postgres` | PostgreSQL | 5432 | Schema（默认 `public`） |
| `oracle` | Oracle | 1521 | Schema = 用户名（`USER_TABLES`，默认大写） |
| `sqlite` | SQLite | - | Schema = `main` |

## 环境变量

统一使用 `DB_*` 变量（未设置 `DB_TYPE` 时默认按达梦运行）。

| 变量名 | 说明 | 必填 | 默认值 |
| --- | --- | --- | --- |
| `DB_TYPE` | 数据库类型：`dm` / `mysql` / `postgres` / `oracle` / `sqlite` | 否 | `dm` |
| `DB_HOST` | 主机地址（SQLite 下为数据库文件路径） | 是 | - |
| `DB_PORT` | 端口 | 否 | 5236 / 3306 / 5432 / 1521 |
| `DB_ORACLE_SID` | Oracle SID（可选；设置后以 SID 方式连接，否则 `DB_SCHEMA` 作为 service_name） | 否 | - |
| `DB_ORACLE_VERSION` | Oracle 主版本号（如 `11`/`12`/`19`）；设置后强制使用该版本，跳过自动探测 | 否 | 自动探测 |
| `DB_USER` | 用户名 | 是（SQLite 除外） | - |
| `DB_PASSWORD` | 密码 | 是（SQLite 除外） | - |
| `DB_SCHEMA` | 默认 Schema / Database | 是（SQLite 默认 `main`） | - |
| `DB_ALLOWED_SCHEMAS` | 允许访问的 Schema/Database 列表（逗号分隔） | 否 | 仅 `DB_SCHEMA` |
| `DB_READ_ONLY` | 只读模式（true/false） | 否 | false |
| `DB_LOG_LEVEL` | 日志级别（DEBUG/INFO/WARNING/ERROR） | 否 | INFO |
| `DB_SQL_FILE_ALLOWED_DIRS` | `execute_sql_file` 允许读取 SQL 文件的目录列表；多个目录用系统路径分隔符分隔：Windows 用 `;`，Linux/macOS 用 `:`（Linux/macOS 上 `;` 也兼容） | 否 | 当前工作目录 |
| `DB_TRANSPORT` | 传输方式：`stdio` 或 `http`；直接运行二进制并传 `--env-file` 时生效，`mcp.bat`/`mcp.sh` 的 `start`/`stdio` 子命令会以 `--transport` 覆盖此项 | 否 | stdio |
| `DB_HTTP_ADDR` | HTTP 监听地址 | 否 | `127.0.0.1:18765` |
| `DB_HTTP_TOKEN` | HTTP 模式 Bearer Token；监听非回环地址时必填 | 否 | 空（仅本机回环可无 token） |
| `DB_MAX_QUERY_ROWS` | 单次查询返回的最大行数 | 否 | 1000 |
| `DB_QUERY_TIMEOUT` | 单次数据库操作超时（秒） | 否 | 60 |
| `DB_SESSION_TIMEOUT` | HTTP 空闲会话超时（分钟） | 否 | 30 |
| `DB_MAX_OPEN_CONNS` | 每个 Schema 连接池的最大连接数 | 否 | 8 |

也可以通过命令行参数覆盖传输设置（长参数与短参数等价，`--help` / `-h` 查看完整用法）：

| 长参数 | 短参数 | 说明 |
| --- | --- | --- |
| `--transport` | `-t` | 传输方式：`stdio` 或 `http`（默认读取 `DB_TRANSPORT`，否则 `stdio`） |
| `--addr` | `-a` | HTTP 监听地址（默认读取 `DB_HTTP_ADDR`，否则 `127.0.0.1:18765`） |
| `--env-file` | `-e` | 从 `.env` 文件加载环境变量（已存在的系统环境变量优先） |
| `--background` | `-b` | 以无窗口后台方式运行（仅 HTTP 模式有效） |
| `--log-file` | `-f` | 后台运行的日志文件路径 |
| `--version` | `-v` | 显示版本号 |
| `--help` | `-h` | 显示用法说明 |

```bash
universal-db-mcp --transport http --addr 0.0.0.0:18765
universal-db-mcp -t http -a 0.0.0.0:18765
```

不带任何参数直接运行时会先打印用法说明，再提示缺失的数据库配置。

### 配置来源与优先级

传输相关设置的优先级为：**命令行参数（`--transport` / `--addr`）> 环境变量 / `.env`（`DB_TRANSPORT` / `DB_HTTP_ADDR`）> 默认值（`stdio` / `127.0.0.1:18765`）**。数据库连接等其他参数统一来自环境变量或 `.env`（`--env-file` 加载，已存在的系统环境变量优先）。

因此有三种常见的运行方式：

1. **直接用二进制 + 配置文件**：`universal-db-mcp --env-file scripts/.env`。`.env` 中写好 `DB_TRANSPORT=http`（以及 `DB_HTTP_ADDR`、`DB_HTTP_TOKEN` 等）即可按 HTTP 模式启动，无需再传 `--transport`；写 `DB_TRANSPORT=stdio` 或省略则按 stdio 运行。
2. **直接用二进制 + 环境变量**：通过 `DB_*` 环境变量配置，必要时用 `--transport` / `--addr` 覆盖。
3. **使用 `scripts/` 启动脚本**：`mcp.bat`/`mcp.sh` 的 `start` 子命令显式传 `--transport http`，`stdio` 子命令显式传 `--transport stdio`，因此模式由子命令锁定、会覆盖 `.env` 中的 `DB_TRANSPORT`；`start`/`stop`/`stdio` 都按实例名读取 `.env` 或 `.env.<实例名>`。

## MCP 客户端配置（stdio，推荐）

达梦示例（旧配置可直接使用）：

```json
{
  "mcpServers": {
    "dm_mcp": {
      "command": "D:\\path\\to\\universal-db-mcp\\bin\\universal-db-mcp.exe",
      "env": {
        "DB_TYPE": "dm",
        "DB_HOST": "192.168.x.x",
        "DB_PORT": "5236",
        "DB_USER": "SYSDBA",
        "DB_PASSWORD": "your_password",
        "DB_SCHEMA": "your_schema",
        "DB_SQL_FILE_ALLOWED_DIRS": "D:\\path\\to\\sql"
      }
    }
  }
}
```

MySQL 示例：

```json
{
  "env": {
    "DB_TYPE": "mysql",
    "DB_HOST": "127.0.0.1",
    "DB_PORT": "3306",
    "DB_USER": "root",
    "DB_PASSWORD": "your_password",
    "DB_SCHEMA": "your_database"
  }
}
```

PostgreSQL 示例：

```json
{
  "env": {
    "DB_TYPE": "postgres",
    "DB_HOST": "127.0.0.1",
    "DB_PORT": "5432",
    "DB_USER": "postgres",
    "DB_PASSWORD": "your_password",
    "DB_SCHEMA": "public"
  }
}
```

SQLite 示例：

```json
{
  "env": {
    "DB_TYPE": "sqlite",
    "DB_HOST": "D:\\data\\app.db"
  }
}
```

Oracle 示例：

```json
{
  "env": {
    "DB_TYPE": "oracle",
    "DB_HOST": "127.0.0.1",
    "DB_PORT": "1521",
    "DB_USER": "scott",
    "DB_PASSWORD": "your_password",
    "DB_SCHEMA": "ORCLPDB1"
  }
}
```

> Oracle 说明：`DB_SCHEMA` 作为 service_name 拼接到 `oracle://user:pass@host:port/<service_name>`；若使用 SID 连接，设置 `DB_ORACLE_SID`（如 `ORCL`）并把 `DB_PORT` 设为监听端口。`DB_SCHEMA` 同时也是 `USER_TABLES` 查询的用户名/Schema。分页语法**按连接后探测到的数据库版本自动选择**：探测到 12c 及以上使用 `OFFSET ... ROWS FETCH NEXT ... ROWS ONLY`；探测到 11g 及以下（或版本尚未探测到）使用 `ROWNUM` 子查询（`SELECT * FROM (SELECT pg_t.*, ROWNUM RN FROM (<SQL>) pg_t WHERE ROWNUM <= offset+limit) WHERE RN > offset`），兼容性最好（内部别名用字母而非 `_t`，避免部分 Oracle 兼容实现对下划线开头别名报 ORA-00911）。自动探测依次尝试 `V$INSTANCE` 与 `PRODUCT_COMPONENT_VERSION`，失败不影响查询；若权限受限或需强制指定版本，可设置 `DB_ORACLE_VERSION`（如 `19`），此时跳过探测直接按该版本处理。

## HTTP 模式

```bash
set DB_TYPE=dm
set DB_HOST=...
set DB_HTTP_TOKEN=your_token
universal-db-mcp --transport http --addr 127.0.0.1:18765
```

MCP 端点为 `POST http://127.0.0.1:18765/mcp`（Streamable HTTP）。

### MCP 客户端配置（HTTP）

HTTP 模式下，MCP 客户端通过 URL 连接，而不是通过 `command` 启动进程。以 Streamable HTTP 为例，不同客户端的配置写法略有区别：

**通用/Claude 风格（`mcpServers` + `url`）**：

```json
{
  "mcpServers": {
    "dm_http": {
      "url": "http://127.0.0.1:18765/mcp",
      "headers": {
        "Authorization": "Bearer your_token"
      }
    }
  }
}
```

**VS Code（`.vscode/mcp.json`，`servers` + `type: "http"`）**：

```json
{
  "servers": {
    "dm_http": {
      "type": "http",
      "url": "http://127.0.0.1:18765/mcp",
      "headers": {
        "Authorization": "Bearer your_token"
      }
    }
  }
}
```

**Cursor（`mcp.json`）**：

```json
{
  "mcpServers": {
    "dm_http": {
      "url": "http://127.0.0.1:18765/mcp",
      "headers": {
        "Authorization": "Bearer your_token"
      }
    }
  }
}
```

说明：

- 服务端设置了 `DB_HTTP_TOKEN` 时，客户端**必须**在请求头带 `Authorization: Bearer <token>`，否则返回 `401`；未设置 token 时（仅建议监听 `127.0.0.1` 本机时使用）可省略 `headers`；
- 监听地址改了（如 `--addr 0.0.0.0:18765` 或 `DB_HTTP_ADDR`），客户端 `url` 中的 `127.0.0.1` 也要相应改成可达的主机地址；路径始终是 `/mcp`；
- 服务需先启动（后台运行用 `scripts/mcp.bat start` / `bash mcp.sh start`），再在客户端连接；每个客户端会话（`Mcp-Session-Id`）独立维护当前 Schema；
- 不同客户端的字段名可能不同（有的用 `url`，有的用 `serverUrl`/`httpUrl`），以上是常见写法，以所用客户端的文档为准。

也可以用 `--env-file` 从 `.env` 文件加载环境变量（已存在的系统环境变量优先，不会被文件覆盖）：

```bash
universal-db-mcp --transport http --env-file scripts/.env
```

### 后台运行（无窗口）

HTTP 模式支持 `--background`：以无控制台窗口的方式在后台运行，日志写入 `--log-file` 指定的文件（默认是可执行文件同目录的 `universal-db-mcp.log`），同时在日志同目录写出 `universal-db-mcp.pid` 便于停止。

```bash
universal-db-mcp --transport http --background --env-file scripts/.env --log-file scripts/universal-db-mcp.log
```

- Windows 使用 `HideWindow` 隐藏窗口，Linux/macOS 使用 `setsid` 脱离终端会话，父进程输出启动结果后立即返回；
- `--background` 仅对 HTTP 模式有效（stdio 模式需要 stdin/stdout 与 MCP 客户端通信）；
- 停止后台服务：Windows 运行 `scripts/mcp.bat stop`（`stop -a/--all` 停止全部），Linux/macOS 运行 `bash mcp.sh stop`（优先按 pid 文件精确结束，其次按命令行特征查找）。

## 启动脚本（scripts/）

> **注意**：脚本通过相对路径定位二进制（`scripts/` 上一级的 `bin/universal-db-mcp.exe`），且默认读取 `scripts/` 同目录的 `.env`。使用脚本前请确认已下载二进制并保持 `bin/` 与 `scripts/` 的兄弟目录结构；若只拿到二进制文件，则无法使用脚本，请直接运行二进制并通过环境变量或 `--env-file` 配置。

`scripts/` 目录提供统一的启动入口：Windows 用 `scripts/mcp.bat`，Linux / macOS 用 `scripts/mcp.sh`（两者命令完全一致）。数据库等参数统一写在 `scripts/.env`（首次使用复制 `.env.example` 为 `.env` 并修改，或用 `mcp.bat add <name>` 创建）。所有子命令（含 `add`）都在 `mcp.bat` / `mcp.sh` 自身实现，无需 PowerShell 依赖。

**直接运行 `mcp.bat`（不带参数）会打印用法说明。**

| 命令 | 说明 |
| --- | --- |
| `mcp.bat start [instance] [-f\|--foreground]` | 启动 HTTP 模式；不带 instance 用默认实例（`scripts/.env`，缺失时回退 `.env.example`）；带 instance 用 `scripts/.env.<name>`；后台运行（无窗口，日志写 `scripts/universal-db-mcp[-<name>].log`）；`-f`/`--foreground` 前台运行 |
| `mcp.bat start -a\|--all [-f\|--foreground]` | 批量启动 `scripts/.env` 与所有 `scripts/.env.<name>`（排除 `.env.example`） |
| `mcp.bat stop [instance] [-a\|--all]` | 停止后台 HTTP 实例（默认实例或指定实例）；`-a`/`--all` 停止所有实例 |
| `mcp.bat info [instance] [-a\|--all]` | 查看实例的数据库类型、监听地址与 MCP 客户端配置（stdio / HTTP 的 JSON 片段）；`-a`/`--all` 列出全部实例 |
| `mcp.bat stdio [instance] [--flags]` | 启动 stdio 模式（供 MCP 客户端 `command` 使用）；`instance` 可选 |
| `mcp.bat add <instance> [-i\|--interactive]` | 从 `.env.example` 创建 `scripts/.env.<instance>`；`-i`/`--interactive` 交互式设置；自动分配空闲 HTTP 端口 |
| `mcp.bat -h` / `--help` / 无参数 | 打印用法说明 |

```bat
scripts\mcp.bat                      :: 不带参数：打印用法说明
scripts\mcp.bat start                :: 默认实例，后台启动 HTTP
scripts\mcp.bat start work2          :: 命名实例（读 scripts\.env.work2）
scripts\mcp.bat start -a             :: 启动全部环境（-a = --all）
scripts\mcp.bat stop work2           :: 停止 work2
scripts\mcp.bat stop -a              :: 停止全部（-a = --all）
scripts\mcp.bat info                 :: 查看默认实例配置与 MCP 客户端配置
scripts\mcp.bat info work2           :: 查看 work2 配置与 MCP 客户端配置
scripts\mcp.bat info -a              :: 查看全部实例
scripts\mcp.bat stdio work2          :: stdio 模式（MCP 客户端用）
scripts\mcp.bat add work2            :: 创建 scripts\.env.work2（自动分配端口）
scripts\mcp.bat add work3 -i         :: 交互式创建
```

```bash
bash mcp.sh                           # 不带参数：打印用法
bash mcp.sh start                     # 默认实例，后台启动 HTTP
bash mcp.sh start work2               # 命名实例（读 scripts/.env.work2）
bash mcp.sh start -a                  # 启动全部（-a = --all）
bash mcp.sh stop work2                # 停止 work2
bash mcp.sh stop -a                   # 停止全部（-a = --all）
bash mcp.sh info                      # 查看默认实例配置与 MCP 客户端配置
bash mcp.sh info work2                # 查看 work2 配置与 MCP 客户端配置
bash mcp.sh info -a                   # 查看全部实例
bash mcp.sh stdio work2               # stdio 模式
bash mcp.sh add work2                 # 创建 scripts/.env.work2（自动分配端口）
bash mcp.sh add work3 -i              # 交互式创建
```

脚本按 `scripts/.env` → `scripts/.env.example` → 系统环境变量的顺序取配置，`DB_HTTP_ADDR` 未设置时默认 `127.0.0.1:18765`。

> **传输方式由命令锁定**：`start` 子命令显式传 `--transport http`，`stdio` 子命令显式传 `--transport stdio`，二者都会覆盖 `.env` 中的 `DB_TRANSPORT`。因此即使在 `.env` 里写了 `DB_TRANSPORT=http`，运行 `mcp.bat stdio` 仍会以 stdio 模式启动（反之亦然）。`DB_TRANSPORT` 仅在直接运行二进制并传 `--env-file`（未用脚本、未传 `--transport`）时生效。

### 查看实例配置（info）

`info` 子命令直接读取配置，输出该实例的数据库类型、监听地址，以及可直接粘贴到 MCP 客户端的两段 JSON 配置（stdio 与 HTTP 各一）：

```bat
scripts\mcp.bat info              :: 默认实例
scripts\mcp.bat info work2        :: 命名实例
scripts\mcp.bat info -a           :: 全部实例（-a = --all）
```

输出示例（节选）：

```text
[INFO] Instance: work2
[INFO] Config file: ...\scripts\.env.work2
[INFO] DB_TYPE: postgres
[INFO] DB_HOST: 192.168.1.10
[INFO] DB_PORT: 5432
[INFO] DB_SCHEMA: public
[INFO] DB_READ_ONLY: true
[INFO] HTTP_ADDR: 127.0.0.1:18766
[INFO] HTTP_PATH: /mcp
[INFO] DB_HTTP_TOKEN: set

=== MCP client config: stdio ===
{ "mcpServers": { "work2": { "command": "D:/path/to/universal-db-mcp/scripts/mcp.bat", "args": ["stdio", "work2"] } } }

=== MCP client config: HTTP ===
{ "mcpServers": { "work2_http": { "type": "http", "url": "http://127.0.0.1:18766/mcp", "headers": { "Authorization": "Bearer <token>" } } } }
```

- `DB_HTTP_TOKEN` 未设置时只显示 `(not set)`，HTTP 配置中也不带 `headers`；已设置时 HTTP 配置里会带上 `Authorization: Bearer <token>`；
- stdio 配置的 `command` 指向当前脚本（`mcp.bat` / `mcp.sh`），实例名通过 `args` 传入，不复制数据库账号密码（由脚本读取配置文件）；
- 服务端监听地址改了（如 `DB_HTTP_ADDR=0.0.0.0:18765`），URL 中的主机名按实际可达地址替换即可，路径始终是 `/mcp`。

### 多实例 / 多配置环境

`start` / `stop` / `stdio` 子命令都支持按实例名（配置名）选择不同的 `.env.<name>` 配置文件。

#### 快速创建环境与批量启停

无需手动复制 `.env.example` 再改名，用 `add` 创建命名环境：默认复制模板并**自动分配空闲的 HTTP 端口**（同时扫描已有 `.env*` 文件中的 `DB_HTTP_ADDR` 和系统当前监听的端口，从 18765 起找第一个空闲的）。

```bat
scripts\mcp.bat add work2          :: 复制模板 -> scripts\.env.work2，DB_HTTP_ADDR 自动分配
scripts\mcp.bat add work3 -i       :: 交互式：逐项询问 DB_TYPE/DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_SCHEMA/DB_HTTP_ADDR/DB_HTTP_TOKEN/DB_READ_ONLY
```

```bash
bash mcp.sh add work2              # 复制模板 -> scripts/.env.work2，DB_HTTP_ADDR 自动分配
bash mcp.sh add work3 -i           # 交互式设置（直接回车使用方括号中的默认值）
```

创建后编辑 `scripts/.env.<name>` 的数据库参数（或在 `-i`/`--interactive` 创建时直接填写），再用 `start -a/--all` / `stop -a/--all` 一次启动/停止所有环境：

```bat
scripts\mcp.bat start -a/--all     :: 启动 scripts\.env 及所有 scripts\.env.<name>（排除 .env.example）
scripts\mcp.bat stop -a/--all      :: 停止通过 universal-db-mcp*.pid 找到的所有实例
```

```bash
bash mcp.sh start -a/--all         # 启动 scripts/.env 及所有 scripts/.env.<name>
bash mcp.sh stop -a/--all          # 停止通过 universal-db-mcp*.pid 找到的所有实例
```

说明：
- `add` 不会覆盖已存在的 `.env.<name>`；
- `start -a/--all` / `stop -a/--all` 仅适用于 **HTTP 模式**（stdio 模式无端口、无常驻进程，由 MCP 客户端按需拉起，无法批量启动/停止；stdio 的多环境请在 MCP 客户端中按 `<name>` 各配一条 `command`）；
- `start -a/--all` 按文件名对应的实例名逐个启动，某个失败不会中断其余，最后输出 `Started / Failed` 汇总；
- `stop -a/--all` 只停止本 `scripts/` 目录启动的实例（通过该目录的 pid 文件）。

**HTTP 模式**——命名实例用独立配置、日志和 pid 文件：

```bat
scripts\mcp.bat start              :: 默认实例，读 scripts\.env，日志/pid 为默认名
scripts\mcp.bat start work2        :: 命名实例，读 scripts\.env.work2，日志 universal-db-mcp-work2.log / pid .pid
scripts\mcp.bat stop work2         :: 只停止 work2 实例
```

```bash
bash mcp.sh start             # 默认实例
bash mcp.sh start work2       # 命名实例
bash mcp.sh stop work2        # 只停止 work2
```

**stdio 模式**——按实例名选用不同配置文件（stdio 模式无日志/pid 文件）：

```bat
rem MCP 客户端 command 指向 mcp.bat，args 里带实例名
scripts\mcp.bat stdio            :: 默认实例，读 scripts\.env（缺失时回退 .env.example）
scripts\mcp.bat stdio work2      :: 命名实例，读 scripts\.env.work2
```

```bash
bash mcp.sh stdio            # 默认实例
bash mcp.sh stdio work2      # 命名实例
```

MCP 客户端（stdio）中为不同环境各配一条即可，例如：

```json
{
  "mcpServers": {
    "dm_default": {
      "command": "scripts\\mcp.bat",
      "args": ["stdio"]
    },
    "dm_work2": {
      "command": "scripts\\mcp.bat",
      "args": ["stdio", "work2"]
    }
  }
}
```

规则：

- 命名实例只读取 `scripts/.env.<name>`（如 `.env.work2`），文件不存在时直接报错、**不会**回退到 `.env.example`；可用 `mcp.bat add <name>` 创建；
- 默认实例（不指定名字）按 `scripts/.env` → `scripts/.env.example` → 系统环境变量的顺序查找配置；
- HTTP 每个实例生成独立的 `universal-db-mcp-<name>.log` 与 `.pid`；不带实例名时仍使用默认文件名；
- HTTP 同一端口不能重复监听，若两个实例共用同一端口，后启动的那个会在日志中报 port already in use。

安全约束：
- 监听 `127.0.0.1` / `localhost` / `::1` 时可省略 `DB_HTTP_TOKEN`，此时仅本机可访问；
- 监听 `0.0.0.0`、`:18765` 或其他非回环地址时必须设置 `DB_HTTP_TOKEN`，否则启动失败；
- 配置 token 后每个请求都需携带 `Authorization: Bearer <token>`，否则返回 `401`；
- 当前 Schema 状态按 MCP 会话隔离：每个客户端会话（`Mcp-Session-Id`）各自维护当前 Schema，默认值均为 `DB_SCHEMA`，`switch_schema` 只影响本会话；stdio 模式或没有会话标识时回退到默认 Schema。空闲会话超过 `DB_SESSION_TIMEOUT` 分钟后自动关闭，其状态随之清理。

## 提供的工具

服务器暴露以下 9 个 MCP 工具（`tools/list` 可查看）。所有工具都返回统一的 JSON 结构（同时作为 `TextContent` 的文本与结构化输出返回）：

```json
{
  "status": "success 或 error",
  "timestamp": "RFC3339Nano，带时区",
  "...": "各工具自己的字段"
}
```

失败时（`status` 为 `error`）包含 `message` 说明原因。单次数据库操作默认 60 秒超时，可通过 `DB_QUERY_TIMEOUT` 调整。所有 SQL 执行类工具都会经过安全审计（见下文“安全审计规则”），并在当前会话的 Schema 内执行。

### `test_connection`

测试数据库连接是否可用（实际执行一次连接/ Ping），返回当前会话 Schema、启动时配置的允许 Schema 列表与只读状态。

- 参数：无
- 返回：`status`、`message`（`"数据库连接成功"`）、`schema`（当前会话 Schema，空时显示 `"未指定"`）、`allowed_schemas`（数组，`DB_ALLOWED_SCHEMAS`；未配置时为 `[DB_SCHEMA]`）、`read_only`（bool）

> 说明：`allowed_schemas` 是启动时确定的允许列表，不随 `switch_schema` 变化；`schema` 是当前会话正在操作的 Schema。

### `execute_sql`

执行一条 SQL 语句（强制限定在配置的 Schema/Database 内）。SELECT 类查询返回结果集，写操作返回影响行数。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `sql` | string | 是 | 要执行的 SQL 语句 |
| `fetch_results` | bool | 否 | 是否返回查询结果，默认 `true`；设为 `false` 时仅执行并返回影响行数 |
| `limit` | int | 否 | 限制返回行数（分页）；未传 `limit`/`offset` 时对 SELECT 默认按 `DB_MAX_QUERY_ROWS` 行截取 |
| `offset` | int | 否 | 跳过的行数（分页） |

返回：

- 查询（`fetch_results=true` 且语句为 SELECT）：`status`、`data`（行数组，每行是列名→值的对象）、`count`；传入 `limit`/`offset` 时附带 `pagination: {limit, offset}`
- 写操作（或 `fetch_results=false`）：`status`、`affected_rows`

注意：

- 执行前会先剥离 SQL 注释再校验，注释不会被误判为注入；
- 语句为 SELECT 且自身已写 `ROWNUM` 时，再传 `limit`/`offset` 会被拦截报错（二者只能选一）；未传 `limit`/`offset` 时工具会自动跳过默认行数上限，不再叠加分页；
- 只读模式（`DB_READ_ONLY=true`）下只允许只读语句；
- 查询结果超过 `DB_MAX_QUERY_ROWS` 会报错，需使用 `limit`/`offset` 分页或增加过滤条件。

### `execute_sql_file`

读取并执行 `.sql` 文件（适合超长 SQL 或多语句脚本）。文件需位于 `DB_SQL_FILE_ALLOWED_DIRS` 白名单目录内、扩展名为 `.sql`，大小上限 50MB。

白名单可配置多个目录，用系统路径分隔符分隔：Windows 用 `;`（如 `D:\sql;E:\scripts`），Linux/macOS 用 `:`（如 `/data/sql:/opt/sql`，Linux/macOS 上 `;` 也兼容）。每条路径会规范化为绝对路径。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `file_path` | string | 是 | SQL 文件路径（需在白名单目录内，`.sql` 扩展名） |
| `encoding` | string | 否 | 文件编码，默认 `utf-8`；支持 `utf-8`、`utf-16`/`utf-16le`/`utf-16be`、`gbk`/`gb2312`/`gb18030` |
| `stop_on_error` | bool | 否 | 执行阶段遇到错误是否停止，默认 `true` |
| `fetch_results` | bool | 否 | 是否返回查询结果，默认 `false`；设为 `true` 才返回 SELECT 的结果集 |
| `limit` | int | 否 | 分页限制行数（规则同 `execute_sql`） |
| `offset` | int | 否 | 分页跳过行数（规则同 `execute_sql`） |

处理流程：读取文件（按 `encoding` 解码）→ 剥离注释 → 拆分语句 → **逐条**做安全审计（任一语句不通过则整体拒绝，返回 `failed_index`）→ 在同一连接上按顺序执行（`stop_on_error` 控制遇错是否继续）。

返回：`status`、`file_path`（解析后的绝对路径）、`file_size`、`statement_count`、`results`（每个语句一项，含 `statement_index`、`status`、`affected_rows` 或 `data`/`count`/`pagination`，出错时含 `message`）。若因某条语句安全检查失败被拦截，额外带 `failed_index`、`file_path`、`file_size`、`statement_count`。

### `get_sql_file_allowed_dirs`

获取 `execute_sql_file` 允许读取文件的目录白名单及其可用状态（是否存在、是否为目录、是否可写），并给出推荐的写入目录。

- 参数：无
- 返回：`allowed_dirs`（目录路径数组）、`directories`（每项含 `path`/`exists`/`is_dir`/`writable`）、`recommended_dir`（首个可写目录，没有则为 `null`）、`required_extension`（`.sql`）、`path_separator`、`usage`

### `explain_sql`

查看 SQL 执行计划。传入**原 SQL**，工具先做与 `execute_sql` 相同的安全审计，再按当前数据库方言包装为执行计划查询：

| 数据库 | 包装方式 |
| --- | --- |
| 达梦 | `EXPLAIN FOR <SQL>`（返回结构化计划行；达梦 Go 驱动不支持普通 `EXPLAIN` 的 Query，会报 9005 非查询SQL语句） |
| MySQL / PostgreSQL | `EXPLAIN <SQL>` |
| Oracle | `EXPLAIN PLAN FOR <SQL>`（执行后再查 `DBMS_XPLAN.DISPLAY()` 返回计划行） |
| SQLite | `EXPLAIN QUERY PLAN <SQL>` |

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `sql` | string | 是 | 要分析的 SQL（原 SQL，工具负责加 EXPLAIN 前缀） |
| `schema` | string | 否 | 目标 Schema，不传则使用当前会话的 Schema；必须在允许范围内 |

返回：`status`、`data`（计划行数组）、`count`、`columns`（计划列名数组）、`schema`。

注意：只读模式下仅允许分析只读 SQL；跨库/注入等安全规则与 `execute_sql` 一致。

### `list_tables`

列出指定 Schema 下的所有表。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `schema` | string | 否 | 目标 Schema，不传则使用当前会话的 Schema（默认 `DB_SCHEMA`）；必须在允许范围内 |

返回：`status`、`data`（表名数组）、`count`、`schema`。目标不在允许列表时返回安全性限制错误。

### `describe_table`

查询表结构：每列的名称、数据类型、是否可空、默认值、注释，以及主键列。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `table` | string | 是 | 表名，需与 `list_tables` 返回的名称一致（大小写按数据库实际存储） |
| `schema` | string | 否 | 目标 Schema，不传则使用当前会话的 Schema（默认 `DB_SCHEMA`）；必须在允许范围内 |

返回：

- `schema`、`table`、`count`（列数）
- `columns`：数组，每项 `{name, type, nullable, default?, comment?, primary_key?}`（`default`/`comment` 为空时省略，`primary_key` 仅在主键列出现且为 `true`）
- `primary_keys`：主键列名数组

说明与限制：

- 各数据库的数据来源：达梦/Oracle 用 `USER_TAB_COLUMNS` + `USER_COL_COMMENTS` + `USER_CONSTRAINTS`/`USER_CONS_COLUMNS`；MySQL 用 `information_schema.COLUMNS`；PostgreSQL 用 `information_schema.columns` + `table_constraints`/`key_column_usage`；SQLite 用 `pragma_table_info`。
- 表不存在或无权限访问时返回错误（带 `schema`、`table` 字段）；表名大小写需与 `list_tables` 返回一致（如达梦/Oracle 默认大写）。
- 表名只允许字母、数字、`_`、`$`、`#` 及中日文字符，其他字符（如空格、引号、分号）会被拒绝，防止注入。
- 注释在 MySQL 与达梦/Oracle 上可返回；SQLite 无列注释；PostgreSQL 当前返回空串。
- 主键：MySQL 通过 `COLUMN_KEY='PRI'`、SQLite 通过 `pk` 列判断；达梦/Oracle/PostgreSQL 额外查询约束视图。

### `count_tables`

统计指定 Schema 下的表数量。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `schema` | string | 否 | 目标 Schema，不传则使用当前会话的 Schema；必须在允许范围内 |

返回：`status`、`count`、`schema`。

### `switch_schema`

切换**当前 MCP 会话**的当前 Schema（不影响其他会话）。仅在配置了 `DB_ALLOWED_SCHEMAS` 时可用，且目标必须在允许列表内。

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `schema` | string | 是 | 要切换到的 Schema 名称（必须在 `DB_ALLOWED_SCHEMAS` 中） |

返回：`status`、`schema`、`message`（`"已切换到SCHEMA: <name>"`）。未设置 `DB_ALLOWED_SCHEMAS` 时报错“未启用多SCHEMA模式”；目标不在允许列表时返回安全性限制错误。

### 分页与 ROWNUM 说明

- `execute_sql` / `execute_sql_file` 的 `limit` / `offset` 会把原查询外层包一层当前方言的分页 SQL（达梦：`SELECT * FROM (<SQL>) LIMIT ? OFFSET ?`）；未传时 `execute_sql` 默认限制返回 `DB_MAX_QUERY_ROWS` 行。
- 如果 SQL 自身已经用 `ROWNUM` 分页，请不要再传 `limit` / `offset`，两者同时出现会被拦截报错；未传时工具不会再叠加默认分页上限，按 SQL 自身的 `ROWNUM` 语义执行，避免两层分页叠加导致结果变少或不符合预期。
- 达梦中 `WHERE ROWNUM <= N AND ROWNUM > M` 永远返回空，分页建议写成 `SELECT * FROM (SELECT A.*, ROWNUM RN FROM (...) A WHERE ROWNUM <= N) WHERE RN > M`；`ROWNUM` 截断发生在 `ORDER BY` 之前，若需排序后取前 N 行应写成 `SELECT * FROM (SELECT ... ORDER BY ...) WHERE ROWNUM <= N`。

## 安全审计规则

- 只读模式：仅允许 `SELECT` / `WITH` / `EXPLAIN` / `SHOW` / `DESC` / `DESCRIBE` / `VALUES` 开头，且整句不得含写操作关键词（`INSERT`/`UPDATE`/`DELETE`/`MERGE`/`TRUNCATE`/`CREATE`/`ALTER`/`DROP` 等），拦截 `SELECT ... INTO OUTFILE/DUMPFILE`、`SELECT ... INTO 变量`、`SELECT ... FOR UPDATE/FOR SHARE` 以及 `nextval`/`pg_sleep`/`pg_read_file`/`load_file`/`sys_exec` 等有副作用函数；
- Schema/Database 白名单与跨 Schema/跨库检测（支持 `"`、`` ` `` 标识符；`COMMENT ON` 的 Schema 前缀校验；拦截 `@` DB Link、`OWNER..TABLE` 省略写法、`OPENQUERY`；拦截 `SHOW TABLES FROM/IN <非白名单库>` 与 `SHOW DATABASES`/`SHOW SCHEMAS`）；
- 注入模式检测（多语句、`--` / `/* */` / MySQL `#` 注释、`EXEC`/`CALL`/`XP_`/`SP_`/`DBMS_`/`UTL_`/`SYS_` 等危险包的标识符）；
- DDL/DCL 白名单（允许表/索引/序列/视图的 CREATE/ALTER/DROP，拦截 GRANT/REVOKE 及其他 DDL）；
- 元数据 OWNER 过滤校验、`COMMENT ON COLUMN` 批量注释校验（经 `execute_sql_file` 执行）、SQL 文件路径白名单。

## 驱动说明

| 数据库 | 驱动 |
| --- | --- |
| 达梦 | `github.com/godoes/gorm-dameng/dm8`（内嵌达梦官方 Go 驱动，驱动名 `dm`） |
| MySQL | `github.com/go-sql-driver/mysql` |
| PostgreSQL | `github.com/lib/pq` |
| Oracle | `github.com/sijms/go-ora/v2`（纯 Go，驱动名 `oracle`） |
| SQLite | `github.com/mattn/go-sqlite3` |

## 目录结构

```
cmd/universal-db-mcp/  程序入口（stdio / HTTP 传输、鉴权中间件、日志）
internal/config/       环境变量与配置解析（.env 文件加载）
internal/dialect/      数据库方言抽象与 dm/mysql/postgres/oracle/sqlite 实现
internal/sqlguard/     SQL 词法分析、语句拆分、注释剥离与安全审计
internal/store/        数据库连接池、会话级 Schema 状态、查询与批量执行
internal/server/       9 个 MCP 工具的实现与注册
internal/version/      版本号与服务名常量
internal/daemon/       HTTP 后台运行（无窗口 / 脱离终端）与 pid 文件处理
scripts/               统一启动入口 mcp.bat / mcp.sh（start/stop/stdio/add 子命令）与 .env.example
bin/                   构建产物目录（不入库；由 GitHub Releases 分发，或本地 go build 生成）
```

> 发布流程：`.github/workflows/release.yml` 在推送 tag（如 `v0.1.0`）或在 Actions 页面手动触发时，构建 Windows/Linux/macOS 产物并打包（`bin/<二进制>` + `scripts/`）上传到对应的 GitHub Release。

## License

MIT，见 [LICENSE](LICENSE)。

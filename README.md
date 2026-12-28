# universal-db-mcp

**English** | [简体中文](README.zh-CN.md)

Universal Database Model Context Protocol (MCP) server (single Go binary). One set of tools and security auditing, switchable between databases via configuration: `dm` (DM / Dameng), `mysql`, `postgres`, `oracle`, `sqlite`.

## Quick Start

We recommend downloading the archive for your platform (Windows / Linux / macOS) from GitHub Releases. After extraction it contains `bin/` (the binary) and `scripts/` (launch scripts); configure your database parameters (`scripts/.env`) and start in stdio or HTTP mode with the scripts. You can also build it yourself as described in "Build" below.

> **Prerequisite for using the scripts**: the scripts locate the binary relative to their own directory (`universal-db-mcp.exe` / `universal-db-mcp` in the `bin/` directory sibling to `scripts/`). If you use the provided scripts, download the Release archive for your platform and keep the directory layout:
>
> ```
> <any directory>/
> ├── bin/universal-db-mcp.exe    (bin/universal-db-mcp on Linux/macOS)
> └── scripts/ (mcp.bat / mcp.sh unified launcher and .env.example)
> ```
>
> If you only have the binary without this directory layout, the scripts cannot find it; in that case skip the scripts, **run the binary directly and configure it via environment variables or `--env-file`** (see "Environment Variables" and "MCP Client Configuration" below). You can also point the scripts at an explicit binary path via the `UNIVERSAL_DB_MCP_BIN` environment variable.

## Build

```bash
go build -o bin/universal-db-mcp.exe ./cmd/universal-db-mcp
```

Cross-compile example for Linux / macOS:

```bash
GOOS=linux GOARCH=amd64 go build -o bin/universal-db-mcp ./cmd/universal-db-mcp
```

> SQLite depends on CGO (`mattn/go-sqlite3`); the DM, PostgreSQL, MySQL and Oracle drivers are pure Go, so you can build with `CGO_ENABLED=0` (but without the SQLite driver).

## Supported Databases

| `DB_TYPE` | Database | Default port | Schema semantics |
| --- | --- | --- | --- |
| `dm` (default) | DM (Dameng) DM8 | 5236 | Oracle-style schema, case-insensitive by default |
| `mysql` | MySQL / MariaDB | 3306 | Schema = Database |
| `postgres` | PostgreSQL | 5432 | Schema (default `public`) |
| `oracle` | Oracle | 1521 | Schema = user name (`USER_TABLES`, uppercase by default) |
| `sqlite` | SQLite | - | Schema = `main` |

## Environment Variables

All variables use the `DB_*` prefix (when `DB_TYPE` is unset, the server runs in DM mode by default).

| Variable | Description | Required | Default |
| --- | --- | --- | --- |
| `DB_TYPE` | Database type: `dm` / `mysql` / `postgres` / `oracle` / `sqlite` | No | `dm` |
| `DB_HOST` | Host address (database file path for SQLite) | Yes | - |
| `DB_PORT` | Port | No | 5236 / 3306 / 5432 / 1521 |
| `DB_ORACLE_SID` | Oracle SID (optional; when set, connect by SID, otherwise `DB_SCHEMA` is used as service_name) | No | - |
| `DB_ORACLE_VERSION` | Oracle major version (e.g. `11`/`12`/`19`); when set, forces that version and skips auto-detection | No | auto-detect |
| `DB_USER` | User name | Yes (except SQLite) | - |
| `DB_PASSWORD` | Password | Yes (except SQLite) | - |
| `DB_SCHEMA` | Default schema / database | Yes (SQLite defaults to `main`) | - |
| `DB_ALLOWED_SCHEMAS` | List of allowed schemas/databases (comma-separated) | No | `DB_SCHEMA` only |
| `DB_READ_ONLY` | Read-only mode (true/false) | No | false |
| `DB_LOG_LEVEL` | Log level (DEBUG/INFO/WARNING/ERROR) | No | INFO |
| `DB_SQL_FILE_ALLOWED_DIRS` | Directories where `execute_sql_file` may read SQL files; separate multiple directories with the OS path separator: `;` on Windows, `:` on Linux/macOS (`;` is also accepted on Linux/macOS) | No | current working directory |
| `DB_TRANSPORT` | Transport: `stdio` or `http`; takes effect when running the binary directly with `--env-file`; the `start`/`stdio` subcommands of `mcp.bat`/`mcp.sh` override it with `--transport` | No | stdio |
| `DB_HTTP_ADDR` | HTTP listen address | No | `127.0.0.1:18765` |
| `DB_HTTP_TOKEN` | Bearer token for HTTP mode; required when listening on a non-loopback address | No | empty (no token allowed only on loopback) |
| `DB_MAX_QUERY_ROWS` | Maximum rows returned per query | No | 1000 |
| `DB_QUERY_TIMEOUT` | Timeout per database operation (seconds) | No | 60 |
| `DB_SESSION_TIMEOUT` | HTTP idle session timeout (minutes) | No | 30 |
| `DB_MAX_OPEN_CONNS` | Max connections per schema connection pool | No | 8 |

Transport settings can also be overridden via command-line flags (long and short forms are equivalent; run `--help` / `-h` for full usage):

| Long flag | Short flag | Description |
| --- | --- | --- |
| `--transport` | `-t` | Transport: `stdio` or `http` (defaults to `DB_TRANSPORT`, otherwise `stdio`) |
| `--addr` | `-a` | HTTP listen address (defaults to `DB_HTTP_ADDR`, otherwise `127.0.0.1:18765`) |
| `--env-file` | `-e` | Load environment variables from a `.env` file (existing system environment variables take precedence) |
| `--background` | `-b` | Run in the background with no window (HTTP mode only) |
| `--log-file` | `-f` | Log file path for background runs |
| `--version` | `-v` | Print version |
| `--help` | `-h` | Print usage |

```bash
universal-db-mcp --transport http --addr 0.0.0.0:18765
universal-db-mcp -t http -a 0.0.0.0:18765
```

Running with no arguments prints the usage first, then reports the missing database configuration.

### Configuration Sources and Priority

Priority for transport settings: **command-line flags (`--transport` / `--addr`) > environment variables / `.env` (`DB_TRANSPORT` / `DB_HTTP_ADDR`) > defaults (`stdio` / `127.0.0.1:18765`)**. Database connection and other parameters come from environment variables or `.env` (loaded via `--env-file`; existing system environment variables take precedence).

Three common ways to run it:

1. **Binary + config file**: `universal-db-mcp --env-file scripts/.env`. Putting `DB_TRANSPORT=http` (plus `DB_HTTP_ADDR`, `DB_HTTP_TOKEN`, etc.) in `.env` starts HTTP mode without passing `--transport`; `DB_TRANSPORT=stdio` or omitting it runs in stdio mode.
2. **Binary + environment variables**: configure via `DB_*` environment variables and override with `--transport` / `--addr` when needed.
3. **Using the `scripts/` launcher**: the `start` subcommand of `mcp.bat`/`mcp.sh` passes `--transport http` explicitly and `stdio` passes `--transport stdio`, so the mode is fixed by the subcommand and overrides `DB_TRANSPORT` in `.env`; `start`/`stop`/`stdio` read `.env` or `.env.<instance>` by instance name.

## MCP Client Configuration (stdio, recommended)

DM example (existing configs keep working):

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

MySQL example:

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

PostgreSQL example:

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

SQLite example:

```json
{
  "env": {
    "DB_TYPE": "sqlite",
    "DB_HOST": "D:\\data\\app.db"
  }
}
```

Oracle example:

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

> Oracle notes: `DB_SCHEMA` is used as service_name in `oracle://user:pass@host:port/<service_name>`; to connect by SID, set `DB_ORACLE_SID` (e.g. `ORCL`) and set `DB_PORT` to the listener port. `DB_SCHEMA` is also the user/schema queried against `USER_TABLES`. Pagination syntax is **chosen automatically based on the database version detected after connecting**: 12c and above use `OFFSET ... ROWS FETCH NEXT ... ROWS ONLY`; 11g and below (or when the version has not been detected yet) use a `ROWNUM` subquery (`SELECT * FROM (SELECT pg_t.*, ROWNUM RN FROM (<SQL>) pg_t WHERE ROWNUM <= offset+limit) WHERE RN > offset`), which offers the best compatibility (the inner alias uses letters instead of `_t`, avoiding ORA-00911 on some Oracle-compatible implementations that reject identifiers starting with an underscore). Auto-detection tries `V$INSTANCE` and then `PRODUCT_COMPONENT_VERSION`; failure does not affect queries. If permissions are restricted or you need to force a version, set `DB_ORACLE_VERSION` (e.g. `19`) to skip detection and use that version directly.

## HTTP Mode

```bash
set DB_TYPE=dm
set DB_HOST=...
set DB_HTTP_TOKEN=your_token
universal-db-mcp --transport http --addr 127.0.0.1:18765
```

The MCP endpoint is `POST http://127.0.0.1:18765/mcp` (Streamable HTTP).

### MCP Client Configuration (HTTP)

In HTTP mode, MCP clients connect via a URL rather than launching a process with `command`. Using Streamable HTTP as an example, the configuration differs slightly between clients:

**Generic / Claude style (`mcpServers` + `url`)**:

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

**VS Code (`.vscode/mcp.json`, `servers` + `type: "http"`)**:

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

**Cursor (`mcp.json`)**:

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

Notes:

- When the server sets `DB_HTTP_TOKEN`, clients **must** send `Authorization: Bearer <token>` in the request header, otherwise they get `401`; when no token is set (only recommended when listening on `127.0.0.1`), `headers` can be omitted;
- If the listen address changes (e.g. `--addr 0.0.0.0:18765` or `DB_HTTP_ADDR`), replace `127.0.0.1` in the client `url` with a reachable host; the path is always `/mcp`;
- Start the service first (use `scripts/mcp.bat start` / `bash mcp.sh start` for background mode), then connect from the client; each client session (`Mcp-Session-Id`) maintains its own current schema;
- Field names may differ between clients (some use `url`, others `serverUrl`/`httpUrl`); the above are common forms, refer to your client's documentation.

You can also load environment variables from a `.env` file with `--env-file` (existing system environment variables take precedence and are not overwritten):

```bash
universal-db-mcp --transport http --env-file scripts/.env
```

### Background Mode (no window)

HTTP mode supports `--background`: it runs in the background without a console window, writes logs to the file specified by `--log-file` (default: `universal-db-mcp.log` next to the executable), and writes `universal-db-mcp.pid` in the same directory as the log for stopping.

```bash
universal-db-mcp --transport http --background --env-file scripts/.env --log-file scripts/universal-db-mcp.log
```

- Windows uses `HideWindow` to hide the window, Linux/macOS uses `setsid` to detach from the terminal session; the parent process prints the startup result and returns immediately;
- `--background` is valid only in HTTP mode (stdio mode needs stdin/stdout to communicate with the MCP client);
- To stop the background service: run `scripts/mcp.bat stop` on Windows (`stop -a/--all` stops everything) or `bash mcp.sh stop` on Linux/macOS (stops by the pid file first, then falls back to matching the command line).

## Launch Scripts (scripts/)

> **Note**: the scripts locate the binary by relative path (`bin/universal-db-mcp.exe` sibling to `scripts/`), and by default read `.env` in the same directory as `scripts/`. Before using the scripts, make sure you have downloaded the binary and kept the `bin/` and `scripts/` sibling layout; if you only have the binary file, the scripts cannot be used — run the binary directly and configure it via environment variables or `--env-file`.

The `scripts/` directory provides a single unified entry point: `scripts/mcp.bat` on Windows and `scripts/mcp.sh` on Linux / macOS (both accept the same commands). Database and other parameters go in `scripts/.env` (first time: copy `.env.example` to `.env` and edit, or create one with `mcp.bat add <name>`). All subcommands (including `add`) are implemented inside `mcp.bat` / `mcp.sh` themselves (no PowerShell dependency).

**Running `mcp.bat` without arguments prints the usage.**

| Command | Description |
| --- | --- |
| `mcp.bat start [instance] [-f\|--foreground]` | Start HTTP mode; no instance = default (`scripts/.env`, falls back to `.env.example`); with instance = `scripts/.env.<name>`; runs in background (no window, log to `scripts/universal-db-mcp[-<name>].log`); `-f`/`--foreground` runs in foreground |
| `mcp.bat start -a\|--all [-f\|--foreground]` | Start `scripts/.env` and every `scripts/.env.<name>` (excludes `.env.example`) |
| `mcp.bat stop [instance] [-a\|--all]` | Stop a background HTTP instance (default or named); `-a`/`--all` stops every instance |
| `mcp.bat info [instance] [-a\|--all]` | Show the instance's DB type, endpoint and MCP client config (stdio / HTTP JSON snippets); `-a`/`--all` lists every instance |
| `mcp.bat stdio [instance] [--flags]` | Start stdio mode (for MCP client `command`); `instance` is optional |
| `mcp.bat add <instance> [-i\|--interactive]` | Create `scripts/.env.<instance>` from `.env.example`; `-i`/`--interactive` for interactive setup; auto-assigns a free HTTP port |
| `mcp.bat -h` / `--help` / no args | Print usage |

```bat
scripts\mcp.bat                      :: no args: print usage
scripts\mcp.bat start                :: default instance, start HTTP in background
scripts\mcp.bat start work2          :: named instance (reads scripts\.env.work2)
scripts\mcp.bat start -a             :: start every environment (-a = --all)
scripts\mcp.bat stop work2           :: stop work2
scripts\mcp.bat stop -a              :: stop every instance (-a = --all)
scripts\mcp.bat info                 :: show default instance config + MCP client config
scripts\mcp.bat info work2           :: show work2 config + MCP client config
scripts\mcp.bat info -a              :: show every instance
scripts\mcp.bat stdio work2          :: stdio mode (for MCP clients)
scripts\mcp.bat add work2            :: create scripts\.env.work2 (auto-assigned port)
scripts\mcp.bat add work3 -i         :: interactive creation
```

```bash
bash mcp.sh                           # no args: print usage
bash mcp.sh start                     # default instance, start HTTP in background
bash mcp.sh start work2               # named instance (reads scripts/.env.work2)
bash mcp.sh start -a                  # start every environment (-a = --all)
bash mcp.sh stop work2                # stop work2
bash mcp.sh stop -a                   # stop every instance (-a = --all)
bash mcp.sh info                      # show default instance config + MCP client config
bash mcp.sh info work2                # show work2 config + MCP client config
bash mcp.sh info -a                   # show every instance
bash mcp.sh stdio work2               # stdio mode
bash mcp.sh add work2                 # create scripts/.env.work2 (auto-assigned port)
bash mcp.sh add work3 -i              # interactive creation
```

Configuration is looked up in the order `scripts/.env` -> `scripts/.env.example` -> system environment variables; `DB_HTTP_ADDR` defaults to `127.0.0.1:18765` when unset.

> **Transport is locked by the command**: `start` passes `--transport http` explicitly and `stdio` passes `--transport stdio` explicitly, both overriding `DB_TRANSPORT` in `.env`. So even if `.env` says `DB_TRANSPORT=http`, running `mcp.bat stdio` still starts in stdio mode (and vice versa). `DB_TRANSPORT` only takes effect when running the binary directly with `--env-file` (without scripts and without `--transport`).

### Inspect instance config (info)

The `info` subcommand reads the config and prints the instance's DB type, endpoint and two ready-to-paste MCP client JSON snippets (stdio and HTTP):

```bat
scripts\mcp.bat info              :: default instance
scripts\mcp.bat info work2        :: named instance
scripts\mcp.bat info -a           :: every instance (-a = --all)
```

Sample output (excerpt):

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

- When `DB_HTTP_TOKEN` is unset it shows `(not set)` and the HTTP config carries no `headers`; when set, the HTTP config includes `Authorization: Bearer <token>`;
- The stdio config points `command` at the current script (`mcp.bat` / `mcp.sh`) and passes the instance name via `args`, so DB credentials are not duplicated (the script reads the config file);
- If the listen address is changed (e.g. `DB_HTTP_ADDR=0.0.0.0:18765`), replace the host in the URL with a reachable one; the path is always `/mcp`.

### Multiple Instances / Multiple Configs

`start` / `stop` / `stdio` all support selecting different `.env.<name>` config files by instance name (config name).

#### Quick environment creation and batch start/stop

Instead of manually copying `.env.example` and renaming it, use `add` to create a named config. It copies the template and **auto-assigns a free HTTP port** (scans existing `.env*` files and currently listening ports, starting from 18765).

```bat
scripts\mcp.bat add work2          :: copy template -> scripts\.env.work2, DB_HTTP_ADDR auto-assigned
scripts\mcp.bat add work3 -i       :: interactive: prompts for DB_TYPE/DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_SCHEMA/DB_HTTP_ADDR/DB_HTTP_TOKEN/DB_READ_ONLY
```

```bash
bash mcp.sh add work2              # copy template -> scripts/.env.work2, DB_HTTP_ADDR auto-assigned
bash mcp.sh add work3 -i           # interactive setup (Enter accepts the default shown in brackets)
```

After creation, edit the database fields in `scripts/.env.<name>` (or use `-i`/`--interactive` to fill them while creating), then start/stop all environments at once with `start -a/--all` / `stop -a/--all`:

```bat
scripts\mcp.bat start -a/--all     :: starts scripts\.env and every scripts\.env.<name> (excludes .env.example)
scripts\mcp.bat stop -a/--all      :: stops all instances found via universal-db-mcp*.pid
```

```bash
bash mcp.sh start -a/--all         # starts scripts/.env and every scripts/.env.<name>
bash mcp.sh stop -a/--all          # stops all instances found via universal-db-mcp*.pid
```

Notes:
- `add` refuses to overwrite an existing `.env.<name>`;
- `start -a/--all` / `stop -a/--all` apply to **HTTP mode only** (stdio has no port or long-running process — the MCP client launches it on demand — so it cannot be batch-started/stopped; for multiple stdio environments, configure one `command` entry per `<name>` in the MCP client);
- `start -a/--all` starts each config by its instance name; a failure in one does not stop the others and a summary (`Started / Failed`) is printed;
- `stop -a/--all` only stops instances started from this `scripts/` directory (via its pid files).

**HTTP mode** — named instances get their own config, log and pid file:

```bat
scripts\mcp.bat start              :: default instance, reads scripts\.env, default log/pid names
scripts\mcp.bat start work2        :: named instance, reads scripts\.env.work2, log universal-db-mcp-work2.log / pid .pid
scripts\mcp.bat stop work2         :: stops only the work2 instance
```

```bash
bash mcp.sh start             # default instance
bash mcp.sh start work2       # named instance
bash mcp.sh stop work2        # stops only work2
```

**stdio mode** — selects a different config file by instance name (no log/pid files in stdio mode):

```bat
rem Point the MCP client command to mcp.bat and pass the instance name in args
scripts\mcp.bat stdio            :: default instance, reads scripts\.env (falls back to .env.example)
scripts\mcp.bat stdio work2      :: named instance, reads scripts\.env.work2
```

```bash
bash mcp.sh stdio            # default instance
bash mcp.sh stdio work2      # named instance
```

In an MCP client (stdio), configure one entry per environment, for example:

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

Rules:

- A named instance reads only `scripts/.env.<name>` (e.g. `.env.work2`); if the file is missing it errors out and does **not** fall back to `.env.example`; create it with `mcp.bat add <name>`;
- The default instance (no name) looks up config in the order `scripts/.env` -> `scripts/.env.example` -> system environment variables;
- HTTP generates a separate `universal-db-mcp-<name>.log` and `.pid` for each instance; without a name the default file names are used;
- Two HTTP instances cannot listen on the same port; if they share a port, the later one logs "port already in use".

Security constraints:
- When listening on `127.0.0.1` / `localhost` / `::1`, `DB_HTTP_TOKEN` may be omitted; only local access is possible;
- When listening on `0.0.0.0`, `:18765` or any other non-loopback address, `DB_HTTP_TOKEN` is required, otherwise startup fails;
- With a token configured, every request must carry `Authorization: Bearer <token>`, otherwise `401`;
- The current schema state is isolated per MCP session: each client session (`Mcp-Session-Id`) maintains its own current schema, defaulting to `DB_SCHEMA`; `switch_schema` affects only that session; stdio mode or requests without a session id fall back to the default schema. Idle sessions are closed automatically after `DB_SESSION_TIMEOUT` minutes and their state is cleared.

## Provided Tools

The server exposes the following 9 MCP tools (see `tools/list`). All tools return a unified JSON structure (returned both as the `TextContent` text and as structured output):

```json
{
  "status": "success or error",
  "timestamp": "RFC3339Nano, with timezone",
  "...": "tool-specific fields"
}
```

On failure (`status` is `error`), `message` explains the reason. A single database operation times out after 60 seconds by default; adjust via `DB_QUERY_TIMEOUT`. All SQL execution tools go through security auditing (see "Security Audit Rules" below) and execute within the current session's schema.

### `test_connection`

Tests whether the database connection is usable (actually performs a connect / Ping) and returns the current session schema, the allowed schema list configured at startup, and the read-only status.

- Parameters: none
- Returns: `status`, `message` (`"数据库连接成功"`), `schema` (current session schema, `"未指定"` when empty), `allowed_schemas` (array, `DB_ALLOWED_SCHEMAS`; `[DB_SCHEMA]` when not configured), `read_only` (bool)

> Note: `allowed_schemas` is the allowed list fixed at startup and does not change with `switch_schema`; `schema` is the schema the current session is operating on.

### `execute_sql`

Executes a single SQL statement (strictly scoped to the configured schema/database). SELECT queries return a result set; write operations return the affected row count.

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `sql` | string | Yes | The SQL statement to execute |
| `fetch_results` | bool | No | Whether to return query results, default `true`; when `false`, only executes and returns the affected row count |
| `limit` | int | No | Limit returned rows (pagination); when neither `limit` nor `offset` is passed, SELECT is truncated to `DB_MAX_QUERY_ROWS` rows by default |
| `offset` | int | No | Number of rows to skip (pagination) |

Returns:

- Query (`fetch_results=true` and statement is SELECT): `status`, `data` (array of rows, each an object of column→value), `count`; includes `pagination: {limit, offset}` when `limit`/`offset` are passed
- Write operation (or `fetch_results=false`): `status`, `affected_rows`

Notes:

- SQL comments are stripped before validation, so comments are not misjudged as injection;
- If a SELECT statement already contains `ROWNUM`, passing `limit`/`offset` is rejected with an error (choose one or the other); when `limit`/`offset` are not passed, the tool skips the default row cap automatically and does not add pagination on top;
- In read-only mode (`DB_READ_ONLY=true`), only read-only statements are allowed;
- Query results exceeding `DB_MAX_QUERY_ROWS` cause an error; use `limit`/`offset` pagination or add filter conditions.

### `execute_sql_file`

Reads and executes a `.sql` file (suitable for very long SQL or multi-statement scripts). The file must be inside the `DB_SQL_FILE_ALLOWED_DIRS` whitelist, have a `.sql` extension, and be at most 50MB.

The whitelist supports multiple directories separated by the OS path separator: `;` on Windows (e.g. `D:\sql;E:\scripts`), `:` on Linux/macOS (e.g. `/data/sql:/opt/sql`; `;` is also accepted on Linux/macOS). Each path is normalized to an absolute path.

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `file_path` | string | Yes | SQL file path (must be in a whitelisted directory, `.sql` extension) |
| `encoding` | string | No | File encoding, default `utf-8`; supports `utf-8`, `utf-16`/`utf-16le`/`utf-16be`, `gbk`/`gb2312`/`gb18030` |
| `stop_on_error` | bool | No | Whether to stop on error during execution, default `true` |
| `fetch_results` | bool | No | Whether to return query results, default `false`; set `true` to return the result set of SELECTs |
| `limit` | int | No | Pagination row limit (same rules as `execute_sql`) |
| `offset` | int | No | Pagination rows to skip (same rules as `execute_sql`) |

Processing flow: read file (decode per `encoding`) → strip comments → split statements → **audit each statement** for security (if any statement fails, the whole file is rejected and `failed_index` is returned) → execute sequentially on the same connection (`stop_on_error` controls whether to continue after an error).

Returns: `status`, `file_path` (resolved absolute path), `file_size`, `statement_count`, `results` (one entry per statement, with `statement_index`, `status`, `affected_rows` or `data`/`count`/`pagination`, and `message` on error). If blocked because a statement failed the security check, it additionally includes `failed_index`, `file_path`, `file_size`, `statement_count`.

### `get_sql_file_allowed_dirs`

Returns the whitelist of directories `execute_sql_file` may read from and their availability (exists, is a directory, writable), plus a recommended directory to write to.

- Parameters: none
- Returns: `allowed_dirs` (array of directory paths), `directories` (each with `path`/`exists`/`is_dir`/`writable`), `recommended_dir` (first writable directory, or `null` if none), `required_extension` (`.sql`), `path_separator`, `usage`

### `explain_sql`

Shows the SQL execution plan. Pass the **original SQL**; the tool applies the same security audit as `execute_sql`, then wraps it as an execution-plan query for the current database dialect:

| Database | Wrapping |
| --- | --- |
| DM | `EXPLAIN FOR <SQL>` (returns structured plan rows; the DM Go driver does not support Query on plain `EXPLAIN` and reports 9005 非查询SQL语句) |
| MySQL / PostgreSQL | `EXPLAIN <SQL>` |
| Oracle | `EXPLAIN PLAN FOR <SQL>` (then queries `DBMS_XPLAN.DISPLAY()` to return plan rows) |
| SQLite | `EXPLAIN QUERY PLAN <SQL>` |

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `sql` | string | Yes | The SQL to analyze (original SQL; the tool adds the EXPLAIN prefix) |
| `schema` | string | No | Target schema; defaults to the current session schema; must be within the allowed range |

Returns: `status`, `data` (array of plan rows), `count`, `columns` (array of plan column names), `schema`.

Note: in read-only mode only read-only SQL can be analyzed; cross-database/injection security rules are identical to `execute_sql`.

### `list_tables`

Lists all tables in the specified schema.

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `schema` | string | No | Target schema; defaults to the current session schema (default `DB_SCHEMA`); must be within the allowed range |

Returns: `status`, `data` (array of table names), `count`, `schema`. Returns a security restriction error if the target is not in the allowed list.

### `describe_table`

Queries the table structure: each column's name, data type, nullability, default value, comment, and the primary key columns.

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `table` | string | Yes | Table name; must match the name returned by `list_tables` (case as stored by the database) |
| `schema` | string | No | Target schema; defaults to the current session schema (default `DB_SCHEMA`); must be within the allowed range |

Returns:

- `schema`, `table`, `count` (number of columns)
- `columns`: array, each `{name, type, nullable, default?, comment?, primary_key?}` (`default`/`comment` omitted when empty; `primary_key` appears only on primary key columns and is `true`)
- `primary_keys`: array of primary key column names

Notes and limitations:

- Data sources per database: DM/Oracle use `USER_TAB_COLUMNS` + `USER_COL_COMMENTS` + `USER_CONSTRAINTS`/`USER_CONS_COLUMNS`; MySQL uses `information_schema.COLUMNS`; PostgreSQL uses `information_schema.columns` + `table_constraints`/`key_column_usage`; SQLite uses `pragma_table_info`.
- Returns an error when the table does not exist or is not accessible (with `schema`, `table` fields); table name case must match `list_tables` output (e.g. uppercase by default on DM/Oracle).
- Table names may only contain letters, digits, `_`, `$`, `#` and CJK characters; other characters (e.g. spaces, quotes, semicolons) are rejected to prevent injection.
- Comments are returned on MySQL and DM/Oracle; SQLite has no column comments; PostgreSQL currently returns an empty string.
- Primary keys: MySQL via `COLUMN_KEY='PRI'`, SQLite via the `pk` column; DM/Oracle/PostgreSQL additionally query constraint views.

### `count_tables`

Counts the number of tables in the specified schema.

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `schema` | string | No | Target schema; defaults to the current session schema; must be within the allowed range |

Returns: `status`, `count`, `schema`.

### `switch_schema`

Switches the current schema of the **current MCP session** (does not affect other sessions). Only available when `DB_ALLOWED_SCHEMAS` is configured, and the target must be in the allowed list.

| Parameter | Type | Required | Description |
| --- | --- | --- | --- |
| `schema` | string | Yes | Name of the schema to switch to (must be in `DB_ALLOWED_SCHEMAS`) |

Returns: `status`, `schema`, `message` (`"已切换到SCHEMA: <name>"`). Returns an error "未启用多SCHEMA模式" if `DB_ALLOWED_SCHEMAS` is not set; returns a security restriction error if the target is not in the allowed list.

### Pagination and ROWNUM Notes

- `limit` / `offset` on `execute_sql` / `execute_sql_file` wraps the original query in the current dialect's pagination SQL (DM: `SELECT * FROM (<SQL>) LIMIT ? OFFSET ?`); when omitted, `execute_sql` limits the result to `DB_MAX_QUERY_ROWS` rows by default.
- If the SQL already paginates with `ROWNUM`, do not pass `limit` / `offset` — passing both is rejected with an error; when omitted, the tool does not add the default row cap and executes according to the SQL's own `ROWNUM` semantics, avoiding double pagination that could yield fewer or unexpected rows.
- In DM, `WHERE ROWNUM <= N AND ROWNUM > M` always returns empty; write pagination as `SELECT * FROM (SELECT A.*, ROWNUM RN FROM (...) A WHERE ROWNUM <= N) WHERE RN > M`. `ROWNUM` truncation happens before `ORDER BY`, so to get the top N rows after sorting, write `SELECT * FROM (SELECT ... ORDER BY ...) WHERE ROWNUM <= N`.

## Security Audit Rules

- Read-only mode: only statements starting with `SELECT` / `WITH` / `EXPLAIN` / `SHOW` / `DESC` / `DESCRIBE` / `VALUES` are allowed, and the whole statement must not contain write keywords (`INSERT`/`UPDATE`/`DELETE`/`MERGE`/`TRUNCATE`/`CREATE`/`ALTER`/`DROP`, etc.); blocks `SELECT ... INTO OUTFILE/DUMPFILE`, `SELECT ... INTO variable`, `SELECT ... FOR UPDATE/FOR SHARE`, and side-effect functions such as `nextval`/`pg_sleep`/`pg_read_file`/`load_file`/`sys_exec`;
- Schema/database whitelist and cross-schema/cross-database detection (supports `"` and `` ` `` identifiers; schema prefix validation for `COMMENT ON`; blocks `@` DB Links, `OWNER..TABLE` shorthand, `OPENQUERY`; blocks `SHOW TABLES FROM/IN <non-whitelisted database>` and `SHOW DATABASES`/`SHOW SCHEMAS`);
- Injection pattern detection (multi-statements, `--` / `/* */` / MySQL `#` comments, dangerous package identifiers such as `EXEC`/`CALL`/`XP_`/`SP_`/`DBMS_`/`UTL_`/`SYS_`);
- DDL/DCL whitelist (allows CREATE/ALTER/DROP for tables/indexes/sequences/views; blocks GRANT/REVOKE and other DDL);
- Metadata OWNER filter validation, `COMMENT ON COLUMN` batch comment validation (executed via `execute_sql_file`), SQL file path whitelist.

## Drivers

| Database | Driver |
| --- | --- |
| DM | `github.com/godoes/gorm-dameng/dm8` (embeds the official DM Go driver, driver name `dm`) |
| MySQL | `github.com/go-sql-driver/mysql` |
| PostgreSQL | `github.com/lib/pq` |
| Oracle | `github.com/sijms/go-ora/v2` (pure Go, driver name `oracle`) |
| SQLite | `github.com/mattn/go-sqlite3` |

## Project Layout

```
cmd/universal-db-mcp/  entry point (stdio / HTTP transport, auth middleware, logging)
internal/config/       environment variable and config parsing (.env file loading)
internal/dialect/      database dialect abstraction with dm/mysql/postgres/oracle/sqlite implementations
internal/sqlguard/     SQL lexer, statement splitting, comment stripping and security auditing
internal/store/        connection pools, session-level schema state, query and batch execution
internal/server/       implementation and registration of the 9 MCP tools
internal/version/      version and service name constants
internal/daemon/       HTTP background running (no window / detached terminal) and pid file handling
scripts/               unified launcher mcp.bat / mcp.sh (start/stop/stdio/add subcommands) and .env.example
bin/                   build output directory (not tracked; distributed via GitHub Releases or generated by local go build)
```

> Release flow: `.github/workflows/release.yml` builds and packages Windows/Linux/macOS artifacts (`bin/<binary>` + `scripts/`) and uploads them to the corresponding GitHub Release when a tag is pushed (e.g. `v0.1.0`) or manually triggered on the Actions page.

## License

MIT, see [LICENSE](LICENSE).

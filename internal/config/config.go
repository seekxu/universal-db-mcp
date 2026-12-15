package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 保存通用数据库 MCP 服务器的运行配置。
type Config struct {
	DBType         string // dm / mysql / postgres / oracle / sqlite
	Host           string
	Port           int
	User           string
	Password       string
	Schema         string
	OracleSID      string // Oracle SID；为空时把 DB_SCHEMA 作为 service_name
	OracleVersion  int    // Oracle 主版本号（如 11/12/19）；>0 时强制使用，跳过自动探测
	AllowedSchemas []string
	ReadOnly       bool
	LogLevel       slog.Level
	SQLFileDirs    []string
	Transport      string
	HTTPAddr       string
	HTTPToken      string
	MaxQueryRows   int // 单次查询返回的最大行数，<=0 表示默认 1000
	QueryTimeout   int // 单次数据库操作超时秒数，<=0 表示默认 60
	SessionTimeout int // HTTP 空闲会话超时（分钟），<=0 表示不超时
	MaxOpenConns   int // 每个 Schema 连接池的最大连接数，<=0 表示默认 8
}

// DamengURL 构建达梦连接串（dm://user:password@host:port?schema=...）。
// 保留此函数以兼容旧配置与调用方。
func DamengURL(user, password, host string, port int, options map[string]string) string {
	q := url.Values{}
	for k, v := range options {
		if v == "" {
			continue
		}
		q.Add(k, v)
	}
	u := &url.URL{
		Scheme:   "dm",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, strconv.Itoa(port)),
		RawQuery: q.Encode(),
	}
	return u.String()
}

// ParseBool 将字符串解析为布尔值。
func ParseBool(val string) bool {
	switch strings.ToUpper(strings.TrimSpace(val)) {
	case "TRUE", "1", "YES", "ON":
		return true
	default:
		return false
	}
}

func parsePositiveInt(raw string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 {
		return n
	}
	return def
}

func parseLogLevel(val string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(val)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARNING", "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func parseAllowedSchemas(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if s := strings.ToUpper(strings.TrimSpace(part)); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// splitPathList 按系统路径分隔符拆分目录列表；同时兼容 ';'，便于从 Windows 配置迁移。
func splitPathList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	sep := string(os.PathListSeparator)
	normalized := raw
	if sep != ";" {
		normalized = strings.ReplaceAll(normalized, ";", sep)
	}
	var out []string
	for _, part := range strings.Split(normalized, sep) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if abs, err := filepath.Abs(part); err == nil {
			part = abs
		}
		out = append(out, filepath.Clean(part))
	}
	return out
}

func envFirst(keys ...string) string {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func envBool(keys ...string) bool {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
			return ParseBool(v)
		}
	}
	return false
}

func envInt(def int, keys ...string) int {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
			return parsePositiveInt(v, def)
		}
	}
	return def
}

// NormalizeDBType 统一数据库类型名称。
func NormalizeDBType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "dm", "dameng", "dm8":
		return "dm"
	case "mysql", "mariadb":
		return "mysql"
	case "postgres", "postgresql", "pg", "pgx":
		return "postgres"
	case "oracle", "ora", "orcl":
		return "oracle"
	case "sqlite", "sqlite3":
		return "sqlite"
	default:
		return strings.ToLower(strings.TrimSpace(t))
	}
}

func defaultPort(dbType string) int {
	switch dbType {
	case "mysql":
		return 3306
	case "postgres":
		return 5432
	case "oracle":
		return 1521
	default:
		return 5236
	}
}

// Load 从环境变量加载配置。优先使用通用 DB_* 变量，同时兼容 DAMENG_* 旧变量。
func Load() (*Config, error) {
	// 未显式配置 DB_TYPE 时，若存在 DAMENG_* 变量则继续按达梦运行，保持向后兼容。
	dbTypeRaw := envFirst("DB_TYPE")
	if dbTypeRaw == "" {
		if envFirst("DAMENG_HOST", "DAMENG_USER", "DAMENG_PASSWORD") != "" {
			dbTypeRaw = "dm"
		} else {
			dbTypeRaw = "dm"
		}
	}
	dbType := NormalizeDBType(dbTypeRaw)

	host := envFirst("DB_HOST", "DAMENG_HOST")
	user := envFirst("DB_USER", "DAMENG_USER")
	password := ""
	for _, k := range []string{"DB_PASSWORD", "DAMENG_PASSWORD"} {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			password = v
			break
		}
	}
	schema := envFirst("DB_SCHEMA", "DAMENG_SCHEMA")
	port := envInt(defaultPort(dbType), "DB_PORT", "DAMENG_PORT")

	allowed := parseAllowedSchemas(envFirst("DB_ALLOWED_SCHEMAS", "DAMENG_ALLOWED_SCHEMAS"))
	if len(allowed) > 0 && schema != "" {
		upper := strings.ToUpper(schema)
		found := false
		for _, s := range allowed {
			if s == upper {
				found = true
				break
			}
		}
		if !found {
			slog.Warn("DB_SCHEMA 不在 DB_ALLOWED_SCHEMAS 列表中，已自动追加", "schema", schema)
			allowed = append(allowed, upper)
		}
	}

	dirs := splitPathList(envFirst("DB_SQL_FILE_ALLOWED_DIRS", "DAMENG_SQL_FILE_ALLOWED_DIRS"))
	if len(dirs) == 0 {
		cwd, err := os.Getwd()
		if err != nil {
			cwd = "."
		}
		dirs = []string{filepath.Clean(cwd)}
	}

	transport := strings.ToLower(envFirst("DB_TRANSPORT", "DAMENG_TRANSPORT"))
	if transport == "" {
		transport = "stdio"
	}
	httpAddr := envFirst("DB_HTTP_ADDR", "DAMENG_HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = "127.0.0.1:18765"
	}

	cfg := &Config{
		DBType:         dbType,
		Host:           host,
		Port:           port,
		User:           user,
		Password:       password,
		Schema:         schema,
		OracleSID:      envFirst("DB_ORACLE_SID"),
		OracleVersion:  envInt(0, "DB_ORACLE_VERSION"),
		AllowedSchemas: allowed,
		ReadOnly:       envBool("DB_READ_ONLY", "DAMENG_READ_ONLY"),
		LogLevel:       parseLogLevel(envFirst("DB_LOG_LEVEL", "DAMENG_LOG_LEVEL")),
		SQLFileDirs:    dirs,
		Transport:      transport,
		HTTPAddr:       httpAddr,
		HTTPToken:      envFirst("DB_HTTP_TOKEN", "DAMENG_HTTP_TOKEN"),
		MaxQueryRows:   envInt(1000, "DB_MAX_QUERY_ROWS", "DAMENG_MAX_QUERY_ROWS"),
		QueryTimeout:   envInt(60, "DB_QUERY_TIMEOUT", "DAMENG_QUERY_TIMEOUT"),
		SessionTimeout: envInt(30, "DB_SESSION_TIMEOUT", "DAMENG_SESSION_TIMEOUT"),
		MaxOpenConns:   envInt(8, "DB_MAX_OPEN_CONNS", "DAMENG_MAX_OPEN_CONNS"),
	}

	var missing []string
	switch dbType {
	case "sqlite":
		if schema == "" {
			schema = "main"
			cfg.Schema = schema
		}
		if host == "" {
			missing = append(missing, "DB_PATH")
		}
	default:
		if host == "" {
			missing = append(missing, "DB_HOST")
		}
		if user == "" {
			missing = append(missing, "DB_USER")
		}
		if password == "" {
			missing = append(missing, "DB_PASSWORD")
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("缺失环境变量配置: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// ResolveSchema 解析请求的目标 Schema，不在允许范围内时返回空字符串。
func (c *Config) ResolveSchema(requested string) string {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return c.Schema
	}
	upper := strings.ToUpper(requested)
	if len(c.AllowedSchemas) == 0 {
		if upper == strings.ToUpper(c.Schema) {
			return c.Schema
		}
		return ""
	}
	for _, s := range c.AllowedSchemas {
		if s == upper {
			return requested
		}
	}
	return ""
}

// AllowedList 返回允许的 Schema 列表，未配置时回退为默认 Schema。
func (c *Config) AllowedList() []string {
	if len(c.AllowedSchemas) > 0 {
		return c.AllowedSchemas
	}
	if c.Schema != "" {
		return []string{c.Schema}
	}
	return nil
}

// IsAllowedSchema 判断 Schema 是否在允许范围内（大小写不敏感）。
func (c *Config) IsAllowedSchema(name string) bool {
	upper := strings.ToUpper(name)
	for _, s := range c.AllowedList() {
		if strings.ToUpper(s) == upper {
			return true
		}
	}
	return false
}

// IsLoopbackAddr 判断监听地址是否仅绑定在本机回环地址上。
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false
	}
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ValidateHTTPSecurity 校验 HTTP 模式安全约束：非回环地址监听时必须配置 token。
func (c *Config) ValidateHTTPSecurity() error {
	if c.HTTPToken == "" && !IsLoopbackAddr(c.HTTPAddr) {
		return fmt.Errorf("HTTP 模式监听地址 %s 并非仅本机回环地址，必须设置 DB_HTTP_TOKEN（或 DAMENG_HTTP_TOKEN）环境变量后再启动（或改用 127.0.0.1/<端口> 仅本机监听）", c.HTTPAddr)
	}
	return nil
}

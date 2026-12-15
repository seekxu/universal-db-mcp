package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/seekxu/universal-db-mcp/internal/config"
	"github.com/seekxu/universal-db-mcp/internal/dialect"
	"github.com/seekxu/universal-db-mcp/internal/sqlguard"
)

// Store 管理数据库连接与按会话隔离的 Schema/Database 状态。
// 会话键为空（stdio 模式或未携带会话标识的调用）时回退到默认 Schema（DB_SCHEMA）。
type Store struct {
	cfg      *config.Config
	dialect  dialect.Dialect
	mu       sync.RWMutex
	sessions map[string]string // sessionID -> 当前操作 Schema

	// 连接池按 Schema 维度缓存：每个 Schema 一个 *sql.DB，池内连接在创建时
	// 已通过 DSN 指定 schema 并执行 SET SCHEMA / SET CHAR_CODE UTF-8，可安全复用。
	poolMu sync.Mutex
	pools  map[string]*sql.DB // schema（大写规范化）-> 连接池
}

// New 创建 Store，按配置的数据库类型选择方言，初始 Schema 为配置中的 DB_SCHEMA。
func New(cfg *config.Config) (*Store, error) {
	d, err := dialect.Get(cfg.DBType)
	if err != nil {
		return nil, err
	}
	return &Store{
		cfg:      cfg,
		dialect:  d,
		sessions: make(map[string]string),
		pools:    make(map[string]*sql.DB),
	}, nil
}

// Dialect 返回当前数据库方言。
func (s *Store) Dialect() dialect.Dialect { return s.dialect }

// maxOpenConns 返回每个 Schema 连接池的最大连接数（默认 8）。
func (s *Store) maxOpenConns() int {
	if s.cfg.MaxOpenConns > 0 {
		return s.cfg.MaxOpenConns
	}
	return 8
}

// pool 获取（或懒创建）指定 Schema 的连接池。
// 若池内连接出现异常被驱动关闭，database/sql 会自动补齐，无需在此处理。
func (s *Store) pool(targetSchema string) (*sql.DB, error) {
	key := strings.ToUpper(targetSchema)
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	if db, ok := s.pools[key]; ok {
		return db, nil
	}
	db, err := sql.Open(s.dialect.DriverName(), s.dsn(targetSchema))
	if err != nil {
		return nil, err
	}
	max := s.maxOpenConns()
	db.SetMaxOpenConns(max)
	db.SetMaxIdleConns(max)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)
	s.pools[key] = db
	return db, nil
}

// Close 关闭所有缓存的连接池。
func (s *Store) Close() {
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	for _, db := range s.pools {
		_ = db.Close()
	}
	s.pools = make(map[string]*sql.DB)
}

// CurrentSchema 返回指定会话当前操作的 Schema；未切换过或会话键为空时返回默认 Schema。
func (s *Store) CurrentSchema(sessionID string) string {
	if sessionID == "" {
		return s.cfg.Schema
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if cur, ok := s.sessions[sessionID]; ok && cur != "" {
		return cur
	}
	return s.cfg.Schema
}

// SwitchSchema 切换指定会话当前操作 Schema，必须在允许列表内且已配置 DB_ALLOWED_SCHEMAS。
func (s *Store) SwitchSchema(sessionID, schema string) error {
	if len(s.cfg.AllowedSchemas) == 0 {
		return fmt.Errorf("未启用多SCHEMA模式。请设置 DB_ALLOWED_SCHEMAS 环境变量以启用")
	}
	if !s.cfg.IsAllowedSchema(schema) {
		return fmt.Errorf("安全性限制：'%s' 不在允许的SCHEMA列表中。允许: %s", schema, strings.Join(s.cfg.AllowedSchemas, ", "))
	}
	if sessionID == "" {
		return nil
	}
	s.mu.Lock()
	s.sessions[sessionID] = schema
	s.mu.Unlock()
	return nil
}

// ClearSession 清理已关闭会话的 Schema 状态，避免长期运行时状态累积。
func (s *Store) ClearSession(sessionID string) {
	if sessionID == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, sessionID)
	s.mu.Unlock()
}

// dsn 通过方言构建连接串。
func (s *Store) dsn(targetSchema string) string {
	return s.dialect.BuildDSN(s.cfg, targetSchema)
}

// queryTimeout 返回查询超时时间。
func (s *Store) queryTimeout() time.Duration {
	if s.cfg.QueryTimeout > 0 {
		return time.Duration(s.cfg.QueryTimeout) * time.Second
	}
	return DefaultTimeout
}

// withConn 从对应 Schema 的连接池借用连接后执行 fn。
// 连接池连接在创建时已设置好 Schema 与字符集，这里只做借用与归还。
func (s *Store) withConn(ctx context.Context, targetSchema string, fn func(*sql.Conn) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.queryTimeout())
		defer cancel()
	}

	db, err := s.pool(targetSchema)
	if err != nil {
		return err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	// 达梦：连接建池时通过 DSN 的 schema 参数已设置过，这里按需兜底并设置字符集。
	// MySQL/PostgreSQL/SQLite：连接串中直接指定 database/search_path，无需额外 SET 语句。
	if s.dialect.Name() == "dm" && targetSchema != "" {
		cur := connCurrentSchema(ctx, conn)
		if cur == "" || !strings.EqualFold(cur, targetSchema) {
			if _, err := conn.ExecContext(ctx, setSchemaSQL(targetSchema)); err != nil {
				return err
			}
		}
	}
	if s.dialect.Name() == "dm" {
		// 字符集设置失败不阻断后续操作，与原有会话行为保持一致。
		_, _ = conn.ExecContext(ctx, "SET CHAR_CODE UTF-8")
	}
	// Oracle：首次建立连接后探测服务端版本，供分页等与版本相关的语法选择使用。
	if s.dialect.Name() == "oracle" {
		s.probeOracleVersion(ctx, conn)
	}
	return fn(conn)
}

// setSchemaSQL 构造设置 Schema 的语句，对标识符内的双引号做转义。
func setSchemaSQL(schema string) string {
	return fmt.Sprintf("SET SCHEMA \"%s\"", strings.ReplaceAll(schema, "\"", "\"\""))
}

// probeOracleVersion 探测 Oracle 服务端版本并写入方言（仅首次生效）。
// 配置了 DB_ORACLE_VERSION（>0）时直接采用配置值并跳过探测；
// 否则优先查 v$instance（需要权限），失败则降级到 product_component_version（一般用户可查）。
// 版本探测失败不影响正常查询：方言会保持默认的兼容写法。
func (s *Store) probeOracleVersion(ctx context.Context, conn *sql.Conn) {
	va, ok := s.dialect.(dialect.VersionAware)
	if !ok || va.ServerVersion() != 0 {
		return
	}
	if s.cfg.OracleVersion > 0 {
		va.SetServerVersion(s.cfg.OracleVersion)
		return
	}
	major := 0
	if v, err := queryOracleMajorVersion(ctx, conn, "SELECT VERSION FROM V$INSTANCE"); err == nil {
		major = v
	}
	if major == 0 {
		if v, err := queryOracleMajorVersion(ctx, conn, "SELECT VERSION FROM PRODUCT_COMPONENT_VERSION WHERE PRODUCT LIKE '%Oracle Database%'"); err == nil {
			major = v
		}
	}
	if major > 0 {
		va.SetServerVersion(major)
	}
}

// queryOracleMajorVersion 执行返回单列版本字符串的查询并解析主版本号。
// 版本字符串形如 "11.2.0.4.0"、"19.3.0.0.0"、"12.1.0.2.0"。
func queryOracleMajorVersion(ctx context.Context, conn *sql.Conn, query string) (int, error) {
	var version string
	if err := conn.QueryRowContext(ctx, query).Scan(&version); err != nil {
		return 0, err
	}
	return parseMajorVersion(version), nil
}

// parseMajorVersion 从 "19.3.0.0.0" 形式的版本串中取出主版本号（19）。
func parseMajorVersion(version string) int {
	dot := strings.Index(version, ".")
	if dot > 0 {
		version = version[:dot]
	}
	n := 0
	for _, ch := range strings.TrimSpace(version) {
		if ch < '0' || ch > '9' {
			break
		}
		n = n*10 + int(ch-'0')
	}
	return n
}

// connCurrentSchema 读取连接当前 Schema（达梦通过 SYS_CONTEXT 获取当前 Schema）。
// 使用传入的 ctx 以便受查询超时约束。
func connCurrentSchema(ctx context.Context, conn *sql.Conn) string {
	var cur string
	if err := conn.QueryRowContext(ctx, "SELECT SYS_CONTEXT('USERENV','CURRENT_SCHEMA') FROM DUAL").Scan(&cur); err != nil {
		return ""
	}
	return cur
}

// Ping 测试数据库连接。
func (s *Store) Ping(ctx context.Context, targetSchema string) error {
	return s.withConn(ctx, targetSchema, func(*sql.Conn) error { return nil })
}

// Row 是查询返回的一行数据。
type Row map[string]any

// Query 执行查询语句并按列名返回行数据。行数超过 maxRows 时返回错误，避免结果集过大。
func (s *Store) Query(ctx context.Context, targetSchema, sqlText string) ([]Row, []string, error) {
	return s.QueryLimit(ctx, targetSchema, sqlText, s.maxRows())
}

// QueryLimit 执行查询并限制最多返回 maxRows 行；超限时报错并提示使用 limit/offset 分页。
func (s *Store) QueryLimit(ctx context.Context, targetSchema, sqlText string, maxRows int) ([]Row, []string, error) {
	var rows []Row
	var cols []string
	err := s.withConn(ctx, targetSchema, func(conn *sql.Conn) error {
		var qerr error
		rows, cols, qerr = queryOnConn(ctx, conn, sqlText, maxRows)
		return qerr
	})
	return rows, cols, err
}

func (s *Store) maxRows() int {
	if s.cfg.MaxQueryRows > 0 {
		return s.cfg.MaxQueryRows
	}
	return 1000
}

// QueryOne 执行查询并返回第一行（没有数据时返回 nil）。
func (s *Store) QueryOne(ctx context.Context, targetSchema, sqlText string) (Row, error) {
	rows, _, err := s.QueryLimit(ctx, targetSchema, sqlText, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// Exec 执行单条写语句并返回受影响行数。
func (s *Store) Exec(ctx context.Context, targetSchema, sqlText string) (int64, error) {
	var affected int64
	err := s.withConn(ctx, targetSchema, func(conn *sql.Conn) error {
		r, err := conn.ExecContext(ctx, sqlText)
		if err != nil {
			return err
		}
		affected, _ = r.RowsAffected()
		return nil
	})
	return affected, err
}

// ExecBatch 在同一连接上逐条执行语句；fn 返回错误且 stopOnError 为 true 时停止。
// 返回的 errs 与已执行的语句一一对应，连接本身的打开/初始化失败通过 err 返回。
func (s *Store) ExecBatch(ctx context.Context, targetSchema string, statements []string, stopOnError bool, fn func(index int, conn *Conn, statement string) error) ([]error, error) {
	var errs []error
	err := s.withConn(ctx, targetSchema, func(conn *sql.Conn) error {
		errs = make([]error, 0, len(statements))
		for i, stmt := range statements {
			terr := fn(i, conn, stmt)
			errs = append(errs, terr)
			if terr != nil && stopOnError {
				break
			}
		}
		return nil
	})
	return errs, err
}

// ExecOnConn 在已有连接上执行单条写语句，返回受影响行数。
func ExecOnConn(ctx context.Context, conn *Conn, sqlText string) (int64, error) {
	r, err := conn.ExecContext(ctx, sqlText)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return n, nil
}

// Conn 类型别名使调用方无需直接依赖 database/sql 处理批量回调。
type Conn = sql.Conn

// QueryOnConn 在同一连接上执行查询并返回行与列名，供批量脚本语句复用。
func (s *Store) QueryOnConn(ctx context.Context, conn *Conn, sqlText string, maxRows int) ([]Row, []string, error) {
	return queryOnConn(ctx, conn, sqlText, maxRows)
}

func queryOnConn(ctx context.Context, conn *Conn, sqlText string, maxRows int) ([]Row, []string, error) {
	rs, err := conn.QueryContext(ctx, sqlText)
	if err != nil {
		return nil, nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, nil, err
	}
	var rows []Row
	for rs.Next() {
		if maxRows > 0 && len(rows) >= maxRows {
			return nil, nil, fmt.Errorf("查询结果超过最大行数限制 %d，请使用 limit/offset 分页或增加过滤条件后重试", maxRows)
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, nil, err
		}
		row := make(Row, len(cols))
		for i, c := range cols {
			row[c] = normalizeValue(vals[i])
		}
		rows = append(rows, row)
	}
	return rows, cols, rs.Err()
}

// ListTables 返回指定 Schema/Database 下的所有表名。
func (s *Store) ListTables(ctx context.Context, schema string) ([]string, error) {
	rows, _, err := s.QueryLimit(ctx, schema, s.dialect.ListTablesSQL(schema), 0)
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0, len(rows))
	for _, row := range rows {
		for _, key := range []string{"TABLE_NAME", "table_name", "name"} {
			if v, ok := row[key]; ok && v != nil {
				tables = append(tables, fmt.Sprint(v))
				break
			}
		}
	}
	return tables, nil
}

// ColumnInfo 描述表的一列。
type ColumnInfo struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Nullable   bool   `json:"nullable"`
	Default    string `json:"default,omitempty"`
	Comment    string `json:"comment,omitempty"`
	PrimaryKey bool   `json:"primary_key,omitempty"`
}

// DescribeTable 返回指定表的列信息（列名、类型、是否可空、默认值、注释、主键）。
// 表不存在（或没有权限）时返回空切片且无错误，由调用方决定如何提示。
func (s *Store) DescribeTable(ctx context.Context, schema, table string) ([]ColumnInfo, error) {
	rows, _, err := s.QueryLimit(ctx, schema, s.dialect.DescribeTableSQL(schema, table), 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []ColumnInfo{}, nil
	}

	pkSet := map[string]bool{}
	if pkSQL := s.dialect.PrimaryKeySQL(schema, table); pkSQL != "" {
		pkRows, _, pkErr := s.QueryLimit(ctx, schema, pkSQL, 0)
		if pkErr == nil {
			for _, r := range pkRows {
				if name := rowString(r, "COLUMN_NAME"); name != "" {
					pkSet[strings.ToUpper(name)] = true
				}
			}
		}
	}

	cols := make([]ColumnInfo, 0, len(rows))
	for _, r := range rows {
		name := rowString(r, "COLUMN_NAME")
		if name == "" {
			continue
		}
		nullable := false
		switch strings.ToUpper(rowString(r, "IS_NULLABLE")) {
		case "YES", "Y", "TRUE", "1":
			nullable = true
		}
		pk := strings.EqualFold(rowString(r, "COLUMN_KEY"), "PRI") || pkSet[strings.ToUpper(name)]
		cols = append(cols, ColumnInfo{
			Name:       name,
			Type:       rowString(r, "DATA_TYPE"),
			Nullable:   nullable,
			Default:    rowString(r, "COLUMN_DEFAULT"),
			Comment:    rowString(r, "COLUMN_COMMENT"),
			PrimaryKey: pk,
		})
	}
	return cols, nil
}

// rowString 大小写不敏感地读取行中指定列，非字符串值转为字符串；nil 返回空串。
func rowString(row Row, col string) string {
	for k, v := range row {
		if strings.EqualFold(k, col) && v != nil {
			return fmt.Sprint(v)
		}
	}
	return ""
}

// CountTables 统计指定 Schema/Database 下的表数量。
func (s *Store) CountTables(ctx context.Context, schema string) (int64, error) {
	row, err := s.QueryOne(ctx, schema, s.dialect.CountTablesSQL(schema))
	if err != nil || row == nil {
		return 0, err
	}
	for _, key := range []string{"CNT", "cnt", "COUNT(*)", "count"} {
		if v, ok := row[key]; ok {
			return toInt64(v), nil
		}
	}
	return 0, nil
}

func toInt64(v any) int64 {
	switch n := normalizeValue(v).(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case string:
		var out int64
		fmt.Sscan(n, &out)
		return out
	default:
		var out int64
		fmt.Sscan(fmt.Sprint(n), &out)
		return out
	}
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case time.Time:
		return x.Format(time.RFC3339Nano)
	case json.Number:
		return x.String()
	default:
		return x
	}
}

// PlanStatement 按当前数据库方言与 execute_sql/execute_sql_file 的分页规则生成最终执行的 SQL。
func (s *Store) PlanStatement(statement string, fetchResults bool, limit, offset *int) (sqlText string, isSelect bool) {
	isSelect = sqlguard.IsSelectStatement(statement)
	sqlText = statement
	if isSelect && fetchResults && (limit != nil || offset != nil) {
		effLimit := 1000
		if limit != nil {
			effLimit = *limit
		}
		effOffset := 0
		if offset != nil {
			effOffset = *offset
		}
		sqlText = s.dialect.PaginateSQL(statement, effLimit, effOffset)
	}
	return sqlText, isSelect
}

// DecodeSQLBytes 按 encoding 解码 SQL 文件字节为 UTF-8 字符串。
// 支持 utf-8（自动去 BOM）、utf-16/utf-16le/utf-16be（含 BOM 识别）、gbk/gb2312/gb18030/cp936。
func DecodeSQLBytes(raw []byte, encoding string) (string, error) {
	enc := strings.ToLower(strings.TrimSpace(encoding))
	switch enc {
	case "", "utf-8", "utf8":
		raw = stripUTF8BOM(raw)
		return string(raw), nil
	case "utf-16", "utf16":
		return decodeUTF16(raw), nil
	case "utf-16le", "utf16le":
		if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
			raw = raw[2:]
		} else if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
			raw = raw[2:]
			return decodeUTF16BE(raw), nil
		}
		return decodeUTF16LE(raw), nil
	case "utf-16be", "utf16be":
		if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
			raw = raw[2:]
		} else if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
			raw = raw[2:]
			return decodeUTF16LE(raw), nil
		}
		return decodeUTF16BE(raw), nil
	case "gbk", "gb2312", "cp936":
		raw = stripUTF8BOM(raw)
		out, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
		if err != nil {
			return "", fmt.Errorf("GBK 解码失败: %w", err)
		}
		return string(out), nil
	case "gb18030":
		raw = stripUTF8BOM(raw)
		out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw)
		if err != nil {
			return "", fmt.Errorf("GB18030 解码失败: %w", err)
		}
		return string(out), nil
	default:
		return "", fmt.Errorf("不支持的编码: %s（支持 utf-8、utf-16、utf-16le、utf-16be、gbk、gb2312、gb18030）", encoding)
	}
}

func stripUTF8BOM(raw []byte) []byte {
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return raw[3:]
	}
	return raw
}

func decodeUTF16(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		return decodeUTF16BE(raw[2:])
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		return decodeUTF16LE(raw[2:])
	}
	return decodeUTF16LE(raw)
}

func decodeUTF16LE(raw []byte) string {
	u := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		u = append(u, uint16(raw[i])|uint16(raw[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

func decodeUTF16BE(raw []byte) string {
	u := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		u = append(u, uint16(raw[i])<<8|uint16(raw[i+1]))
	}
	return string(utf16.Decode(u))
}

// PathUnder 判断 path 是否位于 parent 目录内。
func PathUnder(path, parent string) bool {
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// ResolveSQLFile 校验 SQL 文件路径：必须是 .sql 文件、存在且位于白名单目录内。
func ResolveSQLFile(filePath string, allowedDirs []string) (string, error) {
	if strings.TrimSpace(filePath) == "" {
		return "", fmt.Errorf("SQL file path is required")
	}
	abs, err := filepath.Abs(strings.TrimSpace(filePath))
	if err != nil {
		return "", err
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("SQL file path does not exist or is not a file: %s", abs)
	}
	if !strings.EqualFold(filepath.Ext(realPath), ".sql") {
		return "", fmt.Errorf("SQL file path must point to a .sql file")
	}
	info, err := os.Stat(realPath)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("SQL file path does not exist or is not a file: %s", abs)
	}
	for _, dir := range allowedDirs {
		realDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			realDir = dir
		}
		if PathUnder(realPath, realDir) {
			return realPath, nil
		}
	}
	return "", fmt.Errorf("SQL file path is outside allowed directories: %s", strings.Join(allowedDirs, ", "))
}

package dialect

import (
	"strings"
	"sync/atomic"

	goora "github.com/sijms/go-ora/v2"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

// oracleDialect 是 Oracle（go-ora 驱动）的方言实现。
// Oracle 的 Schema 与用户同名，USER_TABLES 返回当前登录用户下的表。
type oracleDialect struct {
	// serverVersion 是连接后探测到的数据库主版本号（如 11、12、19），0 表示尚未探测。
	serverVersion atomic.Int32
}

func (*oracleDialect) Name() string       { return "oracle" }
func (*oracleDialect) DriverName() string { return "oracle" }

// BuildDSN 构建 go-ora 连接串：
//
//	oracle://user:password@host:port/service_name?SID=...&TIMEOUT=...
//
// 配置 DB_ORACLE_SID 时使用 SID 方式连接（service_name 留空）；
// 否则把 DB_SCHEMA 作为 service_name（Oracle 默认监听 1521 的 ORCL/ORCLPDB1 等服务名）。
func (*oracleDialect) BuildDSN(cfg *config.Config, targetSchema string) string {
	port := cfg.Port
	if port <= 0 {
		port = 1521
	}
	opts := map[string]string{}
	service := targetSchema
	if cfg.OracleSID != "" {
		opts["SID"] = cfg.OracleSID
		service = ""
	} else if service == "" {
		service = cfg.Schema
	}
	if cfg.QueryTimeout > 0 {
		opts["TIMEOUT"] = itoa(cfg.QueryTimeout)
	}
	if len(opts) == 0 {
		opts = nil
	}
	return goora.BuildUrl(cfg.Host, port, service, cfg.User, cfg.Password, opts)
}

func (*oracleDialect) ListTablesSQL(string) string {
	return "SELECT TABLE_NAME FROM USER_TABLES WHERE TABLE_NAME NOT LIKE 'BIN$%' ORDER BY TABLE_NAME"
}

func (*oracleDialect) CountTablesSQL(string) string {
	return "SELECT COUNT(*) AS CNT FROM USER_TABLES WHERE TABLE_NAME NOT LIKE 'BIN$%'"
}

// SetServerVersion 记录服务端主版本号（如 11、12、19）。
func (d *oracleDialect) SetServerVersion(major int) {
	d.serverVersion.Store(int32(major))
}

// ServerVersion 返回已探测到的服务端主版本号，未探测时返回 0。
func (d *oracleDialect) ServerVersion() int {
	return int(d.serverVersion.Load())
}

// PaginateSQL 按 Oracle 版本选择分页语法：
//   - 12c 及以上（且已探测到版本时）使用 OFFSET / FETCH NEXT；
//   - 11g 及以下、或尚未探测到版本时使用 ROWNUM 子查询（11g 及以下唯一可用的标准写法）。
//
// 用 ROWNUM 分页时，外层必须先把原查询按原样包起来再截取行号，
// 避免 ROWNUM 在 ORDER BY 之前生效。
func (d *oracleDialect) PaginateSQL(sqlText string, limit, offset int) string {
	if d.ServerVersion() >= 12 {
		return "SELECT * FROM (" + sqlText + ") OFFSET " + itoa(offset) + " ROWS FETCH NEXT " + itoa(limit) + " ROWS ONLY"
	}
	upper := offset + limit
	// 外层先按 ROWNUM <= offset+limit 截断（别名 RN），再过滤 RN > offset。
	// 内部别名用纯字母 pg_t：部分 Oracle 兼容实现不接受以下划线开头的别名（_t 会报 ORA-00911）。
	return "SELECT * FROM (SELECT pg_t.*, ROWNUM AS RN FROM (" + sqlText + ") pg_t WHERE ROWNUM <= " + itoa(upper) + ") WHERE RN > " + itoa(offset)
}

func (*oracleDialect) NormalizeIdentifier(name string) string { return strings.ToUpper(name) }

// DescribeTableSQL 查询 Oracle 当前用户下表/视图的列信息。
func (*oracleDialect) DescribeTableSQL(_, table string) string {
	return "SELECT c.COLUMN_NAME, c.DATA_TYPE, " +
		"CASE WHEN c.NULLABLE = 'Y' THEN 'YES' ELSE 'NO' END AS IS_NULLABLE, " +
		"c.DATA_DEFAULT AS COLUMN_DEFAULT, NVL(cc.COMMENTS, '') AS COLUMN_COMMENT, '' AS COLUMN_KEY " +
		"FROM USER_TAB_COLUMNS c LEFT JOIN USER_COL_COMMENTS cc " +
		"ON cc.TABLE_NAME = c.TABLE_NAME AND cc.COLUMN_NAME = c.COLUMN_NAME " +
		"WHERE c.TABLE_NAME = '" + quoteSQLString(table) + "' ORDER BY c.COLUMN_ID"
}

// PrimaryKeySQL 查询 Oracle 当前用户下指定表的主键列。
func (*oracleDialect) PrimaryKeySQL(_, table string) string {
	return "SELECT ucc.COLUMN_NAME FROM USER_CONSTRAINTS uc JOIN USER_CONS_COLUMNS ucc " +
		"ON uc.CONSTRAINT_NAME = ucc.CONSTRAINT_NAME AND uc.TABLE_NAME = ucc.TABLE_NAME AND uc.OWNER = ucc.OWNER " +
		"WHERE uc.CONSTRAINT_TYPE = 'P' AND uc.TABLE_NAME = '" + quoteSQLString(table) + "'"
}

func (*oracleDialect) ExplainSQL(sqlText string) string { return "EXPLAIN PLAN FOR " + sqlText }

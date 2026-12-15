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
	return "SELECT * FROM (SELECT _t.*, ROWNUM AS RN FROM (" + sqlText + ") _t WHERE ROWNUM <= " + itoa(upper) + ") WHERE RN > " + itoa(offset)
}

func (*oracleDialect) NormalizeIdentifier(name string) string { return strings.ToUpper(name) }

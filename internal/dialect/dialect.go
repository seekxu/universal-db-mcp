package dialect

import (
	"fmt"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

// Dialect 封装不同数据库的方言差异。
type Dialect interface {
	Name() string
	DriverName() string
	BuildDSN(cfg *config.Config, targetSchema string) string
	ListTablesSQL(schema string) string
	CountTablesSQL(schema string) string
	// PaginateSQL 包装分页查询；分页参数为 limit/offset（limit 必须 > 0）。
	PaginateSQL(sqlText string, limit, offset int) string
	// NormalizeIdentifier 将标识符规范化为数据库通常的大小写形式（用于跨库安全校验）。
	NormalizeIdentifier(name string) string
	// DescribeTableSQL 返回查询表列信息的 SQL，结果统一列为：
	// COLUMN_NAME, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT, COLUMN_COMMENT, COLUMN_KEY。
	DescribeTableSQL(schema, table string) string
	// PrimaryKeySQL 返回查询表主键列名的 SQL（结果列 COLUMN_NAME）；返回空字符串表示主键已包含在
	// DescribeTableSQL 的 COLUMN_KEY 中（如 MySQL/SQLite）。
	PrimaryKeySQL(schema, table string) string
	// ExplainSQL 包装 SQL 为执行计划查询（SQLite 使用 EXPLAIN QUERY PLAN，其余使用 EXPLAIN）。
	ExplainSQL(sqlText string) string
}

// VersionAware 可选接口：方言的分页等语法随数据库版本变化时可实现。
type VersionAware interface {
	// SetServerVersion 记录数据库服务端版本号（major，如 Oracle 11 / 12 / 19）。
	SetServerVersion(major int)
	// ServerVersion 返回已探测到的版本号，未探测时返回 0。
	ServerVersion() int
}

// Get 根据配置返回对应的方言实现。
func Get(dbType string) (Dialect, error) {
	switch config.NormalizeDBType(dbType) {
	case "dm":
		return &dmDialect{}, nil
	case "mysql":
		return &mysqlDialect{}, nil
	case "postgres":
		return &postgresDialect{}, nil
	case "oracle":
		return &oracleDialect{}, nil
	case "sqlite":
		return &sqliteDialect{}, nil
	default:
		return nil, fmt.Errorf("不支持的数据库类型: %s（支持 dm、mysql、postgres、oracle、sqlite）", dbType)
	}
}

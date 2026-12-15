package dialect

import (
	"strings"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

type sqliteDialect struct{}

func (sqliteDialect) Name() string       { return "sqlite" }
func (sqliteDialect) DriverName() string { return "sqlite3" }

func (sqliteDialect) BuildDSN(cfg *config.Config, _ string) string { return cfg.Host }

func (sqliteDialect) ListTablesSQL(string) string {
	return "SELECT name AS TABLE_NAME FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
}

func (sqliteDialect) CountTablesSQL(string) string {
	return "SELECT COUNT(*) AS CNT FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
}

func (sqliteDialect) PaginateSQL(sqlText string, limit, offset int) string {
	return "SELECT * FROM (" + sqlText + ") LIMIT " + itoa(limit) + " OFFSET " + itoa(offset)
}

func (sqliteDialect) NormalizeIdentifier(name string) string { return strings.ToLower(name) }

// DescribeTableSQL 使用 SQLite 的表值函数 pragma_table_info 获取列信息，并归一化列名与取值。
func (sqliteDialect) DescribeTableSQL(_, table string) string {
	t := quoteSQLString(table)
	return "SELECT name AS COLUMN_NAME, type AS DATA_TYPE, " +
		"CASE WHEN \"notnull\" = 0 THEN 'YES' ELSE 'NO' END AS IS_NULLABLE, " +
		"dflt_value AS COLUMN_DEFAULT, '' AS COLUMN_COMMENT, " +
		"CASE WHEN pk > 0 THEN 'PRI' ELSE '' END AS COLUMN_KEY " +
		"FROM pragma_table_info('" + t + "') ORDER BY cid"
}

func (sqliteDialect) PrimaryKeySQL(_, _ string) string { return "" }

// ExplainSQL 使用 SQLite 的 EXPLAIN QUERY PLAN。
func (sqliteDialect) ExplainSQL(sqlText string) string { return "EXPLAIN QUERY PLAN " + sqlText }

package dialect

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

type mysqlDialect struct{}

func (mysqlDialect) Name() string       { return "mysql" }
func (mysqlDialect) DriverName() string { return "mysql" }

func (mysqlDialect) BuildDSN(cfg *config.Config, targetSchema string) string {
	db := targetSchema
	if db == "" {
		db = cfg.Schema
	}
	userInfo := url.QueryEscape(cfg.User) + ":" + url.QueryEscape(cfg.Password)
	addr := cfg.Host + ":" + itoa(cfg.Port)
	if cfg.Port <= 0 {
		addr = cfg.Host + ":3306"
	}
	dsn := fmt.Sprintf("%s@tcp(%s)/%s?charset=utf8mb4&parseTime=true&multiStatements=false", userInfo, addr, db)
	if cfg.QueryTimeout > 0 {
		dsn += fmt.Sprintf("&timeout=%ds&readTimeout=%ds&writeTimeout=%ds", cfg.QueryTimeout, cfg.QueryTimeout, cfg.QueryTimeout)
	}
	return dsn
}

func (mysqlDialect) ListTablesSQL(schema string) string {
	return "SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = '" + quoteSQLString(schema) + "' ORDER BY TABLE_NAME"
}

func (mysqlDialect) CountTablesSQL(schema string) string {
	return "SELECT COUNT(*) AS CNT FROM information_schema.TABLES WHERE TABLE_SCHEMA = '" + quoteSQLString(schema) + "'"
}

func (mysqlDialect) PaginateSQL(sqlText string, limit, offset int) string {
	return "SELECT * FROM (" + sqlText + ") AS _t LIMIT " + itoa(limit) + " OFFSET " + itoa(offset)
}

func (mysqlDialect) NormalizeIdentifier(name string) string { return strings.ToLower(name) }

// DescribeTableSQL 从 information_schema.COLUMNS 查询列信息（含主键标记 COLUMN_KEY=PRI）。
func (mysqlDialect) DescribeTableSQL(schema, table string) string {
	return "SELECT COLUMN_NAME, COLUMN_TYPE AS DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT, " +
		"COLUMN_COMMENT, COLUMN_KEY FROM information_schema.COLUMNS " +
		"WHERE TABLE_SCHEMA = '" + quoteSQLString(schema) + "' AND TABLE_NAME = '" + quoteSQLString(table) + "' " +
		"ORDER BY ORDINAL_POSITION"
}

func (mysqlDialect) PrimaryKeySQL(_, _ string) string { return "" }

func (mysqlDialect) ExplainSQL(sqlText string) string { return "EXPLAIN " + sqlText }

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

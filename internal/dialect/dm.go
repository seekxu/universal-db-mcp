package dialect

import (
	"strings"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

type dmDialect struct{}

func (dmDialect) Name() string       { return "dm" }
func (dmDialect) DriverName() string { return "dm" }

func (dmDialect) BuildDSN(cfg *config.Config, targetSchema string) string {
	opts := map[string]string{"connectTimeout": "30000"}
	if targetSchema != "" {
		opts["schema"] = targetSchema
	}
	return config.DamengURL(cfg.User, cfg.Password, cfg.Host, cfg.Port, opts)
}

func (dmDialect) ListTablesSQL(string) string {
	return "SELECT TABLE_NAME FROM USER_TABLES ORDER BY TABLE_NAME"
}

func (dmDialect) CountTablesSQL(string) string {
	return "SELECT COUNT(*) AS CNT FROM USER_TABLES"
}

func (dmDialect) PaginateSQL(sqlText string, limit, offset int) string {
	return "SELECT * FROM (" + sqlText + ") LIMIT " + itoa(limit) + " OFFSET " + itoa(offset)
}

func (dmDialect) NormalizeIdentifier(name string) string { return strings.ToUpper(name) }

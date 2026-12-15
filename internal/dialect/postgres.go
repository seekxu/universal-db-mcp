package dialect

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

type postgresDialect struct{}

func (postgresDialect) Name() string       { return "postgres" }
func (postgresDialect) DriverName() string { return "pgx" }

func (postgresDialect) BuildDSN(cfg *config.Config, targetSchema string) string {
	u := &url.URL{Scheme: "postgres", User: url.UserPassword(cfg.User, cfg.Password), Host: fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), Path: "/" + cfg.Schema}
	q := url.Values{}
	if targetSchema != "" && targetSchema != cfg.Schema {
		q.Set("search_path", targetSchema)
	}
	q.Set("sslmode", "prefer")
	u.RawQuery = q.Encode()
	return u.String()
}

func (postgresDialect) ListTablesSQL(schema string) string {
	return "SELECT table_name FROM information_schema.tables WHERE table_schema = '" + quoteSQLString(schema) + "' ORDER BY table_name"
}

func (postgresDialect) CountTablesSQL(schema string) string {
	return "SELECT COUNT(*) AS cnt FROM information_schema.tables WHERE table_schema = '" + quoteSQLString(schema) + "'"
}

func (postgresDialect) PaginateSQL(sqlText string, limit, offset int) string {
	return "SELECT * FROM (" + sqlText + ") AS _t LIMIT " + itoa(limit) + " OFFSET " + itoa(offset)
}

func (postgresDialect) NormalizeIdentifier(name string) string { return strings.ToLower(name) }

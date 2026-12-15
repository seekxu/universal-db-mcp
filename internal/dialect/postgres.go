package dialect

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

type postgresDialect struct{}

func (postgresDialect) Name() string       { return "postgres" }
func (postgresDialect) DriverName() string { return "postgres" }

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

// DescribeTableSQL 从 information_schema.columns 查询列信息；主键信息通过 PrimaryKeySQL 单独查询。
func (postgresDialect) DescribeTableSQL(schema, table string) string {
	return "SELECT column_name AS COLUMN_NAME, data_type AS DATA_TYPE, is_nullable AS IS_NULLABLE, " +
		"column_default AS COLUMN_DEFAULT, '' AS COLUMN_COMMENT, '' AS COLUMN_KEY " +
		"FROM information_schema.columns WHERE table_schema = '" + quoteSQLString(schema) +
		"' AND table_name = '" + quoteSQLString(table) + "' ORDER BY ordinal_position"
}

// PrimaryKeySQL 查询表的主键列（按主键中的列顺序）。
func (postgresDialect) PrimaryKeySQL(schema, table string) string {
	return "SELECT kcu.column_name AS COLUMN_NAME FROM information_schema.table_constraints tc " +
		"JOIN information_schema.key_column_usage kcu ON tc.constraint_name = kcu.constraint_name " +
		"AND tc.table_schema = kcu.table_schema WHERE tc.constraint_type = 'PRIMARY KEY' " +
		"AND tc.table_schema = '" + quoteSQLString(schema) + "' AND tc.table_name = '" + quoteSQLString(table) + "' " +
		"ORDER BY kcu.ordinal_position"
}

func (postgresDialect) ExplainSQL(sqlText string) string { return "EXPLAIN " + sqlText }

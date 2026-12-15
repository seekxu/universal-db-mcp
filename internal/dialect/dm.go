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

// DescribeTableSQL 查询达梦当前 Schema 下表的列信息（USER_ 视图，兼容 Oracle 字典）。
func (dmDialect) DescribeTableSQL(_, table string) string {
	return "SELECT c.COLUMN_NAME, c.DATA_TYPE, " +
		"CASE WHEN c.NULLABLE = 'Y' THEN 'YES' ELSE 'NO' END AS IS_NULLABLE, " +
		"c.DATA_DEFAULT AS COLUMN_DEFAULT, NVL(cc.COMMENTS, '') AS COLUMN_COMMENT, '' AS COLUMN_KEY " +
		"FROM USER_TAB_COLUMNS c LEFT JOIN USER_COL_COMMENTS cc " +
		"ON cc.TABLE_NAME = c.TABLE_NAME AND cc.COLUMN_NAME = c.COLUMN_NAME " +
		"WHERE c.TABLE_NAME = '" + quoteSQLString(table) + "' ORDER BY c.COLUMN_ID"
}

// PrimaryKeySQL 查询达梦当前 Schema 下指定表的主键列。
func (dmDialect) PrimaryKeySQL(_, table string) string {
	return "SELECT ucc.COLUMN_NAME FROM USER_CONSTRAINTS uc JOIN USER_CONS_COLUMNS ucc " +
		"ON uc.CONSTRAINT_NAME = ucc.CONSTRAINT_NAME AND uc.TABLE_NAME = ucc.TABLE_NAME AND uc.OWNER = ucc.OWNER " +
		"WHERE uc.CONSTRAINT_TYPE = 'P' AND uc.TABLE_NAME = '" + quoteSQLString(table) + "'"
}

// ExplainSQL 使用达梦的 EXPLAIN FOR 语法，返回结构化执行计划行（含 COST / 索引建议等）。
// 达梦 Go 驱动不支持对普通 EXPLAIN 使用 Query（报 9005 非查询SQL语句），EXPLAIN FOR 才会返回结果集。
func (dmDialect) ExplainSQL(sqlText string) string { return "EXPLAIN FOR " + sqlText }

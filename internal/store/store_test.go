package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seekxu/universal-db-mcp/internal/config"
	"github.com/seekxu/universal-db-mcp/internal/dialect"
)

func TestPlanStatement(t *testing.T) {
	s, err := New(&config.Config{DBType: "dm", Schema: "APP"})
	if err != nil {
		t.Fatal(err)
	}
	limit := 5
	sqlText, isSelect := s.PlanStatement("SELECT * FROM T", true, &limit, nil)
	if !isSelect || sqlText != "SELECT * FROM (SELECT * FROM T) LIMIT 5 OFFSET 0" {
		t.Fatalf("unexpected plan: %q %v", sqlText, isSelect)
	}
	sqlText, _ = s.PlanStatement("SELECT 1", true, nil, nil)
	if sqlText != "SELECT 1" {
		t.Fatalf("unexpected plan without pagination: %q", sqlText)
	}
	sqlText, _ = s.PlanStatement("SELECT 1", false, &limit, nil)
	if sqlText != "SELECT 1" {
		t.Fatalf("unexpected plan when fetch disabled: %q", sqlText)
	}
}

func TestResolveSQLFile(t *testing.T) {
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_USER", "SYSDBA")
	t.Setenv("DB_PASSWORD", "x")
	t.Setenv("DB_SCHEMA", "APP")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	allowed := filepath.Join(dir, "sql")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(allowed, "a.sql")
	if err := os.WriteFile(good, []byte("SELECT 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSQLFile(good, []string{allowed}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := ResolveSQLFile(filepath.Join(allowed, "a.txt"), []string{allowed}); err == nil {
		t.Fatal("expected extension error")
	}
	outside := filepath.Join(dir, "b.sql")
	if err := os.WriteFile(outside, []byte("SELECT 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSQLFile(outside, []string{allowed}); err == nil {
		t.Fatal("expected outside error")
	}
	// 不允许 ../ 穿越。
	if _, err := ResolveSQLFile(filepath.Join(allowed, "..", "b.sql"), []string{allowed}); err == nil {
		t.Fatal("expected traversal error")
	}

	// Test switch schema needs AllowedSchemas.
	_ = cfg
	cfg2 := &config.Config{DBType: "dm", Schema: "APP", AllowedSchemas: []string{"APP", "BIZ"}}
	s, err := New(cfg2)
	if err != nil {
		t.Fatal(err)
	}

	// 未配置 DB_ALLOWED_SCHEMAS 时不能切换。
	single, err := New(&config.Config{DBType: "dm", Schema: "APP"})
	if err != nil {
		t.Fatal(err)
	}
	if err := single.SwitchSchema("s1", "APP"); err == nil {
		t.Fatal("expected switch disabled when AllowedSchemas is empty")
	}

	// 会话间隔离：s1 切换不影响 s2，且各自保持自己的 Schema。
	if err := s.SwitchSchema("s1", "biz"); err != nil {
		t.Fatalf("switch failed: %v", err)
	}
	if got := s.CurrentSchema("s1"); got != "biz" {
		t.Fatalf("unexpected s1 schema: %q", got)
	}
	if got := s.CurrentSchema("s2"); got != "APP" {
		t.Fatalf("s2 should stay default APP, got %q", got)
	}
	if err := s.SwitchSchema("s2", "BIZ"); err != nil {
		t.Fatalf("switch s2 failed: %v", err)
	}
	if got := s.CurrentSchema("s1"); got != "biz" {
		t.Fatalf("s1 should not be affected by s2 switch, got %q", got)
	}
	if got := s.CurrentSchema("s2"); got != "BIZ" {
		t.Fatalf("s2 schema: %q", got)
	}
	// 空会话键回退默认 Schema。
	if got := s.CurrentSchema(""); got != "APP" {
		t.Fatalf("empty session should fall back to APP, got %q", got)
	}
	// 清理会话后恢复默认。
	s.ClearSession("s1")
	if got := s.CurrentSchema("s1"); got != "APP" {
		t.Fatalf("cleared session should fall back to APP, got %q", got)
	}
	if err := s.SwitchSchema("s1", "OTHER"); err == nil {
		t.Fatal("expected switch reject")
	}
}

func TestDecodeSQLBytes(t *testing.T) {
	if got, err := DecodeSQLBytes([]byte{0xEF, 0xBB, 0xBF, 'S', 'E', 'L'}, "utf-8"); err != nil || got != "SEL" {
		t.Fatalf("utf-8 bom: %q %v", got, err)
	}
	// UTF-16LE "SELECT 1"
	le := []byte{0xFF, 0xFE, 'S', 0, 'E', 0, 'L', 0}
	if got, err := DecodeSQLBytes(le, "utf-16"); err != nil || got != "SEL" {
		t.Fatalf("utf-16le bom: %q %v", got, err)
	}
	be := []byte{0xFE, 0xFF, 0, 'S', 0, 'E'}
	if got, err := DecodeSQLBytes(be, "utf-16"); err != nil || got != "SE" {
		t.Fatalf("utf-16be bom: %q %v", got, err)
	}
	// GBK "测试" = B2 E2 CA D4
	if got, err := DecodeSQLBytes([]byte{0xB2, 0xE2, 0xCA, 0xD4}, "gbk"); err != nil || got != "测试" {
		t.Fatalf("gbk: %q %v", got, err)
	}
	if _, err := DecodeSQLBytes([]byte("x"), "unknown-enc"); err == nil {
		t.Fatal("expected unsupported encoding error")
	}
}

func TestSQLiteDialect(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", Host: filepath.Join(t.TempDir(), "test.db"), Schema: "main"}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Dialect().Name() != "sqlite" {
		t.Fatalf("unexpected dialect: %s", s.Dialect().Name())
	}
	if _, err := s.Exec(context.Background(), "main", "CREATE TABLE IF NOT EXISTS T_SMOKE(ID INTEGER, NAME TEXT)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := s.Exec(context.Background(), "main", "INSERT INTO T_SMOKE VALUES (1, 'a')"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	rows, _, err := s.QueryLimit(context.Background(), "main", "SELECT ID, NAME FROM T_SMOKE", 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("query: %v rows=%v", err, rows)
	}
	if n, err := s.CountTables(context.Background(), "main"); err != nil || n < 1 {
		t.Fatalf("count tables: %v n=%d", err, n)
	}
}

func TestParseMajorVersion(t *testing.T) {
	cases := map[string]int{
		"11.2.0.4.0":  11,
		"12.1.0.2.0":  12,
		"19.3.0.0.0":  19,
		"21c":         21,
		" 19.19.0.0 ": 19,
		"":            0,
		"abc":         0,
	}
	for in, want := range cases {
		if got := parseMajorVersion(in); got != want {
			t.Errorf("parseMajorVersion(%q)=%d want %d", in, got, want)
		}
	}
}

func TestOracleVersionOverride(t *testing.T) {
	// 配置了 DB_ORACLE_VERSION 时，probeOracleVersion 不访问数据库，直接采用配置值。
	cfg := &config.Config{DBType: "oracle", Schema: "SCOTT", OracleVersion: 12}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	va, ok := s.Dialect().(dialect.VersionAware)
	if !ok {
		t.Fatal("dialect should implement VersionAware")
	}
	// 传 nil 连接：若实现里尝试查库会 panic，借此断言不会触达数据库。
	s.probeOracleVersion(context.Background(), nil)
	if got := va.ServerVersion(); got != 12 {
		t.Fatalf("server version = %d, want 12", got)
	}
}

// TestSQLiteDescribeTable 验证 sqlite 方言下 DescribeTable 返回列、可空、默认值与主键。
func TestSQLiteDescribeTable(t *testing.T) {
	cfg := &config.Config{DBType: "sqlite", Host: filepath.Join(t.TempDir(), "desc.db"), Schema: "main"}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	_, err = s.Exec(context.Background(), "main",
		"CREATE TABLE USERS (ID INTEGER PRIMARY KEY, NAME TEXT NOT NULL, EMAIL TEXT DEFAULT 'x@y', AGE INTEGER)")
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	cols, err := s.DescribeTable(context.Background(), "main", "USERS")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if len(cols) != 4 {
		t.Fatalf("want 4 columns, got %d: %+v", len(cols), cols)
	}
	byName := map[string]ColumnInfo{}
	for _, c := range cols {
		byName[c.Name] = c
	}
	id, ok := byName["ID"]
	if !ok || !id.PrimaryKey || !id.Nullable {
		t.Errorf("ID column unexpected: %+v", id)
	}
	name := byName["NAME"]
	if name.Nullable || name.Type != "TEXT" || name.PrimaryKey {
		t.Errorf("NAME column unexpected: %+v", name)
	}
	email := byName["EMAIL"]
	if email.Default == "" || !strings.Contains(email.Default, "x@y") {
		t.Errorf("EMAIL default unexpected: %+v", email)
	}
	if _, ok := byName["AGE"]; !ok {
		t.Errorf("AGE column missing")
	}

	// 不存在的表返回空切片（由调用方转成错误提示）。
	cols, err = s.DescribeTable(context.Background(), "main", "NO_SUCH_TABLE")
	if err != nil {
		t.Fatalf("describe missing table: %v", err)
	}
	if len(cols) != 0 {
		t.Fatalf("expected 0 columns for missing table, got %d", len(cols))
	}
}

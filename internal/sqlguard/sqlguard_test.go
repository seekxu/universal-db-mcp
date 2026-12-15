package sqlguard

import "testing"

func TestSplitStatements(t *testing.T) {
	sql := "INSERT INTO t VALUES ('a;b', 'it''s; ok'); -- x;y\nSELECT 2;"
	got := SplitStatements(sql)
	if len(got) != 2 {
		t.Fatalf("expected 2 statements, got %d: %#v", len(got), got)
	}
	if got[0] != "INSERT INTO t VALUES ('a;b', 'it''s; ok')" {
		t.Fatalf("unexpected first statement: %q", got[0])
	}
	if got[1] != "-- x;y\nSELECT 2" {
		t.Fatalf("unexpected second statement: %q", got[1])
	}
}

func TestStripComments(t *testing.T) {
	in := "SELECT '--not comment' -- removed\nFROM t /* block\ncomment */ WHERE x=1"
	got := StripComments(in)
	want := "SELECT '--not comment' \nFROM t        \n          WHERE x=1"
	if got != want {
		t.Fatalf("StripComments mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestValidateSQLSecurity(t *testing.T) {
	opts := Options{DefaultSchema: "APP", AllowedSchemas: []string{"APP", "BIZ"}}
	cases := []struct {
		name     string
		sql      string
		wantErr  bool
		contains string
	}{
		{"select allowed", "SELECT * FROM USER_INFO", false, ""},
		{"select allowed schema prefix", "SELECT * FROM BIZ.ORDER_T", false, ""},
		{"select table alias prefix", "SELECT a.ID FROM USER_INFO a WHERE a.ID = 1", false, ""},
		{"double quoted alias", `SELECT "a"."ID" FROM USER_INFO "a"`, false, ""},
		{"cte self reference", "WITH c AS (SELECT * FROM APP.T) SELECT c.ID FROM c", false, ""},
		{"string literal keyword", "INSERT INTO T VALUES ('DROP TABLE x; --')", false, ""},
		{"cross schema blocked", "SELECT * FROM OTHER.T", true, "禁止跨SCHEMA操作"},
		{"comment injection", "SELECT 1 -- x", true, "注入风险"},
		{"multi statement", "SELECT 1; DROP TABLE T", true, "注入风险"},
		{"exec blocked", "EXEC sp_who", true, "注入风险"},
		{"grant blocked", "GRANT SELECT ON T TO U", true, "禁止执行 GRANT"},
		{"create procedure blocked", "CREATE PROCEDURE P AS BEGIN END", true, "CREATE PROCEDURE"},
		{"create table allowed", "CREATE TABLE T(ID INT)", false, ""},
		{"metadata owner blocked", "SELECT * FROM ALL_TABLES WHERE OWNER = 'OTHER'", true, "禁止查询非允许SCHEMA"},
		{"metadata owner allowed", "SELECT * FROM ALL_TABLES WHERE OWNER = 'APP'", false, ""},
		{"rename local alias", "ALTER TABLE T RENAME TO T2", false, ""},
		{"comment on column in schema allowed", "COMMENT ON COLUMN BIZ.T.C IS 'x'", false, ""},
		{"comment on column cross schema blocked", "COMMENT ON COLUMN OTHER.T.C IS 'x'", true, "禁止跨SCHEMA操作"},
		{"comment on table cross schema blocked", "COMMENT ON TABLE OTHER.T IS 'x'", true, "禁止跨SCHEMA操作"},
		{"comment on column unqualified", "COMMENT ON COLUMN T.C IS 'x'", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSQLSecurity(tc.sql, opts)
			if tc.wantErr && err == "" {
				t.Fatalf("expected error for %q", tc.sql)
			}
			if !tc.wantErr && err != "" {
				t.Fatalf("unexpected error for %q: %s", tc.sql, err)
			}
			if tc.contains != "" && !contains(err, tc.contains) {
				t.Fatalf("error %q does not contain %q", err, tc.contains)
			}
		})
	}
}

func TestReadOnly(t *testing.T) {
	for _, sql := range []string{"SELECT 1", "  with c as (select 1) select * from c", "EXPLAIN SELECT 1", "SHOW TABLES"} {
		if err := ReadOnlyError(sql); err != "" {
			t.Fatalf("expected allowed %q, got %s", sql, err)
		}
	}
	for _, sql := range []string{"INSERT INTO T VALUES (1)", "UPDATE T SET A=1", "DELETE FROM T", "CREATE TABLE T(ID INT)"} {
		if err := ReadOnlyError(sql); err == "" {
			t.Fatalf("expected blocked %q", sql)
		}
	}
}

// TestReadOnlyWriteByPass 覆盖只读模式下"首词合法、体内夹带写操作"的绕过。
func TestReadOnlyWriteByPass(t *testing.T) {
	for _, sql := range []string{
		"WITH c AS (SELECT 1) DELETE FROM T",
		"WITH c AS (SELECT 1) INSERT INTO T SELECT * FROM c",
		"SELECT * FROM T INTO :x",
		"SELECT nextval('seq')",
		"SELECT pg_sleep(10)",
		"SELECT pg_read_file('/etc/passwd')",
		"SELECT load_file('/etc/passwd')",
		"SELECT * FROM T FOR SHARE",
	} {
		if err := ReadOnlyError(sql); err == "" {
			t.Fatalf("expected read-only reject for %q", sql)
		}
	}
	// 字符串字面量里的写词不应误报。
	if err := ReadOnlyError("SELECT 'DELETE FROM T' AS s FROM DUAL"); err != "" {
		t.Fatalf("string literal should not trip read-only: %s", err)
	}
}

// TestCrossSchemaBypass 覆盖跨库/跨 Schema 的绕过写法。
func TestCrossSchemaBypass(t *testing.T) {
	opts := Options{DefaultSchema: "APP", AllowedSchemas: []string{"APP"}}
	for _, sql := range []string{
		"SELECT * FROM APP.T@OTHERDB",
		"SELECT * FROM OTHER..T",
		"SELECT * FROM OPENQUERY(X, 'select 1')",
		"SELECT DBMS_PIPE.RECEIVE_MESSAGE('x', 10) FROM DUAL",
		"SELECT utl_http.request('http://x') FROM DUAL",
		"SELECT sys_exec('id') FROM DUAL",
	} {
		if err := ValidateSQLSecurity(sql, opts); err == "" {
			t.Fatalf("expected reject for %q", sql)
		}
	}
	// 正常写法不应误报。
	for _, sql := range []string{
		"SELECT * FROM APP.T",
		"SELECT A.ID FROM APP.T A",
		"SELECT APP.A FROM APP.T",
		"SELECT * FROM DUAL",
	} {
		if err := ValidateSQLSecurity(sql, opts); err != "" {
			t.Fatalf("unexpected reject for %q: %s", sql, err)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestMySQLBacktickAndReadOnlyExtras(t *testing.T) {
	opts := Options{DefaultSchema: "APP", AllowedSchemas: []string{"APP"}}
	if err := ValidateSQLSecurity("SELECT `a` FROM `USER_INFO` WHERE `ID` = 1", opts); err != "" {
		t.Fatalf("unexpected error for backtick identifiers: %s", err)
	}
	if err := ValidateSQLSecurity("SELECT * FROM `OTHER`.`T`", opts); err == "" {
		t.Fatal("expected cross schema blocked with backtick identifiers")
	}
	for _, sql := range []string{
		"SELECT * FROM T INTO OUTFILE '/tmp/a'",
		"SELECT * FROM T FOR UPDATE",
		"SELECT * FROM T INTO DUMPFILE '/tmp/x'",
	} {
		if err := ReadOnlyError(sql); err == "" {
			t.Fatalf("expected read-only reject for %q", sql)
		}
	}
	if err := ReadOnlyError("SELECT * FROM T"); err != "" {
		t.Fatalf("unexpected read-only reject: %s", err)
	}
}

// TestShowSchemaCrossDB 覆盖 SHOW ... FROM/IN <schema> 的跨库拦截。
func TestShowSchemaCrossDB(t *testing.T) {
	opts := Options{DefaultSchema: "APP", AllowedSchemas: []string{"APP"}}
	for _, sql := range []string{
		"SHOW TABLES FROM OTHER",
		"SHOW TABLES IN OTHER",
		"SHOW FULL TABLES FROM OTHER",
		"SHOW TABLE STATUS FROM OTHER",
		"SHOW DATABASES",
		"SHOW SCHEMAS",
	} {
		if err := ValidateSQLSecurity(sql, opts); err == "" {
			t.Errorf("expected reject for %q", sql)
		}
	}
	// 本库 / 未指定库应放行。
	for _, sql := range []string{
		"SHOW TABLES",
		"SHOW TABLES FROM APP",
		"SHOW TABLES IN APP",
		"SHOW COLUMNS FROM T",
	} {
		if err := ValidateSQLSecurity(sql, opts); err != "" {
			t.Errorf("unexpected reject for %q: %s", sql, err)
		}
	}
}

// TestHashComment 覆盖 MySQL '#' 行注释的剥离、分词与注入拦截。
func TestHashComment(t *testing.T) {
	if got := StripComments("SELECT 1 # trailing\nFROM T"); got != "SELECT 1 \nFROM T" {
		t.Fatalf("StripComments with # mismatch: %q", got)
	}
	// 字符串里的 # 不是注释。
	if got := StripComments("SELECT 'x#y' # c\nFROM T"); got != "SELECT 'x#y' \nFROM T" {
		t.Fatalf("StripComments string # mismatch: %q", got)
	}
	// 标识符中的 # 不当作注释。
	if got := StripComments("SELECT * FROM T#1 # c"); got != "SELECT * FROM T#1 " {
		t.Fatalf("StripComments identifier # mismatch: %q", got)
	}
	// 分号拆分时忽略 # 注释中的分号。
	got := SplitStatements("SELECT 1 # ; comment\n; SELECT 2")
	if len(got) != 2 || got[0] != "SELECT 1 # ; comment" || got[1] != "SELECT 2" {
		t.Fatalf("SplitStatements with # mismatch: %#v", got)
	}
	opts := Options{DefaultSchema: "APP", AllowedSchemas: []string{"APP"}}
	// '# comment' 会被当作注释 token，ValidateSQLSecurity 应拦截含注释的 SQL（与 -- 一致）。
	if err := ValidateSQLSecurity("SELECT 1 # x", opts); err == "" {
		t.Fatal("expected reject for SQL with # comment")
	}
	// 标识符中的 # 不应误报。
	if err := ValidateSQLSecurity("SELECT * FROM T#1", opts); err != "" {
		t.Fatalf("unexpected reject for identifier with #: %s", err)
	}
}

// TestSecurityBypassRegression 固化常见绕过手法的回归用例，防止后续改动破坏防护。
//
// 说明：execute_sql / execute_sql_file 的真实流程是"先 StripComments 再审计"。
// StripComments 将注释替换为空格，因此 `UNI/**/ON` 会变成 `UNI ON`——这类拆分
// 产生的是数据库端无法执行的语法错误 SQL，不会被真正执行，故审计放行不构成越权；
// 但 `SELECT ... -- comment` 这类注释残余会被 ValidateSQLSecurity 当作注释 token 拒绝。
// 本测试覆盖两类可执行风险：跨 Schema 访问与只读模式下的写操作绕过。
func TestSecurityBypassRegression(t *testing.T) {
	opts := Options{DefaultSchema: "APP", AllowedSchemas: []string{"APP", "BIZ"}}

	// 跨 Schema / 注入类：必须被 ValidateSQLSecurity 拦截。
	blocked := []struct {
		name string
		sql  string
	}{
		{"inline comment in keyword", "SEL/**/ECT * FROM T"},
		{"nested block comment", "SELECT /* a /* b */ 1"},
		{"dash comment without space", "SELECT 1--comment"},
		{"cross schema mixed case", "sElEcT * FrOm OtHeR.T"},
		{"cross schema double quoted", `SELECT * FROM "OTHER"."T"`},
		{"cross schema backtick", "SELECT * FROM `OTHER`.`T`"},
		{"cross schema across newlines", "SELECT *\nFROM\nOTHER.T"},
	}
	for _, tc := range blocked {
		t.Run("blocked/"+tc.name, func(t *testing.T) {
			if err := ValidateSQLSecurity(tc.sql, opts); err == "" {
				t.Fatalf("expected ValidateSQLSecurity to reject %q", tc.sql)
			}
		})
	}

	// 只读绕过类：首词合法但体内夹带写操作，必须被 ReadOnlyError 拦截。
	readOnlyBlocked := []struct {
		name string
		sql  string
	}{
		{"with delete", "WITH x AS (DELETE FROM T RETURNING *) SELECT * FROM x"},
		{"with insert", "WITH x AS (INSERT INTO T VALUES (1) RETURNING *) SELECT * FROM x"},
		{"into outfile", "SELECT * FROM T INTO OUTFILE '/tmp/x'"},
		{"for update", "SELECT * FROM T FOR UPDATE"},
		{"side effect sleep", "SELECT pg_sleep(10)"},
	}
	for _, tc := range readOnlyBlocked {
		t.Run("readonly/"+tc.name, func(t *testing.T) {
			if err := ReadOnlyError(tc.sql); err == "" {
				t.Fatalf("expected ReadOnlyError to reject %q", tc.sql)
			}
		})
	}

	// 不应误报：注释中的写词被剥离、字符串字面量内的内容、合法分页/CTE。
	allowed := []struct {
		name string
		sql  string
	}{
		{"comment with delete stripped", "SELECT 1 /* DELETE FROM T */"},
		{"string literal with keywords", "SELECT 'DROP TABLE x; --' AS s FROM T"},
		{"cte self reference", "WITH c AS (SELECT * FROM APP.T) SELECT c.ID FROM c"},
	}
	for _, tc := range allowed {
		t.Run("allowed/"+tc.name, func(t *testing.T) {
			stripped := StripComments(tc.sql)
			if err := ValidateSQLSecurity(stripped, opts); err != "" {
				t.Fatalf("unexpected ValidateSQLSecurity error for %q: %s", tc.sql, err)
			}
			if err := ReadOnlyError(stripped); err != "" {
				t.Fatalf("unexpected ReadOnlyError for %q: %s", tc.sql, err)
			}
		})
	}
}

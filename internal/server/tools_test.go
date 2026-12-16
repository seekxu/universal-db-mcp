package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := &config.Config{
		DBType:         "dm",
		Host:           "127.0.0.1",
		Port:           5236,
		User:           "SYSDBA",
		Password:       "x",
		Schema:         "APP",
		AllowedSchemas: []string{"APP", "BIZ"},
		SQLFileDirs:    []string{t.TempDir()},
	}
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv
}

func callTool(t *testing.T, srv *mcp.Server, name string, args map[string]any) map[string]any {
	t.Helper()
	ctx := context.Background()
	cTransport, sTransport := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, sTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, cTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool %s: %v", name, err)
	}
	if len(res.Content) == 0 {
		t.Fatalf("empty content for %s", name)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("unmarshal result %q: %v", text, err)
	}
	return out
}

func TestToolRegistration(t *testing.T) {
	srv := newTestServer(t).CreateMCPServer()
	ctx := context.Background()
	cTransport, sTransport := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, sTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, cTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	res, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"test_connection": true, "execute_sql": true, "execute_sql_file": true,
		"get_sql_file_allowed_dirs": true, "explain_sql": true,
		"list_tables": true, "describe_table": true, "count_tables": true,
		"switch_schema": true,
	}
	for _, tool := range res.Tools {
		if tool.Name == "batch_comment_columns_sql" {
			t.Fatalf("batch_comment_columns_sql should be removed")
		}
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing tools: %v", want)
	}
	if len(res.Tools) != 9 {
		t.Fatalf("expected 9 tools, got %d", len(res.Tools))
	}
}

func TestSchemaAndSecurityTools(t *testing.T) {
	svc := newTestServer(t)
	srv := svc.CreateMCPServer()

	// 内存传输下会话 ID 为空/每次不同，switch 后当前会话应保持默认 Schema（回退语义）。
	out := callTool(t, srv, "switch_schema", map[string]any{"schema": "BIZ"})
	if out["status"] != "success" {
		t.Fatalf("switch failed: %v", out)
	}
	out = callTool(t, srv, "switch_schema", map[string]any{"schema": "OTHER"})
	if out["status"] != "error" {
		t.Fatalf("expected switch rejected: %v", out)
	}

	blocked := []map[string]any{
		{"sql": "SELECT * FROM OTHER.T"},
		{"sql": "SELECT 1; DROP TABLE T"},
		{"sql": "GRANT SELECT ON T TO U"},
		{"sql": "SELECT * FROM ALL_TABLES WHERE OWNER = 'OTHER'"},
	}
	for _, args := range blocked {
		out = callTool(t, srv, "execute_sql", args)
		if out["status"] != "error" {
			t.Fatalf("expected blocked for %v, got %v", args["sql"], out)
		}
	}

	// 文件路径校验。
	out = callTool(t, srv, "execute_sql_file", map[string]any{"file_path": filepath.Join(os.TempDir(), "not-exist-123.sql")})
	if out["status"] != "error" {
		t.Fatalf("expected file error: %v", out)
	}

	// 允许目录信息。
	out = callTool(t, srv, "get_sql_file_allowed_dirs", nil)
	if out["status"] != "success" {
		t.Fatalf("unexpected allowed dirs: %v", out)
	}
	if out["required_extension"] != ".sql" {
		t.Fatalf("unexpected extension: %v", out)
	}
	dirs := out["directories"].([]any)
	if len(dirs) != 1 || dirs[0].(map[string]any)["writable"] != true {
		t.Fatalf("unexpected directories: %v", dirs)
	}

	// list_tables 拒绝非白名单 Schema，不触达数据库。
	out = callTool(t, srv, "list_tables", map[string]any{"schema": "OTHER"})
	if out["status"] != "error" {
		t.Fatalf("expected list_tables rejected: %v", out)
	}

	// describe_table 安全校验：空表名、非法字符、非白名单 Schema 都应拒绝，不触达数据库。
	out = callTool(t, srv, "describe_table", map[string]any{"table": ""})
	if out["status"] != "error" {
		t.Fatalf("expected empty table rejected: %v", out)
	}
	out = callTool(t, srv, "describe_table", map[string]any{"table": "T; DROP TABLE T"})
	if out["status"] != "error" {
		t.Fatalf("expected invalid table name rejected: %v", out)
	}
	out = callTool(t, srv, "describe_table", map[string]any{"table": "T", "schema": "OTHER"})
	if out["status"] != "error" {
		t.Fatalf("expected describe_table schema rejected: %v", out)
	}

	// explain_sql 安全校验：空 SQL、跨库 SQL、非白名单 Schema 均应拒绝，不触达数据库。
	out = callTool(t, srv, "explain_sql", map[string]any{"sql": ""})
	if out["status"] != "error" {
		t.Fatalf("expected empty explain SQL rejected: %v", out)
	}
	out = callTool(t, srv, "explain_sql", map[string]any{"sql": "SELECT * FROM OTHER.T"})
	if out["status"] != "error" {
		t.Fatalf("expected cross-schema explain rejected: %v", out)
	}
	out = callTool(t, srv, "explain_sql", map[string]any{"sql": "SELECT 1", "schema": "OTHER"})
	if out["status"] != "error" {
		t.Fatalf("expected explain schema rejected: %v", out)
	}
}

// TestHTTPSessionIsolation 验证 HTTP 模式下两个 MCP 会话各自维护独立的当前 Schema。
func TestHTTPSessionIsolation(t *testing.T) {
	svc := newTestServer(t)
	srv := svc.CreateMCPServer()

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{})
	httpSrv := httptest.NewServer(handler)
	defer httpSrv.Close()

	ctx := context.Background()
	dial := func() *mcp.ClientSession {
		client := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0.1.0"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpSrv.URL}, nil)
		if err != nil {
			t.Fatalf("connect: %v", err)
		}
		return session
	}
	call := func(s *mcp.ClientSession, name string, args map[string]any) map[string]any {
		res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("call %s: %v", name, err)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return out
	}

	a, b := dial(), dial()
	defer a.Close()
	defer b.Close()
	if a.ID() == b.ID() {
		t.Fatalf("expected distinct session IDs, got %q", a.ID())
	}

	// A 切换到 BIZ，B 仍停在默认 APP。
	if out := call(a, "switch_schema", map[string]any{"schema": "BIZ"}); out["status"] != "success" {
		t.Fatalf("a switch failed: %v", out)
	}
	if got := svc.store.CurrentSchema(a.ID()); got != "BIZ" {
		t.Fatalf("a schema should be BIZ: %v", got)
	}
	if got := svc.store.CurrentSchema(b.ID()); got != "APP" {
		t.Fatalf("b schema should stay APP: %v", got)
	}

	// B 切回/切到 APP，不影响 A。
	if out := call(b, "switch_schema", map[string]any{"schema": "APP"}); out["status"] != "success" {
		t.Fatalf("b switch failed: %v", out)
	}
	if got := svc.store.CurrentSchema(a.ID()); got != "BIZ" {
		t.Fatalf("a schema should still be BIZ: %v", got)
	}
}

func TestRownumWithPaginationRejected(t *testing.T) {
	svc := newTestServer(t)
	srv := svc.CreateMCPServer()

	// ROWNUM SQL + limit/offset 同时出现时应被拦截（不访问数据库）。
	out := callTool(t, srv, "execute_sql", map[string]any{
		"sql":   "SELECT * FROM (SELECT A.*, ROWNUM RN FROM T A) WHERE RN > 1",
		"limit": 10,
	})
	if out["status"] != "error" {
		t.Fatalf("expected error for rownum + limit, got %v", out)
	}
	if msg, _ := out["message"].(string); !containsStr(msg, "ROWNUM") {
		t.Fatalf("unexpected message: %v", out["message"])
	}
	// 只传 offset 同样拦截。
	out = callTool(t, srv, "execute_sql", map[string]any{
		"sql":    "SELECT * FROM T WHERE ROWNUM <= 5",
		"offset": 1,
	})
	if out["status"] != "error" {
		t.Fatalf("expected error for rownum + offset, got %v", out)
	}

	// execute_sql_file 中语句含 ROWNUM 且传 limit 时拦截。
	dir := filepath.Join(t.TempDir(), "sql")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "rownum.sql")
	if err := os.WriteFile(file, []byte("SELECT * FROM T WHERE ROWNUM <= 5;"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgDirSvc := newTestServer(t)
	cfgDirSvc.cfg.SQLFileDirs = []string{dir}
	srv2 := cfgDirSvc.CreateMCPServer()
	out = callTool(t, srv2, "execute_sql_file", map[string]any{"file_path": file, "limit": 2})
	if out["status"] != "error" {
		t.Fatalf("expected file rownum + limit error, got %v", out)
	}
}

func containsStr(s, sub string) bool { return strings.Contains(s, sub) }

// TestGuardOptsTargetSchema 验证显式指定目标 Schema 时审计上下文与执行上下文一致：
// explainSQL 等工具传入的 target 会覆盖 guardOpts 的默认（会话）Schema。
func TestGuardOptsTargetSchema(t *testing.T) {
	srv := newTestServer(t)

	// 未指定 target：使用当前会话（默认）Schema。
	if got := srv.guardOpts(nil).DefaultSchema; got != "APP" {
		t.Fatalf("guardOpts() default schema = %q, want APP", got)
	}

	// 指定 target：审计上下文切换到目标 Schema。
	if got := srv.guardOpts(nil, "BIZ").DefaultSchema; got != "BIZ" {
		t.Fatalf("guardOpts(BIZ) default schema = %q, want BIZ", got)
	}

	// AllowedSchemas 不受 target 影响，仍为完整白名单。
	opts := srv.guardOpts(nil, "BIZ")
	if len(opts.AllowedSchemas) != 2 || opts.AllowedSchemas[0] != "APP" || opts.AllowedSchemas[1] != "BIZ" {
		t.Fatalf("guardOpts allowed schemas changed unexpectedly: %v", opts.AllowedSchemas)
	}

	// 空 target 视为未指定。
	if got := srv.guardOpts(nil, "").DefaultSchema; got != "APP" {
		t.Fatalf("guardOpts(\"\") default schema = %q, want APP", got)
	}
}

// TestShouldApplyDefaultPaging 覆盖默认分页决策：自带 ROWNUM 的 SQL 不能再套一层分页。
func TestShouldApplyDefaultPaging(t *testing.T) {
	limit := 5
	cases := []struct {
		name   string
		sql    string
		limit  *int
		offset *int
		want   bool
	}{
		{"plain select", "SELECT 1 FROM DUAL", nil, nil, true},
		{"with cte", "WITH c AS (SELECT 1) SELECT * FROM c", nil, nil, true},
		{"rownum predicate", "SELECT * FROM (SELECT 1 AS X FROM DUAL) WHERE ROWNUM <= 5", nil, nil, false},
		{"rownum in subquery", "SELECT * FROM (SELECT ROWNUM RN FROM T)", nil, nil, false},
		{"explicit limit", "SELECT 1 FROM DUAL", &limit, nil, false},
		{"non-select", "UPDATE T SET A=1", nil, nil, false},
	}
	for _, c := range cases {
		if got := shouldApplyDefaultPaging(c.sql, c.limit, c.offset); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

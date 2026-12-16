package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/seekxu/universal-db-mcp/internal/config"
	"github.com/seekxu/universal-db-mcp/internal/sqlguard"
	"github.com/seekxu/universal-db-mcp/internal/store"
	"github.com/seekxu/universal-db-mcp/internal/version"
)

// maxSQLFileSize 是 execute_sql_file 允许读取的 SQL 文件大小上限（50MB）。
const maxSQLFileSize = 50 << 20

// Server 封装 9 个 MCP 工具的实现。
type Server struct {
	cfg   *config.Config
	store *store.Store
	log   *slog.Logger
}

// New 创建工具服务。
func New(cfg *config.Config) (*Server, error) {
	st, err := store.New(cfg)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:   cfg,
		store: st,
		log:   slog.Default(),
	}, nil
}

// ClearSession 清理已关闭会话在 Store 中保留的 Schema 状态。
func (s *Server) ClearSession(sessionID string) {
	s.store.ClearSession(sessionID)
}

// sessionID 返回当前请求所属 MCP 会话 ID；HTTP（Streamable）模式下每个客户端会话
// 各自拥有独立的 Schema 状态，stdio 模式或会话为空时回退到默认 Schema。
func sessionID(req *mcp.CallToolRequest) string {
	if req != nil && req.Session != nil {
		return req.Session.ID()
	}
	return ""
}

// CreateMCPServer 注册全部工具并返回 MCP Server。
func (s *Server) CreateMCPServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: version.ServerName, Version: version.Value}, nil)

	mcp.AddTool(srv, &mcp.Tool{Name: "test_connection", Description: "测试数据库连接状态"}, s.testConnection)
	mcp.AddTool(srv, &mcp.Tool{Name: "execute_sql", Description: "执行 SQL 语句（强制限定配置下的 Schema/Database 操作）。分页：limit/offset 会在外层结果上再套当前数据库方言的分页语法（如达梦/Oracle 的 ROWNUM 或 LIMIT/OFFSET，MySQL/PostgreSQL 的 LIMIT/OFFSET）；若 SQL 自身已使用 ROWNUM 分页，请不要再传 limit/offset，否则两层分页叠加会导致返回行数变少或不符合预期（两者同时出现会被拦截报错）。注意：WHERE ROWNUM <= N AND ROWNUM > M 在达梦/Oracle 永远返回空，正确写法是 SELECT * FROM (SELECT A.*, ROWNUM RN FROM (...) A WHERE ROWNUM <= N) WHERE RN > M；对 ROWNUM 截断再 ORDER BY 时截断发生在排序之前，需要排序后取前 N 行请写成 SELECT * FROM (SELECT ... ORDER BY ...) WHERE ROWNUM <= N。"}, s.executeSQL)
	mcp.AddTool(srv, &mcp.Tool{Name: "execute_sql_file", Description: "读取并执行 SQL 文件，用于处理超长 SQL。文件路径必须位于 DB_SQL_FILE_ALLOWED_DIRS 白名单目录内。文件中的 SQL 注释会在校验和执行前剥离，字符串字面量内的内容不受影响。limit/offset 分页规则同 execute_sql：若文件中 SELECT 语句已使用 ROWNUM 分页，请不要再传 limit/offset，否则会被拦截报错。"}, s.executeSQLFile)
	mcp.AddTool(srv, &mcp.Tool{Name: "explain_sql", Description: "查看 SQL 执行计划（EXPLAIN）。传入原 SQL，工具在校验安全后按当前数据库方言包装为执行计划查询并返回计划行。与 execute_sql 共用 Schema 白名单与安全审计。"}, s.explainSQL)
	mcp.AddTool(srv, &mcp.Tool{Name: "get_sql_file_allowed_dirs", Description: "获取 execute_sql_file 允许读取的 SQL 文件目录。"}, s.getAllowedDirs)
	mcp.AddTool(srv, &mcp.Tool{Name: "list_tables", Description: "查询指定SCHEMA下的所有表，不指定则查询默认SCHEMA"}, s.listTables)
	mcp.AddTool(srv, &mcp.Tool{Name: "describe_table", Description: "查询表结构：每列的名称、数据类型、是否可空、默认值、注释以及主键列。表名需与 list_tables 返回的名称一致；指定 schema 时必须位于允许的 SCHEMA 列表内。"}, s.describeTable)
	mcp.AddTool(srv, &mcp.Tool{Name: "count_tables", Description: "统计指定SCHEMA下的表数量，不指定则统计默认SCHEMA"}, s.countTables)
	mcp.AddTool(srv, &mcp.Tool{Name: "switch_schema", Description: "切换当前操作的SCHEMA（仅在配置了DB_ALLOWED_SCHEMAS时可用）"}, s.switchSchema)

	return srv
}

func nowISO() string { return time.Now().Format(time.RFC3339Nano) }

// resp 构造统一响应，status 为 success / error。
func resp(status string, fields map[string]any) map[string]any {
	out := map[string]any{
		"status":    status,
		"timestamp": nowISO(),
	}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

func errResp(message string, extra map[string]any) map[string]any {
	f := map[string]any{"message": message}
	for k, v := range extra {
		f[k] = v
	}
	return resp("error", f)
}

// ToolOut 是工具返回结构，Output 序列化为结构化 content，Text 同时输出 JSON 文本。
type ToolOut map[string]any

func (t ToolOut) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any(t))
}

// toolResult 把 map 转成 CallToolResult，并同时附带 JSON 文本，方便只读 text 的客户端。
func toolResult(m map[string]any) (*mcp.CallToolResult, ToolOut, error) {
	b, _ := json.Marshal(m)
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(b)}},
	}, ToolOut(m), nil
}

// guardOpts 构造 SQL 安全审计选项。默认使用当前会话 Schema；若传入 targetSchema，
// 则以其作为审计的 DefaultSchema（用于 explainSQL 等显式指定了目标 Schema 的工具），
// 保证审计上下文与实际执行上下文一致。
func (s *Server) guardOpts(req *mcp.CallToolRequest, targetSchema ...string) sqlguard.Options {
	defaultSchema := s.store.CurrentSchema(sessionID(req))
	if len(targetSchema) > 0 && targetSchema[0] != "" {
		defaultSchema = targetSchema[0]
	}
	return sqlguard.Options{
		DefaultSchema:  defaultSchema,
		AllowedSchemas: s.cfg.AllowedList(),
	}
}

// ---- 工具实现 ----

type emptyArgs struct{}

func (s *Server) testConnection(ctx context.Context, req *mcp.CallToolRequest, _ emptyArgs) (*mcp.CallToolResult, ToolOut, error) {
	if err := s.store.Ping(ctx, s.store.CurrentSchema(sessionID(req))); err != nil {
		s.log.Error("数据库连接测试失败", "err", err)
		return toolResult(errResp(err.Error(), nil))
	}
	schemaInfo := s.store.CurrentSchema(sessionID(req))
	if schemaInfo == "" {
		schemaInfo = "未指定"
	}
	allowed := s.cfg.AllowedList()
	if allowed == nil {
		allowed = []string{}
	}
	return toolResult(resp("success", map[string]any{
		"message":         "数据库连接成功",
		"schema":          schemaInfo,
		"allowed_schemas": allowed,
		"read_only":       s.cfg.ReadOnly,
	}))
}

type executeSQLArgs struct {
	SQL          string `json:"sql" jsonschema:"要执行的 SQL 语句"`
	FetchResults *bool  `json:"fetch_results,omitempty" jsonschema:"是否返回查询结果（默认 true）"`
	Limit        *int   `json:"limit,omitempty" jsonschema:"限制返回的行数，用于分页（可选）"`
	Offset       *int   `json:"offset,omitempty" jsonschema:"跳过的行数，用于分页（可选）"`
}

// pagination 返回分页信息；仅当调用方传入 limit 或 offset 时非 nil。
func pagination(limit, offset *int) map[string]any {
	if limit == nil && offset == nil {
		return nil
	}
	var l, o any
	if limit != nil {
		l = *limit
	}
	if offset != nil {
		o = *offset
	}
	return map[string]any{"limit": l, "offset": o}
}

// shouldApplyDefaultPaging 判断是否为 SELECT 套默认行数上限。
// 条件：未显式传 limit/offset，且 SQL 自身未使用 ROWNUM。
// SQL 自带 ROWNUM 时再包一层分页会导致达梦/Oracle 解析错误（如 ORA-00911）或语义冲突。
func shouldApplyDefaultPaging(sqlText string, limit, offset *int) bool {
	return sqlguard.IsSelectStatement(sqlText) && limit == nil && offset == nil && !sqlguard.HasRownum(sqlText)
}

func (s *Server) executeSQL(ctx context.Context, req *mcp.CallToolRequest, args executeSQLArgs) (*mcp.CallToolResult, ToolOut, error) {
	schema := s.store.CurrentSchema(sessionID(req))
	if schema == "" {
		return toolResult(errResp("安全性错误：必须设置 DB_SCHEMA 环境变量", nil))
	}
	fetch := true
	if args.FetchResults != nil {
		fetch = *args.FetchResults
	}
	// 与 execute_sql_file 保持一致：先剥离注释再校验，避免正常 SQL 里的注释被误判为注入。
	// 只读检查也放在剥离注释之后，避免以注释开头的 SQL 在只读模式下被误判首词类型。
	sqlText := sqlguard.StripComments(args.SQL)
	if s.cfg.ReadOnly {
		if err := sqlguard.ReadOnlyError(sqlText); err != "" {
			return toolResult(errResp(err, nil))
		}
	}
	if err := sqlguard.ValidateSQLSecurity(sqlText, s.guardOpts(req)); err != "" {
		s.log.Warn("SQL 安全拦截", "reason", err, "sql", truncate(args.SQL, 200))
		return toolResult(errResp(err, nil))
	}
	args.SQL = sqlText

	// SQL 自身已用 ROWNUM 分页时，不允许再叠加工具层的 limit/offset，避免两层分页语义冲突。
	isSelectSQL := sqlguard.IsSelectStatement(args.SQL)
	if (args.Limit != nil || args.Offset != nil) && isSelectSQL && sqlguard.HasRownum(args.SQL) {
		return toolResult(errResp("SQL 已包含 ROWNUM 分页，不能再同时传 limit/offset，请二选一：去掉 SQL 中的 ROWNUM 分页，或不传 limit/offset", nil))
	}

	limit, offset := args.Limit, args.Offset
	execSQL, isSelect := s.store.PlanStatement(args.SQL, fetch, limit, offset)
	if execSQL != args.SQL {
		s.log.Info("分页查询", "limit", derefInt(limit), "offset", derefInt(offset))
	} else if shouldApplyDefaultPaging(args.SQL, limit, offset) && fetch {
		// 未显式分页时默认套用分页上限，避免整表结果一次性返回。
		// SQL 自身已用 ROWNUM 时跳过：达梦/Oracle 再包一层分页会导致 ORA-00911 等解析错误或语义冲突。
		def := s.cfg.MaxQueryRows
		if def <= 0 {
			def = 1000
		}
		limit = &def
		execSQL, _ = s.store.PlanStatement(args.SQL, fetch, limit, nil)
	}

	if fetch && isSelect {
		rows, _, err := s.store.QueryLimit(ctx, schema, execSQL, s.cfg.MaxQueryRows)
		if err != nil {
			s.log.Error("SQL 执行失败", "err", err)
			return toolResult(errResp(err.Error(), nil))
		}
		data := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			data = append(data, map[string]any(r))
		}
		out := map[string]any{"data": data, "count": len(data)}
		if p := pagination(limit, offset); p != nil {
			out["pagination"] = p
		}
		return toolResult(resp("success", out))
	}

	affected, err := s.store.Exec(ctx, schema, execSQL)
	if err != nil {
		s.log.Error("SQL 执行失败", "err", err)
		return toolResult(errResp(err.Error(), nil))
	}
	return toolResult(resp("success", map[string]any{"affected_rows": affected}))
}

type sqlFileArgs struct {
	FilePath     string `json:"file_path" jsonschema:"SQL 文件路径，必须位于允许目录内且扩展名为 .sql"`
	Encoding     string `json:"encoding,omitempty" jsonschema:"文件编码（默认 utf-8）"`
	StopOnError  *bool  `json:"stop_on_error,omitempty" jsonschema:"执行阶段遇到错误是否停止（默认 true）"`
	FetchResults *bool  `json:"fetch_results,omitempty" jsonschema:"是否返回查询结果（默认 false）"`
	Limit        *int   `json:"limit,omitempty" jsonschema:"限制返回的行数，用于分页（可选）"`
	Offset       *int   `json:"offset,omitempty" jsonschema:"跳过的行数，用于分页（可选）"`
}

func readSQLFile(path, encoding string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxSQLFileSize+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxSQLFileSize {
		return "", fmt.Errorf("SQL 文件过大，超过上限 %d 字节", maxSQLFileSize)
	}
	return store.DecodeSQLBytes(raw, encoding)
}

func (s *Server) executeSQLFile(ctx context.Context, req *mcp.CallToolRequest, args sqlFileArgs) (*mcp.CallToolResult, ToolOut, error) {
	schema := s.store.CurrentSchema(sessionID(req))
	if schema == "" {
		return toolResult(errResp("安全性错误：必须设置 DB_SCHEMA 环境变量", nil))
	}
	stopOnError := true
	if args.StopOnError != nil {
		stopOnError = *args.StopOnError
	}
	fetchResults := false
	if args.FetchResults != nil {
		fetchResults = *args.FetchResults
	}

	sqlPath, err := store.ResolveSQLFile(args.FilePath, s.cfg.SQLFileDirs)
	if err != nil {
		return toolResult(errResp(err.Error(), nil))
	}
	fi, err := os.Stat(sqlPath)
	if err != nil {
		return toolResult(errResp(err.Error(), nil))
	}
	fileSize := fi.Size()
	if fileSize > maxSQLFileSize {
		return toolResult(errResp(fmt.Sprintf("SQL 文件过大: %d 字节，超过上限 %d 字节", fileSize, maxSQLFileSize), map[string]any{"file_path": sqlPath, "file_size": fileSize}))
	}
	sqlText, err := readSQLFile(sqlPath, args.Encoding)
	if err != nil {
		return toolResult(errResp(err.Error(), nil))
	}

	stripped := sqlguard.StripComments(sqlText)
	statements := sqlguard.SplitStatements(stripped)
	if len(statements) == 0 {
		return toolResult(errResp("SQL 文件中未找到可执行的 SQL 语句", map[string]any{
			"file_path":       sqlPath,
			"file_size":       fileSize,
			"statement_count": 0,
		}))
	}

	for i, stmt := range statements {
		extra := map[string]any{"failed_index": i, "file_path": sqlPath, "file_size": fileSize, "statement_count": len(statements)}
		if s.cfg.ReadOnly {
			if rerr := sqlguard.ReadOnlyError(stmt); rerr != "" {
				return toolResult(errResp(rerr, extra))
			}
		}
		if serr := sqlguard.ValidateSQLSecurity(stmt, s.guardOpts(req)); serr != "" {
			s.log.Warn("SQL 文件安全拦截", "reason", serr, "index", i)
			return toolResult(errResp(serr, extra))
		}
		if (args.Limit != nil || args.Offset != nil) && sqlguard.HasRownum(stmt) {
			return toolResult(errResp("SQL 文件中的语句已包含 ROWNUM 分页，不能再同时传 limit/offset，请二选一：去掉 SQL 中的 ROWNUM 分页，或不传 limit/offset", extra))
		}
	}

	results := make([]map[string]any, 0, len(statements))
	hasError := false
	_, err = s.store.ExecBatch(ctx, schema, statements, stopOnError, func(index int, conn *store.Conn, statement string) error {
		execSQL, isSelect := s.store.PlanStatement(statement, fetchResults, args.Limit, args.Offset)
		if fetchResults && isSelect {
			rows, _, qerr := s.store.QueryOnConn(ctx, conn, execSQL, s.cfg.MaxQueryRows)
			if qerr != nil {
				hasError = true
				s.log.Error("SQL 文件语句执行失败", "err", qerr, "index", index)
				results = append(results, map[string]any{"statement_index": index, "status": "error", "message": qerr.Error()})
				return qerr
			}
			data := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				data = append(data, map[string]any(r))
			}
			item := map[string]any{"statement_index": index, "status": "success", "data": data, "count": len(data)}
			if p := pagination(args.Limit, args.Offset); p != nil {
				item["pagination"] = p
			}
			results = append(results, item)
			return nil
		}
		affected, eerr := execOnConn(ctx, conn, execSQL)
		if eerr != nil {
			hasError = true
			s.log.Error("SQL 文件语句执行失败", "err", eerr, "index", index)
			results = append(results, map[string]any{"statement_index": index, "status": "error", "message": eerr.Error()})
			return eerr
		}
		results = append(results, map[string]any{"statement_index": index, "status": "success", "affected_rows": affected})
		return nil
	})
	if err != nil {
		s.log.Error("SQL 文件执行失败", "err", err)
		return toolResult(errResp(err.Error(), map[string]any{
			"file_path":       sqlPath,
			"file_size":       fileSize,
			"statement_count": len(statements),
		}))
	}

	status := "success"
	if hasError && stopOnError {
		status = "error"
	}
	return toolResult(resp(status, map[string]any{
		"file_path":       sqlPath,
		"file_size":       fileSize,
		"statement_count": len(statements),
		"results":         results,
	}))
}

func (s *Server) getAllowedDirs(ctx context.Context, req *mcp.CallToolRequest, _ emptyArgs) (*mcp.CallToolResult, ToolOut, error) {
	dirs := make([]map[string]any, 0, len(s.cfg.SQLFileDirs))
	recommended := ""
	allowed := make([]string, 0, len(s.cfg.SQLFileDirs))
	for _, dir := range s.cfg.SQLFileDirs {
		allowed = append(allowed, dir)
		info, err := os.Stat(dir)
		exists := err == nil
		isDir := exists && info.IsDir()
		writable := false
		if isDir {
			writable = isWritable(dir)
		}
		dirs = append(dirs, map[string]any{
			"path":     dir,
			"exists":   exists,
			"is_dir":   isDir,
			"writable": writable,
		})
		if recommended == "" && writable {
			recommended = dir
		}
	}
	out := map[string]any{
		"allowed_dirs":       allowed,
		"directories":        dirs,
		"required_extension": ".sql",
		"path_separator":     string(os.PathListSeparator),
		"usage":              "将 SQL 内容保存为 .sql 文件到 recommended_dir 或任一 writable=true 的目录后，再调用 execute_sql_file(file_path=完整文件路径)",
	}
	if recommended != "" {
		out["recommended_dir"] = recommended
	} else {
		out["recommended_dir"] = nil
	}
	return toolResult(resp("success", out))
}

func isWritable(dir string) bool {
	tmp, err := os.CreateTemp(dir, ".dm-mcp-write-test-*")
	if err != nil {
		return false
	}
	name := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(name)
	return true
}

type listTablesArgs struct {
	Schema string `json:"schema,omitempty" jsonschema:"目标 Schema（可选），不指定则使用当前 Schema"`
}

// resolveTargetSchema 解析请求的目标 Schema；不在允许范围内时返回空字符串与错误消息。
// action 用于错误提示中的动词（如“查询”“统计”）。
func (s *Server) resolveTargetSchema(req *mcp.CallToolRequest, requested, action string) (string, string) {
	target := s.cfg.ResolveSchema(requested)
	if target != "" {
		return target, ""
	}
	allowed := s.store.CurrentSchema(sessionID(req))
	if len(s.cfg.AllowedSchemas) > 0 {
		allowed = strings.Join(s.cfg.AllowedSchemas, ", ")
	}
	return "", "安全性限制：禁止" + action + "非允许SCHEMA的数据。允许的SCHEMA: " + allowed
}

func (s *Server) listTables(ctx context.Context, req *mcp.CallToolRequest, args listTablesArgs) (*mcp.CallToolResult, ToolOut, error) {
	target, serr := s.resolveTargetSchema(req, args.Schema, "查询")
	if serr != "" {
		return toolResult(errResp(serr, nil))
	}
	tables, err := s.store.ListTables(ctx, target)
	if err != nil {
		s.log.Error("列出表失败", "err", err)
		return toolResult(errResp(err.Error(), nil))
	}
	return toolResult(resp("success", map[string]any{"data": tables, "count": len(tables), "schema": target}))
}

type explainSQLArgs struct {
	SQL    string `json:"sql" jsonschema:"要分析的 SQL 语句（原 SQL，工具会包装为 EXPLAIN）"`
	Schema string `json:"schema,omitempty" jsonschema:"目标 Schema（可选），不指定则使用当前 Schema"`
}

// explainSQL 在安全校验后按数据库方言包装为执行计划查询，返回计划行。
func (s *Server) explainSQL(ctx context.Context, req *mcp.CallToolRequest, args explainSQLArgs) (*mcp.CallToolResult, ToolOut, error) {
	raw := strings.TrimSpace(args.SQL)
	if raw == "" {
		return toolResult(errResp("sql 参数不能为空", nil))
	}
	target, serr := s.resolveTargetSchema(req, args.Schema, "查询")
	if serr != "" {
		return toolResult(errResp(serr, nil))
	}
	sqlText := sqlguard.StripComments(raw)
	// 审计使用与执行相同的目标 Schema，避免显式指定 schema 时审计上下文错位。
	if err := sqlguard.ValidateSQLSecurity(sqlText, s.guardOpts(req, target)); err != "" {
		s.log.Warn("EXPLAIN 安全拦截", "reason", err, "sql", truncate(raw, 200))
		return toolResult(errResp(err, nil))
	}
	if s.cfg.ReadOnly {
		if err := sqlguard.ReadOnlyError(sqlText); err != "" {
			return toolResult(errResp(err, nil))
		}
	}

	d := s.store.Dialect()
	planSQL := d.ExplainSQL(sqlText)
	if d.Name() == "oracle" {
		// Oracle 的 EXPLAIN PLAN FOR 不返回结果集，先执行再查询 PLAN_TABLE 的显示结果。
		if _, err := s.store.Exec(ctx, target, planSQL); err != nil {
			s.log.Error("生成 Oracle 执行计划失败", "err", err)
			return toolResult(errResp(err.Error(), nil))
		}
		planSQL = "SELECT * FROM TABLE(DBMS_XPLAN.DISPLAY())"
	}
	rows, cols, err := s.store.QueryLimit(ctx, target, planSQL, s.cfg.MaxQueryRows)
	if err != nil {
		s.log.Error("查询执行计划失败", "err", err)
		return toolResult(errResp(err.Error(), nil))
	}
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		data = append(data, map[string]any(r))
	}
	return toolResult(resp("success", map[string]any{
		"data": data, "count": len(data), "columns": cols, "schema": target,
	}))
}

type describeTableArgs struct {
	Table  string `json:"table" jsonschema:"表名（需与 list_tables 返回的名称一致）"`
	Schema string `json:"schema,omitempty" jsonschema:"目标 Schema（可选），不指定则使用当前 Schema"`
}

// validTableName 校验表名只包含常见标识符字符（字母/数字/下划线/$/#/中文字符），
// 避免通过表名注入 SQL（表名会以字符串字面量拼入方言查询）。
func validTableName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '$' || r == '#':
		case r >= 0x4e00 && r <= 0x9fff:
		case r >= 0x3400 && r <= 0x4dbf:
		case r >= 0x3040 && r <= 0x30ff:
		default:
			return false
		}
	}
	return true
}

func (s *Server) describeTable(ctx context.Context, req *mcp.CallToolRequest, args describeTableArgs) (*mcp.CallToolResult, ToolOut, error) {
	table := strings.TrimSpace(args.Table)
	if table == "" {
		return toolResult(errResp("table 参数不能为空", nil))
	}
	if !validTableName(table) {
		return toolResult(errResp("安全性限制：表名包含非法字符: "+table, nil))
	}
	target, serr := s.resolveTargetSchema(req, args.Schema, "查询")
	if serr != "" {
		return toolResult(errResp(serr, nil))
	}
	cols, err := s.store.DescribeTable(ctx, target, table)
	if err != nil {
		s.log.Error("查询表结构失败", "err", err)
		return toolResult(errResp(err.Error(), nil))
	}
	if len(cols) == 0 {
		return toolResult(errResp("未找到表 \""+table+"\" 的列信息（表不存在或无权限，或表名大小写与 list_tables 不一致）", map[string]any{
			"schema": target, "table": table,
		}))
	}
	primaryKeys := make([]string, 0, 2)
	for _, c := range cols {
		if c.PrimaryKey {
			primaryKeys = append(primaryKeys, c.Name)
		}
	}
	return toolResult(resp("success", map[string]any{
		"schema":       target,
		"table":        table,
		"columns":      cols,
		"count":        len(cols),
		"primary_keys": primaryKeys,
	}))
}

func (s *Server) countTables(ctx context.Context, req *mcp.CallToolRequest, args listTablesArgs) (*mcp.CallToolResult, ToolOut, error) {
	target, serr := s.resolveTargetSchema(req, args.Schema, "统计")
	if serr != "" {
		return toolResult(errResp(serr, nil))
	}
	count, err := s.store.CountTables(ctx, target)
	if err != nil {
		s.log.Error("统计表数量失败", "err", err)
		return toolResult(errResp(err.Error(), nil))
	}
	return toolResult(resp("success", map[string]any{"count": count, "schema": target}))
}

type switchSchemaArgs struct {
	Schema string `json:"schema" jsonschema:"要切换到的 Schema 名称"`
}

func (s *Server) switchSchema(ctx context.Context, req *mcp.CallToolRequest, args switchSchemaArgs) (*mcp.CallToolResult, ToolOut, error) {
	if err := s.store.SwitchSchema(sessionID(req), args.Schema); err != nil {
		return toolResult(errResp(err.Error(), nil))
	}
	s.log.Info("SCHEMA 已切换", "schema", args.Schema)
	return toolResult(resp("success", map[string]any{
		"schema":  args.Schema,
		"message": "已切换到SCHEMA: " + args.Schema,
	}))
}

func execOnConn(ctx context.Context, conn *store.Conn, statement string) (int64, error) {
	return store.ExecOnConn(ctx, conn, statement)
}

func derefInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

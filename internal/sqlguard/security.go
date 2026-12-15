package sqlguard

import "strings"

var (
	readOnlyKeywords   = map[string]struct{}{"SELECT": {}, "WITH": {}, "EXPLAIN": {}, "SHOW": {}, "DESC": {}, "DESCRIBE": {}, "VALUES": {}}
	relationKeywords   = map[string]struct{}{"FROM": {}, "JOIN": {}, "UPDATE": {}, "INTO": {}, "USING": {}}
	joinModifiers      = map[string]struct{}{"INNER": {}, "LEFT": {}, "RIGHT": {}, "FULL": {}, "OUTER": {}, "CROSS": {}, "NATURAL": {}, "STRAIGHT_JOIN": {}}
	clauseKeywords     = map[string]struct{}{"WHERE": {}, "GROUP": {}, "ORDER": {}, "HAVING": {}, "LIMIT": {}, "OFFSET": {}, "FETCH": {}, "UNION": {}, "INTERSECT": {}, "EXCEPT": {}, "MINUS": {}, "CONNECT": {}, "START": {}, "MODEL": {}, "QUALIFY": {}, "WINDOW": {}, "RETURNING": {}, "VALUES": {}, "SET": {}, "ON": {}, "USING": {}, "WHEN": {}, "ELSE": {}, "END": {}}
	reservedAliasWords = map[string]struct{}{}
	metadataOwnerViews = map[string]struct{}{"ALL_TABLES": {}, "ALL_TAB_COLUMNS": {}, "ALL_OBJECTS": {}, "ALL_VIEWS": {}, "ALL_INDEXES": {}, "ALL_CONSTRAINTS": {}, "ALL_CONS_COLUMNS": {}, "DBA_TABLES": {}, "DBA_TAB_COLUMNS": {}, "DBA_OBJECTS": {}, "DBA_VIEWS": {}, "DBA_INDEXES": {}, "USER_TABLES": {}, "USER_TAB_COLUMNS": {}, "USER_OBJECTS": {}}
	blockedStarts      = map[string]struct{}{"GRANT": {}, "REVOKE": {}}
	allowedCreateTypes = map[string]struct{}{"TABLE": {}, "INDEX": {}, "SEQUENCE": {}, "VIEW": {}}
	allowedAlterTypes  = map[string]struct{}{"TABLE": {}, "INDEX": {}, "SEQUENCE": {}, "VIEW": {}}
	allowedDropTypes   = map[string]struct{}{"TABLE": {}, "INDEX": {}, "SEQUENCE": {}, "VIEW": {}}
	injectionErrMsg    = "安全性限制：SQL 包含潜在的注入风险模式，已被拦截"
	commentTargetTypes = map[string]struct{}{"TABLE": {}, "COLUMN": {}, "INDEX": {}}
	// 只读模式禁止的写词：出现在非字符串/非引号标识符位置时一律拦截，
	// 用于封堵 WITH ... DELETE 这类"首词是 SELECT/WITH 但体内含写操作"的绕过。
	writeKeywords = map[string]struct{}{
		"INSERT": {}, "UPDATE": {}, "DELETE": {}, "MERGE": {}, "TRUNCATE": {},
		"CREATE": {}, "ALTER": {}, "DROP": {}, "REPLACE": {}, "GRANT": {}, "REVOKE": {},
		"COMMIT": {}, "ROLLBACK": {}, "SAVEPOINT": {}, "LOCK": {}, "UNLOCK": {},
	}
	// 危险内置包前缀：这些包的函数可能产生副作用（网络、文件、命令执行、管道），直接拦截。
	dangerousPrefixes = []string{"XP_", "SP_", "DBMS_", "UTL_", "SYS_", "OWA_", "CTXSYS_", "HTP_", "HTF_", "MDSYS_"}
)

func init() {
	for k := range clauseKeywords {
		reservedAliasWords[k] = struct{}{}
	}
	for k := range joinModifiers {
		reservedAliasWords[k] = struct{}{}
	}
	for _, k := range []string{"AS", "SELECT", "WITH", "FROM", "JOIN", "UPDATE", "INSERT", "INTO", "DELETE", "CREATE", "ALTER", "DROP", "TRUNCATE", "COMMENT", "TABLE", "VIEW", "INDEX", "BY", "AND", "OR", "NOT", "NULL", "IS", "IN"} {
		reservedAliasWords[k] = struct{}{}
	}
}

// Options 控制安全校验时的 Schema 白名单与默认 Schema。
type Options struct {
	DefaultSchema  string
	AllowedSchemas []string
}

func (o Options) allowedUpper() []string {
	if len(o.AllowedSchemas) == 0 {
		return nil
	}
	out := make([]string, len(o.AllowedSchemas))
	for i, s := range o.AllowedSchemas {
		out[i] = strings.ToUpper(s)
	}
	return out
}

func identifierChain(tokens []Token, index int) ([]string, int) {
	if index >= len(tokens) || !tokens[index].IsIdentifier() {
		return nil, index
	}
	names := []string{tokens[index].Value}
	index++
	for index+1 < len(tokens) && tokens[index].Kind == TokDot && tokens[index+1].IsIdentifier() {
		names = append(names, tokens[index+1].Value)
		index += 2
	}
	return names, index
}

func findMatchingParen(tokens []Token, index int) int {
	depth := 0
	for i := index; i < len(tokens); i++ {
		if tokens[i].Kind == TokLParen {
			depth++
		} else if tokens[i].Kind == TokRParen {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(tokens) - 1
}

func maybeAlias(tokens []Token, index int) (string, int) {
	if index < len(tokens) && tokens[index].Upper() == "AS" {
		index++
	}
	if index < len(tokens) && tokens[index].IsIdentifier() {
		alias := tokens[index].Value
		if _, reserved := reservedAliasWords[strings.ToUpper(alias)]; !reserved {
			return alias, index + 1
		}
	}
	return "", index
}

func collectCTENames(tokens []Token) map[string]struct{} {
	ctes := map[string]struct{}{}
	i := 0
	for i < len(tokens) {
		if tokens[i].Upper() != "WITH" {
			i++
			continue
		}
		i++
		if i < len(tokens) && tokens[i].Upper() == "RECURSIVE" {
			i++
		}
		for i < len(tokens) {
			if !tokens[i].IsIdentifier() {
				break
			}
			cteName := tokens[i].Upper()
			next := i + 1
			if next < len(tokens) && tokens[next].Kind == TokLParen {
				next = findMatchingParen(tokens, next) + 1
			}
			if next >= len(tokens) || tokens[next].Upper() != "AS" {
				break
			}
			ctes[cteName] = struct{}{}
			next++
			if next >= len(tokens) || tokens[next].Kind != TokLParen {
				break
			}
			i = findMatchingParen(tokens, next) + 1
			if i < len(tokens) && tokens[i].Kind == TokComma {
				i++
				continue
			}
			break
		}
		break
	}
	return ctes
}

func collectLocalQualifiers(tokens []Token) map[string]struct{} {
	qualifiers := collectCTENames(tokens)
	i := 0
	expectRelation := false
	for i < len(tokens) {
		upper := tokens[i].Upper()

		if upper == "COMMENT" && i+2 < len(tokens) && tokens[i+1].Upper() == "ON" {
			targetType := tokens[i+2].Upper()
			_, ni := identifierChain(tokens, i+3)
			if _, ok := commentTargetTypes[targetType]; ok {
				// COMMENT ON 后的对象名链（TABLE.COLUMN 或 SCHEMA.TABLE.COLUMN）整体视为本地引用，
				// 不参与 QUALIFIER 判定；带 Schema 前缀的情况由 qualifiedIdentifierError
				// 的特判与 commentOnSchemaError 拦截，这里只需跳过该链避免误报。
				i = ni
				continue
			}
			i += 3
			continue
		}

		if upper == "RENAME" && i+1 < len(tokens) {
			names, ni := identifierChain(tokens, i+1)
			for _, n := range names {
				qualifiers[strings.ToUpper(n)] = struct{}{}
			}
			if ni < len(tokens) && tokens[ni].Upper() == "TO" {
				names2, ni2 := identifierChain(tokens, ni+1)
				for _, n := range names2 {
					qualifiers[strings.ToUpper(n)] = struct{}{}
				}
				ni = ni2
			}
			i = ni
			continue
		}

		if _, ok := joinModifiers[upper]; ok {
			i++
			continue
		}

		_, isRel := relationKeywords[upper]
		if isRel || (expectRelation && tokens[i].Kind == TokComma) {
			expectRelation = false
			i++
			if i < len(tokens) && tokens[i].Kind == TokLParen {
				closeIdx := findMatchingParen(tokens, i)
				alias, next := maybeAlias(tokens, closeIdx+1)
				if alias != "" {
					qualifiers[strings.ToUpper(alias)] = struct{}{}
				}
				i = next
				expectRelation = i < len(tokens) && tokens[i].Kind == TokComma
				continue
			}
			names, next := identifierChain(tokens, i)
			if len(names) > 0 {
				qualifiers[strings.ToUpper(names[len(names)-1])] = struct{}{}
				alias, next2 := maybeAlias(tokens, next)
				if alias != "" {
					qualifiers[strings.ToUpper(alias)] = struct{}{}
				}
				i = next2
				expectRelation = i < len(tokens) && tokens[i].Kind == TokComma
				continue
			}
		}

		if upper == "FROM" {
			expectRelation = true
		}
		i++
	}
	return qualifiers
}

func outsideLiteralDanger(tokens []Token) string {
	for idx, t := range tokens {
		switch t.Kind {
		case TokComment:
			return injectionErrMsg
		case TokSemicolon:
			for _, rest := range tokens[idx+1:] {
				if rest.Kind != TokComment {
					return injectionErrMsg
				}
			}
		case TokSymbol:
			// @ 用于 Oracle DB Link（table@dblink）或 MySQL 用户变量，可跨库读取或修改状态，一律拦截。
			if t.Value == "@" {
				return "安全性限制：禁止使用 @ 语法（DB Link / 变量），已被拦截"
			}
		case TokIdent:
			upper := t.Upper()
			switch upper {
			case "EXEC", "EXECUTE", "CALL", "INJECTION", "OPENQUERY":
				return injectionErrMsg
			}
			for _, p := range dangerousPrefixes {
				if strings.HasPrefix(upper, p) {
					return injectionErrMsg
				}
			}
		}
	}
	// Oracle 的 owner..table 写法（省略 owner 名）会绕过限定符检查，识别"标识符 . . 标识符"。
	for i := 0; i+3 < len(tokens); i++ {
		if tokens[i].IsIdentifier() && tokens[i+1].Kind == TokDot &&
			tokens[i+2].Kind == TokDot && tokens[i+3].IsIdentifier() {
			return "安全性限制：禁止跨SCHEMA操作，'" + tokens[i].Value + "' 不在允许列表中"
		}
	}
	return ""
}

func metadataOwnerFilterError(tokens []Token, opts Options, allowed []string) string {
	referencesMetadata := false
	for _, t := range tokens {
		if t.IsIdentifier() {
			if _, ok := metadataOwnerViews[t.Upper()]; ok {
				referencesMetadata = true
				break
			}
		}
	}
	if !referencesMetadata {
		return ""
	}
	defaultUpper := strings.ToUpper(opts.DefaultSchema)

	for i, t := range tokens {
		if !(t.IsIdentifier() && t.Upper() == "OWNER") {
			continue
		}
		if i+2 >= len(tokens) || tokens[i+2].Kind != TokString {
			continue
		}
		op := tokens[i+1].Value
		if op != "=" && op != "<" && op != ">" {
			continue
		}
		found := strings.ToUpper(strings.TrimSpace(tokens[i+2].Value))
		if len(allowed) > 0 {
			ok := false
			for _, s := range allowed {
				if s == found {
					ok = true
					break
				}
			}
			if !ok {
				return "安全性限制：禁止查询非允许SCHEMA (" + strings.Join(opts.AllowedSchemas, ", ") + ") 的元数据"
			}
		} else if found != defaultUpper {
			return "安全性限制：禁止查询非本SCHEMA (" + defaultUpper + ") 的元数据"
		}
	}
	return ""
}

func qualifiedIdentifierError(tokens []Token, opts Options, allowed []string) string {
	local := collectLocalQualifiers(tokens)
	defaultUpper := strings.ToUpper(opts.DefaultSchema)
	checked := map[string]struct{}{}

	if len(tokens) < 3 {
		return ""
	}
	for i := 0; i < len(tokens)-2; i++ {
		if !tokens[i].IsIdentifier() {
			continue
		}
		if tokens[i+1].Kind != TokDot || !tokens[i+2].IsIdentifier() {
			continue
		}
		qualifier := tokens[i].Value
		qu := strings.ToUpper(qualifier)
		if _, seen := checked[qu]; seen {
			continue
		}
		checked[qu] = struct{}{}
		// COMMENT ON COLUMN SCHEMA.TABLE.COLUMN / COMMENT ON TABLE SCHEMA.TABLE 中的
		// 名称链第一段不是 Schema，而是对象名/表名，若在 COMMENT ON 类型关键字之后，
		// 不应按限定符进行跨 Schema 校验。
		if isCommentOnObjectChain(tokens, i) {
			continue
		}
		if _, ok := local[qu]; ok {
			continue
		}
		if len(allowed) > 0 {
			ok := false
			for _, s := range allowed {
				if s == qu {
					ok = true
					break
				}
			}
			if !ok {
				return "安全性限制：禁止跨SCHEMA操作，'" + qualifier + "' 不在允许列表中"
			}
		} else if qu != defaultUpper {
			return "安全性限制：禁止跨SCHEMA操作。仅允许操作模式: " + defaultUpper
		}
	}
	return ""
}

// isCommentOnObjectChain 判断 tokens[i] 是否位于 COMMENT ON <TYPE> 后的对象名链中。
// 例如 COMMENT ON COLUMN SCHEMA.TABLE.COLUMN 中 SCHEMA、TABLE 都是对象名链片段；
// 这些片段整体按对象名处理，其第一段是否为 Schema 由单独的跨 Schema 校验判断。
func isCommentOnObjectChain(tokens []Token, i int) bool {
	for j := i - 1; j >= 0; j-- {
		if tokens[j].Kind == TokComment {
			continue
		}
		if tokens[j].Kind == TokSemicolon || tokens[j].Kind == TokLParen || tokens[j].Kind == TokRParen {
			return false
		}
		if j+2 < len(tokens) && tokens[j].Upper() == "COMMENT" && tokens[j+1].Upper() == "ON" {
			if _, ok := commentTargetTypes[tokens[j+2].Upper()]; !ok {
				return false
			}
			k := j + 3
			for k < len(tokens) {
				if !tokens[k].IsIdentifier() {
					break
				}
				if k == i {
					return true
				}
				if k+2 < len(tokens) && tokens[k+1].Kind == TokDot && tokens[k+2].IsIdentifier() {
					k += 2
					if i == k {
						return true
					}
					continue
				}
				break
			}
			return false
		}
	}
	return false
}

// showSchemaError 校验 SHOW 语句中的跨库/跨 Schema 目标：
//   - SHOW DATABASES / SHOW SCHEMAS：直接拦截（列举全部库名）；
//   - SHOW ... FROM/IN <schema>：目标必须在允许列表内。
//
// 注意 SHOW TABLES / SHOW TABLES FROM APP（本库）等正常用法不受影响。
func showSchemaError(tokens []Token, opts Options, allowed []string) string {
	if len(tokens) == 0 || tokens[0].Upper() != "SHOW" {
		return ""
	}
	if len(tokens) > 1 {
		second := tokens[1].Upper()
		if second == "DATABASES" || second == "SCHEMAS" {
			return "安全性限制：禁止列举全部数据库/SCHEMA（SHOW DATABASES / SHOW SCHEMAS）"
		}
		// SHOW [FULL|OPEN] TABLES / SHOW TABLE STATUS 的 FROM/IN 后是库名；
		// SHOW COLUMNS/INDEX/FIELDS FROM x 中的 x 是当前库的表名，不能按 schema 校验。
		isTableListing := false
		for _, t := range tokens[1:min(len(tokens), 4)] {
			if t.Upper() == "TABLES" {
				isTableListing = true
				break
			}
		}
		if second == "TABLE" && len(tokens) > 2 && tokens[2].Upper() == "STATUS" {
			isTableListing = true
		}
		if !isTableListing {
			return ""
		}
	}
	for i := 0; i+1 < len(tokens); i++ {
		upper := tokens[i].Upper()
		if upper != "FROM" && upper != "IN" {
			continue
		}
		if !tokens[i+1].IsIdentifier() {
			continue
		}
		name := tokens[i+1].Value
		qu := strings.ToUpper(name)
		if len(allowed) > 0 {
			ok := false
			for _, s := range allowed {
				if s == qu {
					ok = true
					break
				}
			}
			if !ok {
				return "安全性限制：禁止跨SCHEMA操作，'" + name + "' 不在允许列表中"
			}
		} else if defaultUpper := strings.ToUpper(opts.DefaultSchema); qu != defaultUpper {
			return "安全性限制：禁止跨SCHEMA操作。仅允许操作模式: " + defaultUpper
		}
	}
	return ""
}

// commentOnSchemaError 校验 COMMENT ON 后对象名链的 Schema 前缀是否在白名单内。
// 例如 COMMENT ON COLUMN SCHEMA.TABLE.COLUMN 的第一段必须是允许的 Schema；
// COMMENT ON TABLE SCHEMA.TABLE 同理。
func commentOnSchemaError(tokens []Token, opts Options, allowed []string) string {
	for j := 0; j+3 < len(tokens); j++ {
		if tokens[j].Kind != TokIdent || tokens[j].Upper() != "COMMENT" {
			continue
		}
		if tokens[j+1].Upper() != "ON" {
			continue
		}
		targetType := tokens[j+2].Upper()
		if _, ok := commentTargetTypes[targetType]; !ok {
			continue
		}
		names, _ := identifierChain(tokens, j+3)
		needsSchema := (targetType == "COLUMN" && len(names) == 3) || (targetType != "COLUMN" && len(names) == 2)
		if !needsSchema {
			continue
		}
		schemaName := names[0]
		qu := strings.ToUpper(schemaName)
		if len(allowed) > 0 {
			ok := false
			for _, s := range allowed {
				if s == qu {
					ok = true
					break
				}
			}
			if !ok {
				return "安全性限制：禁止跨SCHEMA操作，'" + schemaName + "' 不在允许列表中"
			}
		} else if defaultUpper := strings.ToUpper(opts.DefaultSchema); qu != defaultUpper {
			return "安全性限制：禁止跨SCHEMA操作。仅允许操作模式: " + defaultUpper
		}
	}
	return ""
}

func ddlDCLCheck(tokens []Token) string {
	if len(tokens) == 0 {
		return ""
	}
	first := tokens[0].Upper()
	if _, blocked := blockedStarts[first]; blocked {
		return "安全性限制：禁止执行 " + first + " 操作，该语句已被拦截"
	}
	second := ""
	if len(tokens) > 1 {
		second = tokens[1].Upper()
	}
	switch first {
	case "CREATE":
		if _, ok := allowedCreateTypes[second]; !ok {
			return "安全性限制：禁止执行 CREATE " + second + " 操作，仅允许 CREATE TABLE / INDEX / SEQUENCE / VIEW"
		}
	case "ALTER":
		if _, ok := allowedAlterTypes[second]; !ok {
			return "安全性限制：禁止执行 ALTER " + second + " 操作，仅允许 ALTER TABLE / INDEX / SEQUENCE / VIEW"
		}
	case "DROP":
		if _, ok := allowedDropTypes[second]; !ok {
			return "安全性限制：禁止执行 DROP " + second + " 操作，仅允许 DROP TABLE / INDEX / SEQUENCE / VIEW"
		}
	}
	return ""
}

// ValidateSQLSecurity 对单条 SQL 做安全审计，返回错误信息；通过时返回空字符串。
// 检查顺序：DDL/DCL 白名单 -> 注入风险 -> 元数据 OWNER 过滤 -> 跨 Schema 标识符。
func ValidateSQLSecurity(sql string, opts Options) string {
	tokens := Tokenize(sql)
	if err := ddlDCLCheck(tokens); err != "" {
		return err
	}
	if err := outsideLiteralDanger(tokens); err != "" {
		return err
	}
	allowed := opts.allowedUpper()
	if err := metadataOwnerFilterError(tokens, opts, allowed); err != "" {
		return err
	}
	if err := showSchemaError(tokens, opts, allowed); err != "" {
		return err
	}
	if err := qualifiedIdentifierError(tokens, opts, allowed); err != "" {
		return err
	}
	if err := commentOnSchemaError(tokens, opts, allowed); err != "" {
		return err
	}
	return ""
}

// ReadOnlyError 检查只读模式：首词必须是 SELECT/WITH/EXPLAIN/SHOW/DESC/DESCRIBE/VALUES，
// 且整句（字符串字面量与引号标识符之外）不得含写操作关键词、SELECT ... INTO、SELECT ... FOR UPDATE 等。
func ReadOnlyError(sql string) string {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	fields := strings.Fields(upper)
	first := ""
	if len(fields) > 0 {
		first = fields[0]
	}
	if _, ok := readOnlyKeywords[first]; !ok {
		return "只读模式已开启，仅允许查询操作（SELECT/WITH/EXPLAIN/SHOW/DESCRIBE），当前语句类型: " + first
	}
	tokens := Tokenize(sql)
	for i, t := range tokens {
		if t.Kind != TokIdent {
			continue
		}
		switch t.Upper() {
		case "INTO":
			// SELECT ... INTO OUTFILE / DUMPFILE / TEMPORARY / 变量（MySQL/PostgreSQL）在只读模式下禁止。
			if i+1 < len(tokens) {
				nxt := tokens[i+1].Upper()
				if nxt == "OUTFILE" || nxt == "DUMPFILE" || nxt == "TEMPORARY" {
					return "只读模式已开启，禁止执行 SELECT ... INTO 写文件操作"
				}
			}
			if first == "SELECT" || first == "WITH" {
				return "只读模式已开启，禁止执行 SELECT ... INTO 赋值操作"
			}
		case "FOR":
			if i+1 < len(tokens) {
				nxt := tokens[i+1].Upper()
				if nxt == "UPDATE" {
					return "只读模式已开启，禁止执行 SELECT ... FOR UPDATE"
				}
				if nxt == "SHARE" {
					return "只读模式已开启，禁止执行 SELECT ... FOR SHARE"
				}
			}
		}
		if _, isWrite := writeKeywords[t.Upper()]; isWrite {
			return "只读模式已开启，禁止执行写操作（语句中包含 " + t.Upper() + "）"
		}
		if isSideEffectFunc(t.Upper()) {
			return "只读模式已开启，禁止调用可能产生副作用的函数: " + t.Value
		}
	}
	return ""
}

// isSideEffectFunc 判断函数名是否属于只读模式下应禁止的副作用函数（睡眠、读文件、命令执行等）。
func isSideEffectFunc(upper string) bool {
	switch upper {
	case "PG_SLEEP", "PG_READ_FILE", "PG_WRITE_FILE", "PG_LS_DIR", "PG_TERMINATE_BACKEND",
		"LOAD_FILE", "SYS_EXEC", "SYS_EVAL", "NEXTVAL", "SETVAL",
		"WAITFOR", "BENCHMARK", "SLEEP":
		return true
	}
	return false
}

// IsSelectStatement 判断语句是否以 SELECT 或 WITH 开头。
func IsSelectStatement(sql string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "SELECT") ||
		strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "WITH")
}

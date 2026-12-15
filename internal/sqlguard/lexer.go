package sqlguard

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// TokenKind 表示 SQL 词法单元类型。
type TokenKind string

const (
	TokIdent       TokenKind = "IDENT"
	TokQuotedIdent TokenKind = "QUOTED_IDENT"
	TokString      TokenKind = "STRING"
	TokNumber      TokenKind = "NUMBER"
	TokComment     TokenKind = "COMMENT"
	TokDot         TokenKind = "DOT"
	TokComma       TokenKind = "COMMA"
	TokLParen      TokenKind = "LPAREN"
	TokRParen      TokenKind = "RPAREN"
	TokSemicolon   TokenKind = "SEMICOLON"
	TokSymbol      TokenKind = "SYMBOL"
)

// Token 是 SQL 词法分析得到的最小单元。
type Token struct {
	Kind  TokenKind
	Value string
}

// Upper 返回 Token 值的大写形式。
func (t Token) Upper() string { return strings.ToUpper(t.Value) }

// IsIdentifier 判断 Token 是否为标识符（含双引号标识符）。
func (t Token) IsIdentifier() bool {
	return t.Kind == TokIdent || t.Kind == TokQuotedIdent
}

// SplitStatements 按分号拆分多条 SQL 语句，忽略字符串、引号标识符和注释中的分号。
// 返回的语句已去除首尾空白，空语句会被丢弃。
func SplitStatements(sql string) []string {
	var statements []string
	start := 0
	inSingle, inDouble, inLine, inBlock, inHash := false, false, false, false, false

	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		var nxt byte
		if i+1 < len(sql) {
			nxt = sql[i+1]
		}

		if inLine || inHash {
			if ch == '\n' {
				inLine, inHash = false, false
			}
			continue
		}
		if inBlock {
			if ch == '*' && nxt == '/' {
				inBlock = false
				i++
			}
			continue
		}
		if inSingle {
			if ch == '\'' {
				if nxt == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			if ch == '"' {
				if nxt == '"' {
					i++
					continue
				}
				inDouble = false
			}
			continue
		}
		switch {
		case ch == '-' && nxt == '-':
			inLine = true
			i++
		case isHashCommentStart(sql, i):
			inHash = true
		case ch == '/' && nxt == '*':
			inBlock = true
			i++
		case ch == '\'':
			inSingle = true
		case ch == '"':
			inDouble = true
		case ch == ';':
			if stmt := strings.TrimSpace(sql[start:i]); stmt != "" {
				statements = append(statements, stmt)
			}
			start = i + 1
		}
	}
	if tail := strings.TrimSpace(sql[start:]); tail != "" {
		statements = append(statements, tail)
	}
	return statements
}

// isHashCommentStart 判断 sql[i] 是否为 MySQL 风格的 '#' 行注释起点。
// 当 '#' 紧跟在标识符字符之后（如 T#1）时视为标识符的一部分，不当作注释。
func isHashCommentStart(sql string, i int) bool {
	if i < 0 || i >= len(sql) || sql[i] != '#' {
		return false
	}
	if i == 0 {
		return true
	}
	prev, _ := utf8.DecodeLastRuneInString(sql[:i])
	return !(prev == '_' || prev == '$' || prev == '#' || unicode.IsLetter(prev) || unicode.IsDigit(prev))
}

// StripComments 剥离 SQL 中的 --、# 与 /* */ 注释，保留字符串字面量和引号标识符中的内容。
// 块注释替换为一个空格，换行符保留，避免相邻 Token 粘连。
func StripComments(sql string) string {
	var b strings.Builder
	inSingle, inDouble := false, false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		var nxt byte
		if i+1 < len(sql) {
			nxt = sql[i+1]
		}
		if inSingle {
			b.WriteByte(ch)
			if ch == '\'' {
				if nxt == '\'' {
					b.WriteByte(nxt)
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			b.WriteByte(ch)
			if ch == '"' {
				if nxt == '"' {
					b.WriteByte(nxt)
					i++
					continue
				}
				inDouble = false
			}
			continue
		}
		switch {
		case ch == '\'':
			inSingle = true
			b.WriteByte(ch)
		case ch == '"':
			inDouble = true
			b.WriteByte(ch)
		case ch == '-' && nxt == '-':
			i += 2
			for i < len(sql) && sql[i] != '\r' && sql[i] != '\n' {
				i++
			}
			if i < len(sql) {
				b.WriteByte(sql[i])
			}
		case isHashCommentStart(sql, i):
			i++
			for i < len(sql) && sql[i] != '\r' && sql[i] != '\n' {
				i++
			}
			if i < len(sql) {
				b.WriteByte(sql[i])
			}
		case ch == '/' && nxt == '*':
			b.WriteByte(' ')
			i += 2
			for i < len(sql) {
				if sql[i] == '*' && i+1 < len(sql) && sql[i+1] == '/' {
					i++
					break
				}
				if sql[i] == '\r' || sql[i] == '\n' {
					b.WriteByte(sql[i])
				} else {
					b.WriteByte(' ')
				}
				i++
			}
			b.WriteByte(' ')
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func isIdentStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return r == '_' || r == '$' || r == '#' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Tokenize 将 SQL 文本切分为词法单元，规则保持清晰可校验。
func Tokenize(sql string) []Token {
	var tokens []Token
	i := 0
	n := len(sql)
	for i < n {
		ch := sql[i]
		if isASCIISpace(ch) {
			i++
			continue
		}
		if ch == '\'' {
			i++
			var v strings.Builder
			for i < n {
				if sql[i] == '\'' {
					if i+1 < n && sql[i+1] == '\'' {
						v.WriteByte('\'')
						i += 2
						continue
					}
					i++
					break
				}
				v.WriteByte(sql[i])
				i++
			}
			tokens = append(tokens, Token{TokString, v.String()})
			continue
		}
		if ch == '"' {
			i++
			var v strings.Builder
			for i < n {
				if sql[i] == '"' {
					if i+1 < n && sql[i+1] == '"' {
						v.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				v.WriteByte(sql[i])
				i++
			}
			tokens = append(tokens, Token{TokQuotedIdent, v.String()})
			continue
		}
		if ch == '`' {
			i++
			var v strings.Builder
			for i < n {
				if sql[i] == '`' {
					if i+1 < n && sql[i+1] == '`' {
						v.WriteByte('`')
						i += 2
						continue
					}
					i++
					break
				}
				v.WriteByte(sql[i])
				i++
			}
			tokens = append(tokens, Token{TokQuotedIdent, v.String()})
			continue
		}
		if ch == '-' && i+1 < n && sql[i+1] == '-' {
			end := strings.IndexByte(sql[i+2:], '\n')
			if end == -1 {
				end = n
			} else {
				end = i + 2 + end
			}
			tokens = append(tokens, Token{TokComment, sql[i:end]})
			i = end
			continue
		}
		if isHashCommentStart(sql, i) {
			end := strings.IndexByte(sql[i+1:], '\n')
			if end == -1 {
				end = n
			} else {
				end = i + 1 + end
			}
			tokens = append(tokens, Token{TokComment, sql[i:end]})
			i = end
			continue
		}
		if ch == '/' && i+1 < n && sql[i+1] == '*' {
			end := strings.Index(sql[i+2:], "*/")
			if end == -1 {
				end = n
			} else {
				end = i + 2 + end + 2
			}
			tokens = append(tokens, Token{TokComment, sql[i:end]})
			i = end
			continue
		}

		r, size := utf8.DecodeRuneInString(sql[i:])
		if isIdentStart(r) {
			start := i
			i += size
			for i < n {
				r2, s2 := utf8.DecodeRuneInString(sql[i:])
				if !isIdentPart(r2) {
					break
				}
				i += s2
			}
			tokens = append(tokens, Token{TokIdent, sql[start:i]})
			continue
		}
		if r >= '0' && r <= '9' {
			start := i
			i += size
			for i < n {
				c := sql[i]
				if !(c >= '0' && c <= '9' || c == '.') {
					break
				}
				i++
			}
			tokens = append(tokens, Token{TokNumber, sql[start:i]})
			continue
		}

		var kind TokenKind
		switch ch {
		case '.':
			kind = TokDot
		case ',':
			kind = TokComma
		case '(':
			kind = TokLParen
		case ')':
			kind = TokRParen
		case ';':
			kind = TokSemicolon
		default:
			kind = TokSymbol
		}
		tokens = append(tokens, Token{kind, string(ch)})
		i++
	}
	return tokens
}

func isASCIISpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v'
}

// HasRownum 判断 SQL 中是否出现 ROWNUM（忽略大小写，只匹配标识符位置，不匹配字符串字面量）。
func HasRownum(sql string) bool {
	for _, t := range Tokenize(sql) {
		if t.Kind == TokIdent && t.Upper() == "ROWNUM" {
			return true
		}
	}
	return false
}

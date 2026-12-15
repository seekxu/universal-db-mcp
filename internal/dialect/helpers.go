package dialect

import (
	"strconv"
	"strings"
)

func quoteSQLString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
